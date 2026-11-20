package liteapp

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/database"
	"wx_channel/internal/utils"
)

// Isolate the global application logger and database from other package tests.
func TestNativeActivityUsesConfiguredLogAndDistinguishesCaptureFromBrowsing(t *testing.T) {
	if os.Getenv("WX_CHANNEL_NATIVE_ACTIVITY_LOG_TEST") != "child" {
		command := exec.Command(os.Args[0], "-test.run=^TestNativeActivityUsesConfiguredLogAndDistinguishesCaptureFromBrowsing$", "-test.v")
		command.Dir = t.TempDir()
		command.Env = append(os.Environ(), "WX_CHANNEL_NATIVE_ACTIVITY_LOG_TEST=child")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("configured log round trip failed: %v\n%s", err, output)
		}
		terminal := string(output)
		if strings.Count(terminal, "[视频浏览][LiteApp]") != 5 || !strings.Contains(terminal, "当前视频") || !strings.Contains(terminal, "当前作者") {
			t.Fatalf("current video changes missing from terminal or repeated by polling: %s", terminal)
		}
		if strings.Contains(terminal, "[视频采集][LiteApp]") || strings.Contains(terminal, "[页面访问][LiteApp]") || strings.Contains(terminal, "private-nonce") {
			t.Fatalf("preloads, navigation or sensitive data leaked into terminal: %s", terminal)
		}
		return
	}
	dir := t.TempDir()
	logPath := filepath.Join(dir, "selected-logs", "native.log")
	if err := utils.InitLoggerWithRotation(utils.INFO, logPath, 5); err != nil {
		t.Fatal(err)
	}
	defer utils.GetLogger().Close()
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(dir, "records.db")}); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	store := NewStore()
	bridge := New(Options{}, store.Accept)
	p := newNativePages("private-token", true, func(nativeCommand) error { return nil }, func(event any) error {
		raw, err := json.Marshal(event)
		if err != nil {
			return err
		}
		return bridge.consumeEvent(raw)
	})
	now := time.Now()
	if err := p.receive(nativeWireEvent{Kind: "pages", Pages: []string{"0x1000"}}, now); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := p.receive(nativeWireEvent{Kind: "api", Raw: feedResponse}, now); err != nil {
			t.Fatal(err)
		}
	}
	readLog := func() string {
		data, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if log := readLog(); strings.Count(log, "[视频采集][LiteApp]") != 1 || strings.Contains(log, "[视频浏览][LiteApp]") {
		t.Fatal("API capture must log once as capture, never as browsing")
	}
	base := "https://liteapp.weixin.qq.com/a/finder/wxalite28e098851253e34f4777f7ca024236fd/pages/lite/"
	sequence := uint64(0)
	activity := func(id, page string) map[string]any {
		return map[string]any{"record_id": id, "title": "当前视频\n伪造行", "author": "当前作者", "source_url": base + page + "?token=private-query&objectNonceId=private-nonce"}
	}
	deliver := func(value map[string]any, mounted bool, token string) error {
		sequence++
		p.calls[sequence] = nativePageCall{page: 0x1000, at: now}
		raw, err := json.Marshal(map[string]any{"wxChannelPage": token, "call": sequence, "result": map[string]any{"mounted": mounted, "activity": value}})
		if err != nil {
			t.Fatal(err)
		}
		return p.receive(nativeWireEvent{Kind: "page_result", Raw: string(raw)}, now)
	}
	first := activity("18446744073709551615", "home")
	if err := deliver(first, true, "wrong-token"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if err := deliver(first, true, "private-token"); err != nil {
			t.Fatal(err)
		}
	}
	if count := strings.Count(readLog(), "[视频浏览][LiteApp]"); count != 1 {
		t.Fatalf("repeated polling wrote %d browse logs", count)
	}
	if err := deliver(nil, true, "private-token"); err != nil {
		t.Fatal(err)
	}
	if err := deliver(first, true, "private-token"); err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(readLog(), "[视频浏览][LiteApp]"); count != 1 {
		t.Fatal("temporary ambiguity duplicated the same browse")
	}
	list := activity("", "profile")
	list["title"], list["author"] = "", ""
	if err := deliver(list, true, "private-token"); err != nil {
		t.Fatal(err)
	}
	for _, value := range []map[string]any{first, activity("18446744073709551613", "home"), first} {
		if err := deliver(value, true, "private-token"); err != nil {
			t.Fatal(err)
		}
	}
	if count := strings.Count(readLog(), "[视频浏览][LiteApp]"); count != 4 {
		t.Fatalf("real navigation or A-B-A switching was lost: %d", count)
	}
	if err := deliver(nil, false, "private-token"); err != nil {
		t.Fatal(err)
	}
	if err := deliver(first, true, "private-token"); err != nil {
		t.Fatal(err)
	}
	log := readLog()
	if strings.Count(log, "[视频浏览][LiteApp]") != 5 || strings.Count(log, "[页面访问][LiteApp]") != 1 {
		t.Fatal("page remount or list navigation was lost")
	}
	for _, field := range []string{"18446744073709551615", "测试视频", "测试作者", "当前视频", "当前作者", "/pages/lite/home"} {
		if !strings.Contains(log, field) {
			t.Fatalf("log missing %s", field)
		}
	}
	for _, secret := range []string{"private-query", "private-nonce", "fixture", "decode_key", "18446744073709551614", "\n伪造行"} {
		if strings.Contains(log, secret) {
			t.Fatalf("sensitive payload or raw newline leaked into logs: %q", secret)
		}
	}
	if _, err := os.Stat(filepath.Join("logs", "wx_channel.log")); !os.IsNotExist(err) {
		t.Fatal("activity created an unrelated default log")
	}
	if count, err := database.NewBrowseHistoryRepository().Count(); err != nil || count != 1 {
		t.Fatal("activity-only metadata must not invent database records", count, err)
	}
}

