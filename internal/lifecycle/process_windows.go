//go:build windows

package lifecycle

import (
	"context"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

type tasklistProcessProbe struct{}

func newProcessProbe() ProcessProbe {
	return tasklistProcessProbe{}
}

func (tasklistProcessProbe) Running(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, fmt.Errorf("snapshot processes %s: %w", wechatProcessName, err)
	}
	defer syscall.CloseHandle(snap)

	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(snap, &entry); err != nil {
		return false, fmt.Errorf("enumerate processes %s: %w", wechatProcessName, err)
	}

	target := strings.ToLower(wechatProcessName)
	for {
		if strings.ToLower(syscall.UTF16ToString(entry.ExeFile[:])) == target {
			return true, nil
		}
		if err := syscall.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return false, nil
}
