package liteapp

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBundledDLLExtractionIsolatesConcurrentRunsAndCleanup(t *testing.T) {
	root := t.TempDir()
	untouched := filepath.Join(root, "unrelated-file")
	if err := os.WriteFile(untouched, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	payload := []byte("embedded-runtime-fixture")
	first, clearFirst, err := writeBundledDLL(root, payload)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clearFirst() })
	second, clearSecond, err := writeBundledDLL(root, payload)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clearSecond() })
	if first == second || !filepath.IsAbs(first) {
		t.Fatal("concurrent runs must own separate absolute DLL paths")
	}
	if data, err := os.ReadFile(first); err != nil || !bytes.Equal(data, payload) {
		t.Fatal("embedded DLL bytes changed during extraction")
	}
	if err := clearFirst(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatal("owned runtime file survived cleanup")
	}
	if data, err := os.ReadFile(second); err != nil || !bytes.Equal(data, payload) {
		t.Fatal("cleanup removed another run's DLL")
	}
	if data, err := os.ReadFile(untouched); err != nil || string(data) != "keep" {
		t.Fatal("cleanup touched an unrelated cache file")
	}
}

func TestBundledDLLExtractionReportsUnavailableCache(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if path, cleanup, err := writeBundledDLL(blocked, []byte("payload")); err == nil || path != "" || cleanup != nil {
		t.Fatal("unavailable cache must fail before exposing a runtime path")
	}
}

func nativeDLLForTest(t *testing.T, path string) string {
	t.Helper()
	if path != "embedded" {
		return path
	}
	file, cleanup, err := extractBundledDLL()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	return file
}
