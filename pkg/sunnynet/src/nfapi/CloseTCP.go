//go:build windows
// +build windows

package NFapi

import (
	"github.com/qtgolang/SunnyNet/src/iphlpapi"
	"strings"
	"syscall"
	"unsafe"
)

// ClosePidTCP 关闭指定进程的所有TCP连接
func ClosePidTCP(PID int) {
	iphlpapi.CloseCurrentSocket(PID, AF_INET)
	iphlpapi.CloseCurrentSocket(PID, AF_INET6)

}

// CloseNameTCP 关闭指定进程的所有TCP连接
func CloseNameTCP(processName string) {
	a := GetPIDByName(processName)
	for i := 0; i < len(a); i++ {
		iphlpapi.CloseCurrentSocket(a[i], AF_INET)
		iphlpapi.CloseCurrentSocket(a[i], AF_INET6)
	}
}

// GetPIDByName 根据进程名获取进程 PID（使用 Windows CreateToolhelp32Snapshot，避免 tasklist.exe 卡死）
func GetPIDByName(processName string) []int {
	var pidArr []int
	target := strings.ToLower(strings.TrimSpace(processName))
	if target == "" {
		return pidArr
	}

	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return pidArr
	}
	defer syscall.CloseHandle(snap)

	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(snap, &entry); err != nil {
		return pidArr
	}

	for {
		exeName := syscall.UTF16ToString(entry.ExeFile[:])
		if strings.ToLower(exeName) == target {
			pidArr = append(pidArr, int(entry.ProcessID))
		}
		if err := syscall.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return pidArr
}
