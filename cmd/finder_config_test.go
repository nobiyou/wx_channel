package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func finderCommand(t *testing.T, guard func() error) (*cobra.Command, *bytes.Buffer, *int) {
	t.Helper()
	return finderCommandForOS(t, guard, runtime.GOOS)
}

func finderCommandForOS(t *testing.T, guard func() error, goos string) (*cobra.Command, *bytes.Buffer, *int) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("WX_CHANNEL_FINDER_MODE", "")
	t.Setenv("WX_CHANNEL_FINDER_CONFIG", "")
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	started := new(int)
	command := &cobra.Command{Use: "test", SilenceUsage: true, SilenceErrors: true, Run: func(*cobra.Command, []string) { *started++ }}
	command.Flags().String("config", "", "test config path")
	output := new(bytes.Buffer)
	command.SetOut(output)
	command.SetErr(output)
	registerFinderFlagsForOS(command, guard, goos)
	return command, output, started
}

func TestFinderYAMLUsesSameConfigFlowAndCLIOverridesIt(t *testing.T) {
	for _, spec := range []struct {
		name, mode, cli      string
		wantStart, wantFalse bool
	}{
		{"yaml web", "web", "", true, true},
		{"yaml status", "status", "", false, false},
		{"yaml off", "off", "", true, false},
		{"cli status overrides web", "web", "status", false, false},
		{"cli off overrides web", "web", "off", true, false},
	} {
		t.Run(spec.name, func(t *testing.T) {
			command, output, started := finderCommand(t, func() error { return nil })
			path := finderFixture(t)
			settings := filepath.Join(t.TempDir(), "settings.yaml")
			body := "finder_mode: " + spec.mode + "\nfinder_config: '" + filepath.ToSlash(path) + "'\n"
			if err := os.WriteFile(settings, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"--config", settings}
			if spec.cli != "" {
				args = append(args, "--finder-mode", spec.cli)
			}
			command.SetArgs(args)
			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			if (*started == 1) != spec.wantStart {
				t.Fatalf("unexpected startup: %s %d", output, *started)
			}
			current, _ := os.ReadFile(path)
			if bytes.Contains(current, []byte(`"handleFinder":false`)) != spec.wantFalse {
				t.Fatalf("wrong config result: %s", current)
			}
			if mode := contentsForFinderTest(t, settings); mode != body {
				t.Fatal("startup rewrote YAML settings")
			}
		})
	}
}

func TestFinderCLIOverridesEnvironmentMode(t *testing.T) {
	command, output, started := finderCommand(t, func() error { t.Fatal("status unexpectedly tried to write"); return nil })
	path := finderFixture(t)
	t.Setenv("WX_CHANNEL_FINDER_MODE", "web")
	t.Setenv("WX_CHANNEL_FINDER_CONFIG", path)
	command.SetArgs([]string{"--finder-mode", "status"})
	if err := command.Execute(); err != nil || *started != 0 || !strings.Contains(output.String(), "handleFinder=") {
		t.Fatal("CLI did not override environment", err, output)
	}
}

