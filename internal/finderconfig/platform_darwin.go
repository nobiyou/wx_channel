package finderconfig

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var weChatProcessName = regexp.MustCompile(`(?i)^(wechat|weixin)(appex)?( ?helper( \([^)]+\))?)?$`)

func EnsureWeChatStopped() error {
	// Read executable names, including long helper paths, never command arguments.
	return checkWeChatProcesses(exec.Command("/bin/ps", "-axww", "-o", "comm=").Output())
}

func checkWeChatProcesses(output []byte, err error) error {
	if err != nil {
		return fmt.Errorf("检查微信进程失败，拒绝修改配置: %w", err)
	}
	processes := strings.TrimSpace(string(output))
	if processes == "" {
		return errors.New("检查微信进程时未获取到进程列表，拒绝修改配置")
	}
	for line := range strings.Lines(processes) {
		path := strings.TrimSpace(line)
		name := filepath.Base(path)
		// WeApp is a generic name. Only count the helper inside WeChatAppEx.
		weApp := name == "WeApp" && strings.Contains(path, "/WeChatAppEx.app/Contents/")
		if weChatProcessName.MatchString(name) || weApp {
			return errors.New("微信或视频号进程仍在运行，请按 ⌘Q 完全退出微信后重试，配置未继续修改")
		}
	}
	return nil
}

func replaceFile(from, to string) error { return os.Rename(from, to) }
