//go:build windows && amd64

package liteapp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestNativeSessionLeaseRejectsDuplicateAndReleases(t *testing.T) {
	pid := uint32(os.Getpid())
	lease, err := nativeSessionLease(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if lease != 0 {
			windows.CloseHandle(lease)
		}
	})
	if duplicate, err := nativeSessionLease(pid); !errors.Is(err, errNativeBusy) {
		if duplicate != 0 {
			windows.CloseHandle(duplicate)
		}
		t.Fatalf("duplicate native bridge was not rejected: %v", err)
	}
	windows.CloseHandle(lease)
	lease = 0
	again, err := nativeSessionLease(pid)
	if err != nil {
		t.Fatalf("session lease survived owner shutdown: %v", err)
	}
	windows.CloseHandle(again)
}

func TestNativeInjectionCloseAfterTargetExit(t *testing.T) {
	if os.Getenv("WX_CHANNEL_NATIVE_EXIT_CHILD") == "1" {
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(executable, "-test.run=^TestNativeInjectionCloseAfterTargetExit$")
	child.Env = append(os.Environ(), "WX_CHANNEL_NATIVE_EXIT_CHILD=1")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(child.Process.Pid))
	if err != nil {
		child.Wait()
		t.Fatal(err)
	}
	if err := child.Wait(); err != nil {
		windows.CloseHandle(process)
		t.Fatal(err)
	}
	if err := (&nativeInjection{process: process}).close(); err != nil {
		t.Fatalf("exited browser must not block reconnect: %v", err)
	}
}

// Opt-in lifecycle test injects only into this isolated Go test process. It has
// no flue.dll: the DLL must refuse hooks, report the mismatch, and fully unload.
func TestNativeDLLRejectsUnrelatedProcessAndUnloads(t *testing.T) {
	dll := os.Getenv("WX_CHANNEL_TEST_NATIVE_DLL")
	if dll == "" {
		t.Skip("requires the locally built native test DLL")
	}
	dll = nativeDLLForTest(t, dll)
	// Checking module removal alone misses runtime callbacks into unmapped code
	// during thread/process exit. Require the complete child to exit normally.
	if os.Getenv("WX_CHANNEL_NATIVE_LIFECYCLE_CHILD") != "1" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		child := exec.CommandContext(ctx, executable, "-test.run=^TestNativeDLLRejectsUnrelatedProcessAndUnloads$", "-test.v")
		child.Env = append(os.Environ(), "WX_CHANNEL_NATIVE_LIFECYCLE_CHILD=1")
		if output, err := child.CombinedOutput(); err != nil {
			if len(output) > 4096 {
				output = output[:4096]
			}
			t.Fatalf("native lifecycle child failed to exit cleanly: %v\n%s", err, output)
		}
		return
	}
	rva, err := nativeStartRVA(dll)
	if err != nil {
		t.Fatal(err)
	}
	modules, err := nativeModules(uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	target := nativeTarget{pid: uint32(os.Getpid()), modules: modules}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	refused := false
	err = runNativeSession(ctx, target, dll, rva, false, make(chan []byte), func(event any) error {
		raw, _ := json.Marshal(event)
		var value nativeWireEvent
		_ = json.Unmarshal(raw, &value)
		if value.Kind == "unsupported_runtime" {
			refused = true
		}
		return nil
	})
	if !refused || !errors.Is(err, errNativeUnsupported) {
		t.Fatalf("unrelated native host was not rejected cleanly: %v", err)
	}
	modules, err = nativeModules(target.pid)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := modules[strings.ToLower(filepath.Base(dll))]; exists {
		t.Fatal("native DLL remained loaded after unsupported-host rejection")
	}
	// Exercise shutdown before accept as well as the normal response path. The
	// accepted pipe must not survive cancellation and strand the native worker.
	stoppedCtx, stop := context.WithCancel(context.Background())
	stop()
	target.modules = modules
	err = runNativeSession(stoppedCtx, target, dll, rva, false, make(chan []byte), func(any) error { return nil })
	if errors.Is(err, errNativeRetained) {
		t.Fatal(err)
	}
	modules, err = nativeModules(target.pid)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := modules[strings.ToLower(filepath.Base(dll))]; exists {
		t.Fatal("native DLL survived cancellation during pipe connection")
	}
}

func TestLiveNativeBrowserPreflight(t *testing.T) {
	if os.Getenv("WX_CHANNEL_TEST_NATIVE_DLL") == "" {
		t.Skip("requires explicitly enabled local native validation")
	}
	targets, err := nativeBrowsers()
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		t.Logf("NATIVE_BROWSER_PREFLIGHT pid=%d supported=%t", target.pid, nativeRuntimeSupported(target))
	}
	if len(targets) == 0 {
		t.Fatal("no eligible local LiteApp browser process found")
	}
}

// Opt-in native smoke test: no helper process, proxy/config changes or downloads.
func TestLiveNativeDLLPageSession(t *testing.T) {
	dll := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_DLL")
	if dll == "" {
		t.Skip("requires explicitly enabled native LiteApp validation")
	}
	targets, err := nativeBrowsers()
	if err != nil || len(targets) == 0 {
		t.Fatalf("native browser unavailable: %v", err)
	}
	target := targets[0]
	if !nativeRuntimeSupported(target) {
		t.Fatal("unsupported native browser runtime")
	}
	rva, err := nativeStartRVA(dll)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	ready, mounted := false, false
	err = runNativeSession(ctx, target, dll, rva, true, make(chan []byte), func(event any) error {
		raw, _ := json.Marshal(event)
		var value struct {
			Kind        string `json:"kind"`
			Mounted     int    `json:"mounted"`
			SearchReady int    `json:"search_ready"`
			Candidates  int    `json:"candidates"`
			Executions  int    `json:"executions"`
		}
		_ = json.Unmarshal(raw, &value)
		if value.Kind == "ready" {
			ready = true
			t.Log("LIVE_NATIVE_DLL_READY")
		}
		if value.Kind == "page_health" && value.Executions%10 == 0 {
			t.Logf("LIVE_NATIVE_PROGRESS mounted=%d candidates=%d executions=%d search_ready=%d", value.Mounted, value.Candidates, value.Executions, value.SearchReady)
		}
		if value.Kind == "page_health" && value.Mounted > 0 && value.SearchReady > 0 {
			mounted = true
			t.Logf("LIVE_NATIVE_PAGE_OK mounted=%d candidates=%d executions=%d", value.Mounted, value.Candidates, value.Executions)
			cancel()
		}
		return nil
	})
	if err != nil || !ready || !mounted {
		t.Fatalf("native page session failed: ready=%t mounted=%t err=%v", ready, mounted, err)
	}
	modules, err := nativeModules(target.pid)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := modules[strings.ToLower(filepath.Base(dll))]; exists {
		t.Fatal("native module remained after live session shutdown")
	}
	t.Log("LIVE_NATIVE_DETACH_OK")
}
