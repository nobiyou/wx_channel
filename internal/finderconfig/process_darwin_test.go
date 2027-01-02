package finderconfig

import (
	"errors"
	"strings"
	"testing"
)

func TestDarwinEnsureWeChatStoppedAllowsUnrelatedApps(t *testing.T) {
	const processes = `/sbin/launchd
./wx_channel_darwin
/tmp/WeChat/Backups
/Applications/WeChat Tools.app/Contents/MacOS/WeChat Tools
/Applications/WeChat.app/Contents/Frameworks/crashpad_handler
/Applications/Other.app/Contents/MacOS/WeApp
/Applications/Other.app/Contents/MacOS/Other Helper (Renderer)
/tmp/WeChat Helper Utility
`
	if err := checkWeChatProcesses([]byte(processes), nil); err != nil {
		t.Fatalf("no WeChat process running: %v", err)
	}
}

func TestDarwinEnsureWeChatStoppedBlocksActiveProcesses(t *testing.T) {
	const app = "/Applications/WeChat.app/Contents/MacOS/"
	const appEx = app + "WeChatAppEx.app/Contents/"
	for _, name := range []string{
		app + "WeChat",
		app + "WeChatHelper.app/Contents/MacOS/WeChatHelper",
		appEx + "MacOS/WeChatAppEx",
		appEx + "Frameworks/WeChatAppEx Framework.framework/Versions/C/Helpers/WeApp.app/Contents/MacOS/WeApp",
		"WeChat Helper",
		"WeChat Helper (Renderer)",
		"WeChatAppEx Helper",
		"WeChatAppEx Helper (GPU)",
		"Weixin",
		"WeixinAppEx",
	} {
		t.Run(name, func(t *testing.T) {
			processes := "/sbin/launchd\n  " + name + "\n/bin/ps\n"
			if err := checkWeChatProcesses([]byte(processes), nil); err == nil || !strings.Contains(err.Error(), "退出微信") {
				t.Fatalf("expected request to quit WeChat for %q, got %v", name, err)
			}
		})
	}
}

func TestDarwinEnsureWeChatStoppedRejectsInconclusiveChecks(t *testing.T) {
	t.Run("partial output on failure", func(t *testing.T) {
		failure := errors.New("ps failed")
		if err := checkWeChatProcesses([]byte("/sbin/launchd\n"), failure); !errors.Is(err, failure) || !strings.Contains(err.Error(), "微信进程") {
			t.Fatalf("expected process check error including original cause, got %v", err)
		}
	})
	t.Run("empty process list", func(t *testing.T) {
		if err := checkWeChatProcesses([]byte(" \n\t"), nil); err == nil {
			t.Fatal("an empty process list cannot confirm WeChat has exited")
		}
	})
}
