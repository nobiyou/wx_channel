package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDarwinFinderCommandAutoDiscover(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "Library/Containers/com.tencent.xinWeChat/Data/Documents/app_data/radium/users/acct/xworker/liteapp/local/packages/pkg/engineConfig/15/dist")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "engineConfig.json")
	const original = `{"featureSwitch":{"handleFinder":true},"other":"unchanged"}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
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
