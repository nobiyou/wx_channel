package app

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"wx_channel/internal/config"
	"wx_channel/internal/finderconfig"
)

func TestFinderWebStartupConsole(t *testing.T) {
	first := finderconfig.Result{Path: "first", Before: true, Changed: true}
	second := finderconfig.Result{Path: "second", Before: true, After: true}
	cases := []struct {
		name   string
		report finderconfig.WebReport
		want   []string
	}{
		{"discovery", finderconfig.WebReport{DiscoverErr: errors.New("没有读取权限")}, []string{"没有读取权限", "后台重试"}},
		{"write", finderconfig.WebReport{UnclosedCount: 1, ApplyErr: errors.New("无法写入备份")}, []string{"无法写入备份", "后台重试"}},
		{"partial", finderconfig.WebReport{
			StatusResults: []finderconfig.Result{first, second}, Results: []finderconfig.Result{first},
			UnclosedCount: 2, ChangedCount: 1, ApplyErr: errors.New("微信重新启动"),
		}, []string{"已修改 1 份", "微信重新启动", "后台重试"}},
		{"checked", finderconfig.WebReport{Results: []finderconfig.Result{{Path: "first"}}}, []string{"已核对 1 份", "handleFinder=false"}},
		{"changed", finderconfig.WebReport{Results: []finderconfig.Result{first}, ChangedCount: 1}, []string{"已修改 1 份", "handleFinder=false"}},
	}
	for _, tc := range cases {
		if scenario := os.Getenv("WX_CHANNEL_FINDER_LOG_TEST"); scenario != "" {
			if scenario == tc.name {
				tc.report.Enabled = true
				(&App{Cfg: &config.Config{}, FinderWebReport: &tc.report}).logFinderWebStartup()
				return
			}
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			// The logger captures stdout at initialization. Keep global state in a separate process.
			cmd := exec.Command(os.Args[0], "-test.run=^TestFinderWebStartupConsole$")
			cmd.Dir = t.TempDir()
			cmd.Env = append(os.Environ(), "WX_CHANNEL_FINDER_LOG_TEST="+tc.name)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			output := string(out)
			for _, word := range tc.want {
				if !strings.Contains(output, word) {
					t.Errorf("missing %q in %s", word, output)
				}
			}
			for _, word := range []string{"已就绪", "已连接", "请完全退出微信"} {
				if strings.Contains(output, word) {
					t.Errorf("incorrect %q in %s", word, output)
				}
			}
		})
	}
}
