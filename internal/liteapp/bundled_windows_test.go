//go:build windows && amd64

package liteapp

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedDLLBridgeCleansRuntimeOnShutdown(t *testing.T) {
	if DefaultDLL() == "" {
		t.Skip("requires liteapp_embedded build")
	}
	cache := t.TempDir()
	t.Setenv("LocalAppData", cache)
	bridge := New(Options{DLL: DefaultDLL()}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := bridge.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if bridge.Snapshot().State != "stopped" {
		t.Fatal("embedded bridge did not stop cleanly")
	}
	entries, err := os.ReadDir(filepath.Join(cache, "wx_channel", "liteapp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("embedded bridge left its private runtime behind after shutdown")
	}
}

func TestEmbeddedDLLLoadsAndUnloadsWithoutExternalRuntime(t *testing.T) {
	if DefaultDLL() == "" {
		t.Skip("requires liteapp_embedded build")
	}
	t.Setenv("WX_CHANNEL_TEST_NATIVE_DLL", "embedded")
	TestNativeDLLRejectsUnrelatedProcessAndUnloads(t)
}

func TestEmbeddedDLLHasOnlySystemDependencies(t *testing.T) {
	if DefaultDLL() == "" {
		t.Skip("requires liteapp_embedded build")
	}
	t.Setenv("WX_CHANNEL_TEST_NATIVE_DLL", "embedded")
	TestNativeDLLHasNoInterpreterOrCompilerRuntimeDependency(t)
}
