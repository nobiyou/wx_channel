package liteapp

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/utils"
)

func TestDownloadProgressUsesBytesBoundsUpdatesAndHandlesUnknownSize(t *testing.T) {
	now := time.Now()
	tracker := downloadProgressTracker{sampleAt: now}
	first, ok := tracker.update(100, 1000, now.Add(time.Second))
	if !ok || first.Percentage != 10 || first.Speed != 100 {
		t.Fatalf("wrong actual byte progress/rate: %+v %v", first, ok)
	}
	for i := int64(101); i < 200; i++ {
		if _, ok := tracker.update(i, 1000, now.Add(1100*time.Millisecond)); ok {
			t.Fatal("fast callbacks were not coalesced")
		}
	}
	last, ok := tracker.update(1000, 1000, now.Add(1200*time.Millisecond))
	if !ok || last.Percentage != 100 {
		t.Fatal("transfer completion was hidden by throttling")
	}
	unknown, ok := tracker.update(2000, -1, now.Add(2*time.Second))
	if !ok || unknown.Total != 0 || unknown.Percentage != 0 || unknown.Downloaded != 2000 {
		t.Fatal("unknown size must not invent a percentage", unknown)
	}
	restarted, ok := tracker.update(100, 1000, now.Add(3*time.Second))
	if !ok || restarted.Speed != 0 || restarted.Percentage != 10 {
		t.Fatal("HTTP fallback counter reset produced invalid progress", restarted)
	}
	if _, ok := tracker.update(-1, 10, now.Add(4*time.Second)); ok {
		t.Fatal("negative download count accepted")
	}
	for _, invalid := range []DownloadProgress{{Percentage: math.NaN()}, {Percentage: 101}, {Downloaded: -1}, {Total: -1}, {Speed: math.Inf(1)}} {
		if invalid.valid() {
			t.Fatal("invalid progress accepted", invalid)
		}
	}
}

func TestDownloadProgressReportsAStallOnceAndThrottlesTerminalOutput(t *testing.T) {
	now := time.Now()
	tracker := downloadProgressTracker{sampleAt: now}
	p, _ := tracker.update(100, 1000, now.Add(time.Second))
	if !tracker.shouldLog(p, now.Add(time.Second)) {
		t.Fatal("first progress was hidden")
	}
	p, ok := tracker.update(100, 1000, now.Add(2*time.Second))
	if !ok || p.Speed != 0 {
		t.Fatal("stalled transfer retained a nonzero speed", p)
	}
	if _, ok := tracker.update(100, 1000, now.Add(3*time.Second)); ok {
		t.Fatal("unchanged stalled transfer caused repeated events")
	}
	if tracker.shouldLog(p, now.Add(2*time.Second)) || !tracker.shouldLog(p, now.Add(6*time.Second)) {
		t.Fatal("terminal progress must be spaced five seconds apart")
	}
}

func TestNativeDownloadProgressAppearsInTerminalAndConfiguredLog(t *testing.T) {
	const childEnv = "WX_CHANNEL_NATIVE_PROGRESS_TEST"
	if os.Getenv(childEnv) != "child" {
		command := exec.Command(os.Args[0], "-test.run=^TestNativeDownloadProgressAppearsInTerminalAndConfiguredLog$", "-test.v")
		command.Dir = t.TempDir()
		command.Env = append(os.Environ(), childEnv+"=child")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("download progress terminal failed: %v\n%s", err, output)
		}
		for _, text := range []string{"50.0%", "100.0%", "总大小未知", "MB/s"} {
			if !strings.Contains(string(output), text) {
				t.Fatalf("terminal missing %q: %s", text, output)
			}
		}
		return
	}
	logPath := filepath.Join(t.TempDir(), "progress.log")
	if err := utils.InitLoggerWithRotation(utils.INFO, logPath, 5); err != nil {
		t.Fatal(err)
	}
	defer utils.GetLogger().Close()
	d := newPageDownloads(context.Background(), func(_ context.Context, r PageDownload) error {
		if r.OnPrepared == nil {
			t.Error("prepared video metadata callback is missing")
			return nil
		}
		format := "xWT111"
		if r.Action == "cover" {
			format = "jpg"
		}
		r.OnPrepared(DownloadLogInfo{Title: r.Action + "进度标题\n伪造行", Format: format})
		if r.Action == "cover" {
			r.OnProgress(0, 1048576, -1)
		} else {
			r.OnProgress(.5, 1048576, 2097152)
			for i := 0; i < 1000; i++ {
				r.OnProgress(.5, 1048576, 2097152)
			}
			r.OnProgress(1, 2097152, 2097152)
		}
		return nil
	}, func(string, string) {})
	for _, action := range []string{"video", "cover"} {
		d.accept(PageDownload{RequestID: action, RecordID: "123", Action: action, Raw: "private-key", SourceURL: "https://example.test/?token=private-key"})
		d.wg.Wait()
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	log := string(raw)
	if strings.Count(log, "[页面下载] 进度") != 3 || strings.Contains(log, "private-key") || strings.Contains(log, "进度标题\n伪造行") {
		t.Fatalf("progress spam or sensitive data in configured log: %s", log)
	}
	if strings.Count(log, "video进度标题") != 2 || strings.Count(log, "cover进度标题") != 1 || strings.Count(log, "xWT111") != 2 || strings.Count(log, "jpg") != 1 {
		t.Fatal("progress lost prepared title/format", log)
	}
}

