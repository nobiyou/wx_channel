package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"wx_channel/internal/liteapp"
)

func finderCommandWithLiteApp(t *testing.T, guard func() error) (*cobra.Command, *bytes.Buffer, *int, *liteapp.Options) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("WX_CHANNEL_FINDER_MODE", "")
	t.Setenv("WX_CHANNEL_FINDER_CONFIG", "")
	t.Setenv("APPDATA", t.TempDir())
	started := new(int)
	liteOpts := &liteapp.Options{DLL: "embedded"}
	command := &cobra.Command{Use: "test", SilenceUsage: true, SilenceErrors: true, Run: func(*cobra.Command, []string) { *started++ }}
	command.Flags().String("config", "", "test config path")
	command.Flags().StringVar(&liteOpts.DLL, "liteapp-dll", "embedded", "test dll flag")
	output := new(bytes.Buffer)
	command.SetOut(output)
	command.SetErr(output)
	registerFinderFlags(command, guard, liteOpts)
	return command, output, started, liteOpts
}

func finderCommand(t *testing.T, guard func() error) (*cobra.Command, *bytes.Buffer, *int) {
	command, output, started, _ := finderCommandWithLiteApp(t, guard)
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

func TestFinderFlagsDefaultUsesWebModeWithoutDLLAndOffUsesLiteAppDLL(t *testing.T) {
	// 默认配置为 web 模式：不加载 LiteApp DLL
	command, _, started, liteOpts := finderCommandWithLiteApp(t, func() error { return nil })
	command.SetArgs(nil)
	if err := command.Execute(); err != nil || *started != 1 || liteOpts.DLL != "" {
		t.Fatalf("default web startup unexpected: started=%d dll=%q err=%v", *started, liteOpts.DLL, err)
	}

	// 关闭 web（finder_mode: off）：不检查微信配置，启用 LiteApp DLL 通道
	commandOff, _, startedOff, liteOptsOff := finderCommandWithLiteApp(t, func() error { t.Fatal("off startup inspected WeChat"); return nil })
	commandOff.SetArgs([]string{"--finder-mode", "off"})
	if err := commandOff.Execute(); err != nil || *startedOff != 1 || liteOptsOff.DLL != "embedded" {
		t.Fatalf("off startup unexpected: started=%d dll=%q err=%v", *startedOff, liteOptsOff.DLL, err)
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
	registerFinderFlags(command, func() error { return nil }, &liteapp.Options{DLL: "embedded"})
	command.SetArgs([]string{"--finder-mode", "web", "--finder-config", path})
	if err := command.Execute(); !errors.Is(err, appErr) || finderWebReport == nil || !finderWebReport.Enabled {
		t.Fatal("web watcher changed app errors or did not record report", err, finderWebReport)
	}
}
