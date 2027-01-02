package cmd

import (
	"strings"
	"testing"
)

func TestDarwinFinderCommandAutoDiscover(t *testing.T) {
	home := t.TempDir()
	path := finderResource(t, home, "darwin")
	original := contentsForFinderTest(t, path)
	for _, mode := range []string{"status", "web", "restore"} {
		command, out, started := finderCommand(t, func() error {
			if mode == "status" {
				t.Fatal("unexpected process check")
			}
			return nil
		})
		t.Setenv("HOME", home)
		t.Setenv("APPDATA", t.TempDir()) // Ignore Windows paths inherited from the shell.
		command.SetArgs([]string{"--finder-mode", mode})
		if err := command.Execute(); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if mode == "status" && !strings.Contains(out.String(), "handleFinder=true") {
			t.Fatalf("bad status %s", out)
		}
		want := original
		if mode == "web" {
			want = strings.Replace(original, "true", "false", 1)
		}
		if got := contentsForFinderTest(t, path); got != want || (*started == 1) != (mode == "web") {
			t.Fatalf("%s: got %s, started=%d", mode, got, *started)
		}
	}
}

func TestFinderDirectoryArgumentDoesNotStartService(t *testing.T) {
	command, _, started := finderCommand(t, func() error { t.Fatal("invalid target tried to write"); return nil })
	command.SetArgs([]string{"--finder-config", t.TempDir()})
	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "engineConfig.json") || *started != 0 {
		t.Fatalf("expected a file path error before startup: err=%v runs=%d", err, *started)
	}
}
