package liteapp

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/utils"
)

func TestTerminalStatusSeparatesConnectionPageAndCapabilities(t *testing.T) {
	var reporter statusReporter
	status := Status{State: "ready", PID: 12, PageCandidates: 6}
	initial := reporter.update(status)
	if len(initial) != 4 || !strings.Contains(initial[0].message, "已连接微信") {
		t.Fatalf("missing separate initial states: %+v", initial)
	}
	for _, notice := range initial[1:] {
		if strings.Contains(notice.message, "已就绪") || strings.Contains(notice.message, "调用成功") {
			t.Fatalf("connection/candidates advertised an API success: %+v", initial)
		}
	}
	status.PageButtons, status.SearchReady = 1, true
	if got := reporter.update(status); len(got) != 2 {
		t.Fatalf("page/search readiness must change independently: %+v", got)
	}
	for i := 0; i < 100; i++ {
		status.PageExecutions++
		status.Records++
		status.SearchPages++
		if got := reporter.update(status); len(got) != 0 {
			t.Fatalf("polling counters caused terminal spam: %+v", got)
		}
	}
	status.CommentsReady = true
	if got := reporter.update(status); len(got) != 1 || !strings.Contains(got[0].message, "评论 API 能力已就绪") {
		t.Fatalf("comment readiness not reported: %+v", got)
	}
	status.State = "attach_failed"
	if got := reporter.update(status); len(got) != 4 {
		t.Fatalf("disconnect must invalidate the displayed page and APIs: %+v", got)
	}
	status.State = "ready"
	if got := reporter.update(status); len(got) != 4 {
		t.Fatalf("recovery was lost: %+v", got)
	}
}

func TestSearchTerminalResultChecksBusinessStatus(t *testing.T) {
	for _, test := range []struct {
		name, raw string
		err       error
		want      string
		warn      bool
	}{
		{"success", `{"errCode":0,"data":{"objectList":[{},{}]}}`, nil, "调用成功 | 本页 2 条", false},
		{"empty", `{"errCode":0,"data":{"objectList":[]}}`, nil, "调用成功 | 本页 0 条", false},
		{"business", `{"errCode":-3,"errMsg":"private-token"}`, nil, "微信错误码 -3", true},
		{"base", `{"errCode":0,"data":{"BaseResponse":{"Ret":-4},"objectList":[]}}`, nil, "微信返回码 -4", true},
		{"unconfirmed", `{"payload":{"nonce":"private-token"}}`, nil, "无法确认业务状态", true},
		{"invalid", `null`, nil, "无法确认业务状态", true},
		{"unavailable", "", ErrSearchUnavailable, "能力未就绪或已失效", true},
		{"timeout", "", context.DeadlineExceeded, "超时", true},
		{"cancelled", "", context.Canceled, "已取消", true},
		{"private error", "", errors.New("private-token"), "通道调用失败", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			notice := searchResultNotice(SearchRequest{Type: 3, Keyword: "private-token", NextMarker: "private-token"}, []byte(test.raw), test.err, time.Second)
			if notice.warn != test.warn || !strings.Contains(notice.message, test.want) || strings.Contains(notice.message, "private-token") {
				t.Fatalf("incorrect or sensitive result notice: %+v", notice)
			}
		})
	}
	account := searchResultNotice(SearchRequest{Type: 1}, []byte(`{"errCode":0,"data":{"infoList":[{}]}}`), nil, time.Second)
	if account.warn || !strings.Contains(account.message, "账号搜索") || !strings.Contains(account.message, "本页 1 条") {
		t.Fatalf("account search result not identified: %+v", account)
	}
}

func TestStatusSnapshotExpiresPageHealth(t *testing.T) {
	bridge := New(Options{}, nil)
	bridge.status.PageButtons = 1
	bridge.pageSeen = time.Now().Add(-11 * time.Second)
	if bridge.Snapshot().PageButtons != 0 {
		t.Fatal("stale page health still advertised connected controls")
	}
	if err := bridge.consumeEvent([]byte(`{"kind":"page_health","mounted":1}`)); err != nil {
		t.Fatal(err)
	}
	if bridge.Snapshot().PageButtons != 1 {
		t.Fatal("fresh page health did not recover")
	}
}

func TestNativeTerminalWritesConfiguredLogAndExpiresReadiness(t *testing.T) {
	const childEnv = "WX_CHANNEL_NATIVE_TERMINAL_TEST"
	if os.Getenv(childEnv) != "child" {
		command := exec.Command(os.Args[0], "-test.run=^TestNativeTerminalWritesConfiguredLogAndExpiresReadiness$", "-test.v")
		command.Dir = t.TempDir()
		command.Env = append(os.Environ(), childEnv+"=child")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("terminal integration failed: %v\n%s", err, output)
		}
		for _, want := range []string{"已连接微信", "搜索 API 能力已就绪", "搜索 API 能力已失效", "视频搜索", "调用成功"} {
			if !strings.Contains(string(output), want) {
				t.Fatalf("terminal missing %q: %s", want, output)
			}
		}
		return
	}
	logPath := filepath.Join(t.TempDir(), "selected", "terminal.log")
	if err := utils.InitLoggerWithRotation(utils.INFO, logPath, 5); err != nil {
		t.Fatal(err)
	}
	defer utils.GetLogger().Close()
	bridge := New(Options{}, nil)
	bridge.search.start(func(value any) error {
		command := value.(searchCommand)
		bridge.search.complete(command.RequestID, `{"errCode":0,"data":{"objectList":[{}]},"payload":{"nonce":"private-token"}}`, "")
		return nil
	})
	defer bridge.search.stop()
	stop := bridge.startStatusMonitor()
	defer stop()
	for _, event := range []string{`{"kind":"ready","pid":123}`, `{"kind":"page_health","mounted":1,"search_ready":1,"comments_ready":1}`} {
		for i := 0; i < 10; i++ {
			if err := bridge.consumeEvent([]byte(event)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := bridge.Search(context.Background(), SearchRequest{Keyword: "private-token", Type: 3}, time.Second); err != nil {
		t.Fatal(err)
	}
	bridge.search.mu.Lock()
	bridge.search.seen = time.Now().Add(-11 * time.Second)
	bridge.search.mu.Unlock()
	deadline := time.Now().Add(3 * time.Second)
	for {
		raw, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		log := string(raw)
		if strings.Contains(log, "搜索 API 能力已失效") {
			for _, phrase := range []string{"已连接微信", "视频号页面已连接", "搜索 API 能力已就绪", "评论 API 能力已就绪", "搜索 API 能力已失效", "调用成功"} {
				if strings.Count(log, phrase) != 1 {
					t.Fatalf("missing or repeated %q: %s", phrase, log)
				}
			}
			if strings.Contains(log, "private-token") {
				t.Fatal("sensitive request/response leaked")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("status monitor failed to report stale API readiness")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop() // Idempotent and waits for the monitor to exit.
}