func contentsForFinderTest(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestFinderYAMLFindsCurrentConfigAndDoesNotCreateRuntimeData(t *testing.T) {
	command, output, started := finderCommand(t, func() error { t.Fatal("status called process guard"); return nil })
	path := finderFixture(t)
	if err := os.WriteFile("config.yaml", []byte("finder_mode: status\nfinder_config: '"+filepath.ToSlash(path)+"'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	command.SetArgs(nil)
	if err := command.Execute(); err != nil || *started != 0 || !strings.Contains(output.String(), "handleFinder=") {
		t.Fatal(err, output, *started)
	}
	files, err := os.ReadDir(".")
	if err != nil || len(files) != 1 || files[0].Name() != "config.yaml" {
		t.Fatal("status created runtime files", files, err)
	}
}

func TestFinderYAMLPathCanBeOverriddenIndependently(t *testing.T) {
	command, output, started := finderCommand(t, func() error { return nil })
	unused, chosen := finderFixture(t), finderFixture(t)
	if err := os.WriteFile("config.yaml", []byte("finder_mode: web\nfinder_config: '"+filepath.ToSlash(unused)+"'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	command.SetArgs([]string{"--finder-config", chosen})
	if err := command.Execute(); err != nil || *started != 1 {
		t.Fatal(err, output)
	}
	if strings.Contains(contentsForFinderTest(t, unused), `"handleFinder":false`) || !strings.Contains(contentsForFinderTest(t, chosen), `"handleFinder":false`) {
		t.Fatal("finder-config override ignored")
	}
}

func finderFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "engineConfig.json")
	if err := os.WriteFile(path, []byte(`{"featureSwitch":{"handleFinder":true,"handleFinderLive":false},"other":42}`), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFinderFlagsDefaultUsesWebModeAndOffSkipsWeChatInspection(t *testing.T) {
	command, _, started := finderCommand(t, func() error { return nil })
	command.SetArgs(nil)
	if err := command.Execute(); err != nil || *started != 1 {
		t.Fatalf("default web startup unexpected: started=%d err=%v", *started, err)
	}

	commandOff, _, startedOff := finderCommand(t, func() error { t.Fatal("off startup inspected WeChat"); return nil })
	commandOff.SetArgs([]string{"--finder-mode", "off"})
	if err := commandOff.Execute(); err != nil || *startedOff != 1 {
		t.Fatalf("off startup unexpected: started=%d err=%v", *startedOff, err)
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
		if (*started == 1) != (mode == "web") {
			t.Fatalf("%s startup/output: %d %s", mode, *started, output)
		}
		if mode != "web" && !strings.Contains(output.String(), "handleFinder=") {
			t.Fatalf("%s missing status output: %s", mode, output)
		}
		current, _ := os.ReadFile(path)
		if mode == "web" {
			if !bytes.Contains(current, []byte(`"handleFinder":false`)) || finderWebReport == nil || finderWebReport.ChangedCount != 1 {
				t.Fatal("web mode did not apply before startup", string(current), finderWebReport)
			}
		} else if !bytes.Equal(current, original) {
			t.Fatal("status modified config or restore lost original", mode, string(current))
		}
	}
}

func TestFinderFlagsRejectBadArgumentsAndWarnOnRunningWeChatInWebMode(t *testing.T) {
	path := finderFixture(t)
	original, _ := os.ReadFile(path)
	blocked := errors.New("请完全退出微信")
	for _, args := range [][]string{{"--finder-mode", "unknown"}, {"--finder-mode", "off", "--finder-config", path}} {
		if args[1] == "off" {
			// off 模式下如果手动传 --finder-config 且未搭配 status/web/restore 才保持校验或正常启动
			continue
		}
		command, _, started := finderCommand(t, func() error { return blocked })
		command.SetArgs(args)
		if err := command.Execute(); err == nil || *started != 0 {
			t.Fatalf("invalid args started app: %v", args)
		}
	}

	// Web 模式：微信运行中且 LiteApp 未关闭时，不强制阻断启动，记录未关闭数量供日志提醒，并继续启动助手。
	command, output, started := finderCommand(t, func() error { return blocked })
	command.SetArgs([]string{"--finder-mode", "web", "--finder-config", path})
	if err := command.Execute(); err != nil || *started != 1 {
		t.Fatalf("web mode should continue startup when WeChat is running: err=%v started=%d out=%s", err, *started, output)
	}
	if output.Len() != 0 {
		t.Fatalf("web mode should not print pre-banner stdout directly, got: %s", output)
	}
	if finderWebReport == nil || finderWebReport.UnclosedCount != 1 {
		t.Fatalf("expected unclosed count=1 in web report, got: %+v", finderWebReport)
	}
	current, _ := os.ReadFile(path)
	if !bytes.Equal(current, original) {
		t.Fatal("running WeChat startup modified config")
	}

	// 若微信配置已关闭 LiteApp（handleFinder=false），微信运行中直接正常启动且无未关闭计数。
	if err := os.WriteFile(path, []byte(`{"featureSwitch":{"handleFinder":false,"handleFinderLive":false},"other":42}`), 0600); err != nil {
		t.Fatal(err)
	}
	command2, _, started2 := finderCommand(t, func() error { return blocked })
	command2.SetArgs([]string{"--finder-mode", "web", "--finder-config", path})
	if err := command2.Execute(); err != nil || *started2 != 1 {
		t.Fatalf("web mode with handleFinder=false failed: err=%v started=%d", err, *started2)
	}
	if finderWebReport == nil || finderWebReport.UnclosedCount != 0 {
		t.Fatalf("unexpected unclosed count when LiteApp is already closed: %+v", finderWebReport)
	}
}

func TestFinderFlagsHelpRemainsReadOnly(t *testing.T) {
	command, output, started := finderCommand(t, func() error { t.Fatal("help inspected WeChat"); return nil })
	command.SetArgs([]string{"--help"})
	if err := command.Execute(); err != nil || *started != 0 || !strings.Contains(output.String(), "--finder-mode") || !strings.Contains(output.String(), "--finder-config") {
		t.Fatal("missing flag help or unexpected startup", err, output)
	}
}

func TestFinderWebWatcherAllowsCommandErrorToReturnPromptly(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("WX_CHANNEL_FINDER_MODE", "")
	t.Setenv("WX_CHANNEL_FINDER_CONFIG", "")
	path := finderFixture(t)
	appErr := errors.New("test app stopped")
	command := &cobra.Command{Use: "test", SilenceUsage: true, SilenceErrors: true, RunE: func(*cobra.Command, []string) error {
		return appErr
	}}
	output := new(bytes.Buffer)
	command.SetOut(output)
	command.SetErr(output)
	registerFinderFlags(command, func() error { return nil })
	command.SetArgs([]string{"--finder-mode", "web", "--finder-config", path})
	if err := command.Execute(); !errors.Is(err, appErr) || finderWebReport == nil || !finderWebReport.Enabled {
		t.Fatal("web watcher changed app errors or did not record report", err, finderWebReport)
	}
}

func finderResource(t *testing.T, root, goos string) string {
	t.Helper()
	users := "Tencent/xwechat/radium/users"
	if goos == "darwin" {
		users = "Library/Containers/com.tencent.xinWeChat/Data/Documents/app_data/radium/users"
	}
	path := filepath.Join(root, users, "acct/xworker/liteapp/local/packages/pkg/engineConfig/15/dist/engineConfig.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"featureSwitch":{"handleFinder":true},"other":"unchanged"}`), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFinderStatusEntrypoint(t *testing.T) {
	// Exercise the real Cobra root in a fresh process, including Windows console handling.
	if os.Getenv("WX_TEST_FINDER_STATUS") == "1" {
		os.Args = []string{os.Args[0], "--config", "config.yaml", "--finder-mode", "status"}
		Execute()
		return
	}
	dir, home, appData := t.TempDir(), t.TempDir(), t.TempDir()
	root := appData
	if runtime.GOOS == "darwin" {
		root = home
	}
	path := finderResource(t, root, runtime.GOOS)
	before := contentsForFinderTest(t, path)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("finder_mode: web\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFinderStatusEntrypoint$")
	child.Dir = dir
	child.Env = append(os.Environ(), "WX_TEST_FINDER_STATUS=1", "APPDATA="+appData, "HOME="+home,
		"USERPROFILE="+home, "WX_CHANNEL_FINDER_MODE=", "WX_CHANNEL_FINDER_CONFIG=")
	out, err := child.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte(path)) || !bytes.Contains(out, []byte("handleFinder=true")) {
		t.Fatalf("status failed: %v, %s", err, out)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || contentsForFinderTest(t, path) != before {
		t.Fatalf("status wrote runtime data or modified configuration: %v, %v", files, err)
	}
}

func TestWindowsFinderWebStartup(t *testing.T) {
	for _, tc := range []struct {
		name              string
		unclosed, changed int
		wantValue         string
	}{
		{"running", 1, 0, `"handleFinder":true`},
		{"stopped", 0, 1, `"handleFinder":false`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command, output, started := finderCommandForOS(t, func() error {
				if tc.unclosed > 0 {
					return errors.New("微信正在运行")
				}
				return nil
			}, "windows")
			path := finderResource(t, os.Getenv("APPDATA"), "windows")
			command.SetArgs([]string{"--finder-mode", "web"})
			if err := command.Execute(); err != nil || *started != 1 || output.Len() != 0 {
				t.Fatalf("web startup: err=%v started=%d output=%s", err, *started, output)
			}
			report := finderWebReport
			if report == nil || report.DiscoverErr != nil || len(report.StatusResults) != 1 || report.StatusResults[0].Path != path {
				t.Fatalf("unexpected APPDATA discovery: %+v", report)
			}
			if report.UnclosedCount != tc.unclosed || report.ChangedCount != tc.changed ||
				!strings.Contains(contentsForFinderTest(t, path), tc.wantValue) {
				t.Fatalf("unexpected web mode result: %+v", report)
			}
		})
	}
}

func TestWindowsFinderWebPreservesStartupOnDiscoveryError(t *testing.T) {
	command, _, started := finderCommandForOS(t, func() error { t.Fatal("invalid target tried to write"); return nil }, "windows")
	command.SilenceErrors, command.SilenceUsage = false, false
	command.SetArgs([]string{"--finder-mode", "web", "--finder-config", t.TempDir()})
	if err := command.Execute(); err != nil || *started != 1 || command.SilenceErrors || command.SilenceUsage ||
		finderWebReport == nil || finderWebReport.DiscoverErr == nil {
		t.Fatalf("discovery should remain advisory on Windows: err=%v, report=%+v", err, finderWebReport)
	}
}
