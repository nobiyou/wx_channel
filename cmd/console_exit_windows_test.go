//go:build windows

package cmd

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Exercise the actual Win32 console detection in an isolated hidden console,
// rather than assuming an Explorer parent or testing only a supplied bool.
func TestStandaloneConsoleInNewWindowsConsole(t *testing.T) {
	const reportKey = "WX_CHANNEL_CONSOLE_TEST_REPORT"
	if report := os.Getenv(reportKey); report != "" {
		result := "not-standalone"
		if standaloneConsole() {
			result = "standalone"
		}
		if err := os.WriteFile(report, []byte(result), 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	report := filepath.Join(t.TempDir(), "console-result.txt")
	t.Setenv(reportKey, report)
	application, err := windows.UTF16PtrFromString(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	line, err := windows.UTF16PtrFromString(syscall.EscapeArg(os.Args[0]) + " -test.run=^TestStandaloneConsoleInNewWindowsConsole$")
	if err != nil {
		t.Fatal(err)
	}
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Flags: windows.STARTF_USESHOWWINDOW, ShowWindow: windows.SW_HIDE}
	var process windows.ProcessInformation
	if err := windows.CreateProcess(application, line, nil, nil, false, windows.CREATE_NEW_CONSOLE, nil, nil, &startup, &process); err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(process.Process)
	defer windows.CloseHandle(process.Thread)
	wait, err := windows.WaitForSingleObject(process.Process, 10000)
	if err != nil || wait != windows.WAIT_OBJECT_0 {
		_ = windows.TerminateProcess(process.Process, 1)
		t.Fatalf("own console test child failed to exit: %v %d", err, wait)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(process.Process, &code); err != nil || code != 0 {
		t.Fatalf("console child exit=%d: %v", code, err)
	}
	result, err := os.ReadFile(report)
	if err != nil || string(result) != "standalone" {
		t.Fatalf("new console not detected: %q %v", result, err)
	}
}
