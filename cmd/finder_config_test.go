package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func finderCommand(t *testing.T, guard func() error) (*cobra.Command, *bytes.Buffer, *int) {
	t.Helper()
	started := new(int)
	command := &cobra.Command{Use: "test", SilenceUsage: true, SilenceErrors: true, Run: func(*cobra.Command, []string) { *started++ }}
	output := new(bytes.Buffer)
	command.SetOut(output)
	command.SetErr(output)
	registerFinderFlags(command, guard)
	return command, output, started
}

func finderFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "engineConfig.json")
	if err := os.WriteFile(path, []byte(`{"featureSwitch":{"handleFinder":true,"handleFinderLive":false},"other":42}`), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFinderFlagsDefaultDoesNotTouchWeChat(t *testing.T) {
	command, _, started := finderCommand(t, func() error { t.Fatal("default startup inspected WeChat"); return nil })
	command.SetArgs(nil)
	if err := command.Execute(); err != nil || *started != 1 {
		t.Fatalf("default startup changed: %d %v", *started, err)
	}
}

func TestFinderFlagsStatusWebRestoreUseSameRealConfigFlow(t *testing.T) {
	path := finderFixture(t)
	original, _ := os.ReadFile(path)
	for _, mode := range []string{"status", "web", "restore"} {
		command, output, started := finderCommand(t, func() error { return nil })
		command.SetArgs([]string{"--finder-mode", mode, "--finder-config", path})
		if err := command.Execute(); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if (*started == 1) != (mode == "web") || !strings.Contains(output.String(), "handleFinder=") {
			t.Fatalf("%s startup/output: %d %s", mode, *started, output)
		}
		current, _ := os.ReadFile(path)
		if mode == "web" {
			if !bytes.Contains(current, []byte(`"handleFinder":false`)) || !strings.Contains(output.String(), "原始备份:") {
				t.Fatal("web mode did not apply before startup", string(current), output)
			}
		} else if !bytes.Equal(current, original) {
			t.Fatal("status modified config or restore lost original", mode, string(current))
		}
	}
}

func TestFinderFlagsRejectRunningWeChatAndBadArguments(t *testing.T) {
	path := finderFixture(t)
	original, _ := os.ReadFile(path)
	blocked := errors.New("请完全退出微信")
	for _, args := range [][]string{{"--finder-mode", "web", "--finder-config", path}, {"--finder-mode", "unknown"}, {"--finder-config", path}} {
		command, _, started := finderCommand(t, func() error { return blocked })
		command.SetArgs(args)
		if err := command.Execute(); err == nil || *started != 0 {
			t.Fatalf("invalid args or running WeChat started app: %v", args)
		}
	}
	current, _ := os.ReadFile(path)
	if !bytes.Equal(current, original) {
		t.Fatal("rejected startup modified config")
	}
}

func TestFinderFlagsHelpRemainsReadOnly(t *testing.T) {
	command, output, started := finderCommand(t, func() error { t.Fatal("help inspected WeChat"); return nil })
	command.SetArgs([]string{"--help"})
	if err := command.Execute(); err != nil || *started != 0 || !strings.Contains(output.String(), "--finder-mode") || !strings.Contains(output.String(), "--finder-config") {
		t.Fatal("missing flag help or unexpected startup", err, output)
	}
}
