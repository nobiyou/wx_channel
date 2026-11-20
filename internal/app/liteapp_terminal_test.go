package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"wx_channel/internal/liteapp"
	"wx_channel/internal/utils"
)

func TestLiteAppDownloadTerminalPreservesResultsAndHidesPayloads(t *testing.T) {
	const childEnv = "WX_CHANNEL_DOWNLOAD_TERMINAL_TEST"
	if os.Getenv(childEnv) != "child" {
		command := exec.Command(os.Args[0], "-test.run=^TestLiteAppDownloadTerminalPreservesResultsAndHidesPayloads$", "-test.v")
		command.Dir = t.TempDir()
		command.Env = append(os.Environ(), childEnv+"=child")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("download terminal failed: %v\n%s", err, output)
		}
		for _, phrase := range []string{"页面下载", "视频", "封面", "完成", "失败", "已取消", "下载标题", "xWT111"} {
			if !strings.Contains(string(output), phrase) {
				t.Fatalf("terminal missing %q: %s", phrase, output)
			}
		}
		return
	}
	path := filepath.Join(t.TempDir(), "download.log")
	if err := utils.InitLoggerWithRotation(utils.INFO, path, 5); err != nil {
		t.Fatal(err)
	}
	defer utils.GetLogger().Close()
	for _, spec := range []struct {
		action string
		err    error
	}{{"video", nil}, {"cover", nil}, {"video", errors.New("private-token")}, {"cover", context.Canceled}} {
		err := runLiteAppDownload(liteapp.PageDownload{Action: spec.action, RecordID: "123", FileFormat: "mp4\n伪造行", Raw: "private-token", SourceURL: "private-token"}, liteapp.DownloadLogInfo{Title: "下载标题\n伪造行", Format: "xWT111"}, func() error { return spec.err })
		if err != spec.err {
			t.Fatal("logging changed the download result")
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	log := string(raw)
	for phrase, count := range map[string]int{"[页面下载] 开始": 4, "[页面下载] 完成": 2, "[页面下载] 失败": 1, "[页面下载] 已取消": 1} {
		if strings.Count(log, phrase) != count {
			t.Fatalf("unexpected %q count: %s", phrase, log)
		}
	}
	if strings.Count(log, "下载标题") != 8 || strings.Count(log, "xWT111") != 8 {
		t.Fatal("start and final outcomes must use the prepared title/format", log)
	}
	if strings.Contains(log, "private-token") || strings.Contains(log, "mp4\n伪造行") {
		t.Fatal("sensitive payload or control characters leaked")
	}
}
