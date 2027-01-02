package app

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"wx_channel/internal/config"
	"wx_channel/internal/finderconfig"
)

func TestFinderWebStartupConsole(t *testing.T) {
	first := finderconfig.Result{Path: "first", Before: true, Changed: true}
	second := finderconfig.Result{Path: "second", Before: true, After: true}
	cases := []struct {
		name                 string
		report               finderconfig.WebReport
		wantMac, wantDefault []string
	}{
		{"discovery", finderconfig.WebReport{DiscoverErr: errors.New("没有读取权限")}, []string{"没有读取权限", "后台重试"}, []string{"旧版微信可直接代理使用"}},
		{"write", finderconfig.WebReport{UnclosedCount: 1, ApplyErr: errors.New("无法写入备份")}, []string{"无法写入备份", "后台重试"}, []string{"请完全退出微信", "后台每5秒检测"}},
		{"partial", finderconfig.WebReport{
			StatusResults: []finderconfig.Result{first, second}, Results: []finderconfig.Result{first},
			UnclosedCount: 2, ChangedCount: 1, ApplyErr: errors.New("微信重新启动"),
		}, []string{"已修改 1 份", "微信重新启动", "后台重试"}, []string{"检测到 2 份微信配置尚未关闭 LiteApp"}},
		{"checked", finderconfig.WebReport{Results: []finderconfig.Result{{Path: "first"}}}, []string{"已核对 1 份", "handleFinder=false"}, []string{"已核对 1 份微信配置", "均已关闭 LiteApp"}},
		{"changed", finderconfig.WebReport{Results: []finderconfig.Result{first}, ChangedCount: 1}, []string{"已修改 1 份", "handleFinder=false"}, []string{"已自动关闭 1 份配置的 LiteApp 接管"}},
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
			want := tc.wantDefault
			if runtime.GOOS == "darwin" {
				want = tc.wantMac
			}
			for _, word := range want {
				if !strings.Contains(output, word) {
					t.Errorf("missing %q in %s", word, output)
				}
			}
			if runtime.GOOS != "darwin" {
				return
			}
			for _, word := range []string{"已就绪", "已连接", "请完全退出微信"} {
				if strings.Contains(output, word) {
					t.Errorf("incorrect %q in %s", word, output)
				}
			}
		})
	}
}