func TestPageActivityValidationAndBoundedLogText(t *testing.T) {
	valid := pageActivity{RecordID: "18446744073709551615", Title: "当前视频", Author: "作者", SourceURL: "https://liteapp.weixin.qq.com/a/finder/wxaliteanother/pages/lite/feed?token=private#private"}
	clean, err := normalizePageActivity(valid)
	if err != nil || clean.RecordID != valid.RecordID || strings.ContainsAny(clean.SourceURL, "?#") {
		t.Fatal("activity normalization lost identity or retained private parameters", err)
	}
	for _, change := range []func(*pageActivity){
		func(a *pageActivity) { a.RecordID = "video-1" },
		func(a *pageActivity) { a.RecordID = strings.Repeat("1", 33) },
		func(a *pageActivity) { a.RecordID = "" },
		func(a *pageActivity) { a.Title = strings.Repeat("x", 4097) },
		func(a *pageActivity) { a.Author = strings.Repeat("x", 1025) },
		func(a *pageActivity) { a.SourceURL = "https://example.test/private" },
		func(a *pageActivity) {
			a.SourceURL = "https://private@liteapp.weixin.qq.com/a/finder/wxalitex/pages/lite/feed"
		},
	} {
		invalid := valid
		change(&invalid)
		if _, err := normalizePageActivity(invalid); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("invalid activity must fail without exposing its payload", err)
		}
	}
	if text := activityLogText("中文🙂下一段", 3); text != "中文🙂…" {
		t.Fatalf("log text limit split UTF-8 or exceeded the bound: %q", text)
	}
	bridge := New(Options{}, nil)
	if err := bridge.consumeEvent([]byte(`{"kind":"page_activity"}`)); err == nil {
		t.Fatal("activity without typed metadata was accepted")
	}
}

func TestNativeActivityIgnoresClosedPagesAndShutdown(t *testing.T) {
	events := 0
	p := newNativePages("token", true, func(nativeCommand) error { return nil }, func(any) error { events++; return nil })
	for _, closed := range []bool{true, false} {
		p.calls[1] = nativePageCall{page: 1}
		if closed {
			delete(p.pages, 1)
		} else {
			p.pages[1] = &nativePage{}
			p.stopping = true
		}
		if err := p.result(`{"wxChannelPage":"token","call":1,"result":{"mounted":true,"activity":{"record_id":"1","source_url":"https://liteapp.weixin.qq.com/a/finder/wxalitex/pages/lite/home"}}}`, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if events != 0 {
		t.Fatal("closed or stopping pages emitted a new activity event")
	}
}