func TestPageDownloadProgressStaysWithActiveRequestAndStopsAtCompletion(t *testing.T) {
	var progress []string
	var retained func(float64, int64, int64)
	d := newPageDownloads(context.Background(), func(_ context.Context, request PageDownload) error {
		if request.OnProgress == nil {
			t.Error("page work did not receive an engine progress callback")
			return nil
		}
		retained = request.OnProgress
		request.OnProgress(.5, 50, 100)
		request.OnProgress(1, 100, 100)
		return nil
	}, func(string, string) {})
	d.progress = func(id string, p DownloadProgress) { progress = append(progress, id) }
	d.accept(PageDownload{RequestID: "current", RecordID: "123"})
	d.wg.Wait()
	if len(progress) != 2 || strings.Join(progress, ",") != "current,current" {
		t.Fatalf("progress lost or associated with another request: %+v", progress)
	}
	retained(.8, 80, 100)
	if len(progress) != 2 {
		t.Fatal("late progress overwrote a terminal receipt")
	}
	raw, err := json.Marshal(PageDownload{OnProgress: retained, OnPrepared: func(DownloadLogInfo) {}})
	if err != nil || strings.Contains(string(raw), "OnProgress") || strings.Contains(string(raw), "OnPrepared") {
		t.Fatal("in-process callback entered page data", err)
	}
}

func TestNativeProgressAcknowledgementCannotEraseANewerSample(t *testing.T) {
	p := newNativePages("token", true, func(nativeCommand) error { return nil }, func(any) error { return nil })
	now := time.Now()
	if err := p.control([]byte(`{"request_id":"download-1","state":"progress","progress":{"percentage":20,"downloaded":20,"total":100,"speed":10}}`), now); err != nil {
		t.Fatal("typed progress not admitted to native pipe", err)
	}
	old := p.acks["download-1"]
	p.pages[1] = &nativePage{}
	p.calls[1] = nativePageCall{page: 1, acks: []nativeAck{old}}
	if err := p.control([]byte(`{"request_id":"download-1","state":"progress","progress":{"percentage":80,"downloaded":80,"total":100,"speed":30}}`), now); err != nil {
		t.Fatal(err)
	}
	if err := p.result(`{"wxChannelPage":"token","call":1,"result":{"mounted":true,"acknowledged":["download-1"]}}`, now); err != nil {
		t.Fatal(err)
	}
	if ack := p.acks["download-1"]; ack.Progress == nil || ack.Progress.Percentage != 80 {
		t.Fatal("old page receipt erased newer unsent progress", ack)
	}
	if err := p.control([]byte(`{"request_id":"download-1","state":"completed"}`), now); err != nil {
		t.Fatal(err)
	}
	if err := p.control([]byte(`{"request_id":"download-1","state":"progress","progress":{"percentage":90,"downloaded":90,"total":100,"speed":30}}`), now); err != nil {
		t.Fatal(err)
	}
	if p.acks["download-1"].State != "completed" {
		t.Fatal("late progress replaced the final result")
	}
	for i := uint64(1); i < 64; i++ {
		id := jsonNumber(i)
		p.acks[id] = nativeAck{RequestID: id, State: "completed"}
	}
	if err := p.control([]byte(`{"request_id":"download-1","state":"completed"}`), now); err != nil {
		t.Fatal("coalescing an existing receipt must not consume another queue slot", err)
	}
	for _, raw := range []string{
		`{"request_id":"bad","state":"progress"}`,
		`{"request_id":"bad","state":"progress","progress":{"percentage":101,"total":100}}`,
		`{"request_id":"bad","state":"progress","progress":{"downloaded":-1}}`,
	} {
		if p.control([]byte(raw), now) == nil {
			t.Fatal("invalid progress envelope accepted")
		}
	}
}
