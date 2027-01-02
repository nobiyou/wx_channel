//go:build !windows && !darwin

package finderconfig

import (
	"errors"
	"os"
)

func EnsureWeChatStopped() error {
	return errors.New("视频号网页回退配置目前仅支持 Windows 和 macOS 微信")
}

func replaceFile(from, to string) error { return os.Rename(from, to) }
