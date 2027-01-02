package finderconfig

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, dir, text string) string {
	t.Helper()
	path := filepath.Join(dir, "engineConfig.json")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func contents(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func stopped() error { return nil }

func TestWebFallbackBackupRepeatAndRestorePreservesOtherChanges(t *testing.T) {
	original := "\xef\xbb\xbf{\r\n  \"featureSwitch\": {\"handleFinder\" : true, \"handleFinderLive\": false},\r\n  \"other\": {\"text\": \"handleFinder:true\", \"number\": 12345678901234567890}\r\n}\r\n"
	path := fixture(t, t.TempDir(), original)
	result, err := Apply([]string{path}, Web, stopped)
	if err != nil || len(result) != 1 || !result[0].Changed || result[0].After {
		t.Fatalf("enable fallback: %+v %v", result, err)
	}
	expected := strings.Replace(original, "\"handleFinder\" : true", "\"handleFinder\" : false", 1)
	if actual := contents(t, path); actual != expected {
		t.Fatalf("unrelated config bytes changed: %q", actual)
	}
	backup := result[0].Backup
	if backup == "" || contents(t, backup) != original {
		t.Fatal("missing exact original backup")
	}
	result, err = Apply([]string{path}, Web, stopped)
	if err != nil || result[0].Changed || contents(t, backup) != original {
		t.Fatalf("repeat overwrote backup: %+v %v", result, err)
	}
	updated := strings.Replace(expected, "\"handleFinderLive\": false", "\"handleFinderLive\": true", 1)
	if err := os.WriteFile(path, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}
	result, err = Apply([]string{path}, Restore, stopped)
	if err != nil || !result[0].After || !result[0].Changed {
		t.Fatalf("restore: %+v %v", result, err)
	}
	if actual := contents(t, path); actual != strings.Replace(updated, "\"handleFinder\" : false", "\"handleFinder\" : true", 1) {
		t.Fatal("restore clobbered a later WeChat config change", actual)
	}
	result, err = Apply([]string{path}, Restore, stopped)
	if err != nil || result[0].Changed {
		t.Fatalf("restore is not idempotent: %+v %v", result, err)
	}
}

func TestStatusAndRunningWeChatNeverWrite(t *testing.T) {
	original := `{"featureSwitch":{"handleFinder":true,"handleFinderLive":false}}`
	path := fixture(t, t.TempDir(), original)
	result, err := Apply([]string{path}, Status, func() error { t.Fatal("status inspected running processes"); return nil })
	if err != nil || !result[0].Before || result[0].Changed || result[0].HasBackup {
		t.Fatalf("status: %+v %v", result, err)
	}
	blocked := errors.New("微信正在运行")
	if _, err = Apply([]string{path}, Web, func() error { return blocked }); !errors.Is(err, blocked) {
		t.Fatalf("running WeChat was not refused: %v", err)
	}
	if contents(t, path) != original {
		t.Fatal("running WeChat config changed")
	}
	files, _ := os.ReadDir(filepath.Dir(path))
	if len(files) != 1 {
		t.Fatal("read-only or refused operation created files", files)
	}
	if _, err = Apply([]string{path}, Web, nil); err == nil {
		t.Fatal("missing process guard allowed writes")
	}
}

func TestPreflightRejectsBadConfigOrBackupBeforeAnyWrite(t *testing.T) {
	for _, bad := range []string{
		`{"featureSwitch":{"handleFinder":"false"}}`,
		`{"featureSwitch":{"handleFinder":null}}`,
		`{"featureSwitch":{}}`,
		`{"featureSwitch":{"handleFinder":true,"handleFinder":false}}`,
		`{"featureSwitch":{"handleFinder":true},"featureSwitch":{"handleFinder":false}}`,
		`{"featureSwitch":{"handleFinder":true}`, "[]", strings.Repeat(" ", maxConfigBytes+1),
	} {
		dir := t.TempDir()
		good := fixture(t, filepath.Join(dir, "a"), `{"featureSwitch":{"handleFinder":true}}`)
		invalid := fixture(t, filepath.Join(dir, "b"), bad)
		if _, err := Apply([]string{good, invalid}, Web, stopped); err == nil {
			t.Fatalf("accepted invalid config: %.150s", bad)
		}
		if contents(t, good) != `{"featureSwitch":{"handleFinder":true}}` {
			t.Fatal("preflight partially modified configs")
		}
		if _, err := os.Stat(good + backupSuffix); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("preflight created a backup", err)
		}
	}
	path := fixture(t, t.TempDir(), `{"featureSwitch":{"handleFinder":true}}`)
	if err := os.WriteFile(path+backupSuffix, []byte("invalid backup"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply([]string{path}, Web, stopped); err == nil {
		t.Fatal("overwrote an invalid existing backup")
	}
	if contents(t, path+backupSuffix) != "invalid backup" || contents(t, path) != `{"featureSwitch":{"handleFinder":true}}` {
		t.Fatal("invalid backup or config was overwritten")
	}
}

func TestAlreadyFalseAndRestoreWithoutBackup(t *testing.T) {
	path := fixture(t, t.TempDir(), `{"featureSwitch":{"handleFinder":false}}`)
	result, err := Apply([]string{path}, Web, stopped)
	if err != nil || result[0].Changed || result[0].HasBackup {
		t.Fatalf("already false: %+v %v", result, err)
	}
	if _, err = Apply([]string{path}, Restore, stopped); err == nil {
		t.Fatal("restore invented an original value without backup")
	}
}

func TestAlreadyAppliedModeDoesNotRequireClosingRunningWeChat(t *testing.T) {
	path := fixture(t, t.TempDir(), `{"featureSwitch":{"handleFinder":false}}`)
	results, err := Apply([]string{path}, Web, func() error {
		t.Fatal("read-only verification should not require closing WeChat")
		return errors.New("running")
	})
	if err != nil || len(results) != 1 || results[0].Changed {
		t.Fatalf("repeat startup: %+v %v", results, err)
	}
	files, _ := os.ReadDir(filepath.Dir(path))
	if len(files) != 1 {
		t.Fatal("repeat startup created files", files)
	}
}

func TestRestoreSkipsUntouchedConfigsAndKeepsTheirCurrentValue(t *testing.T) {
	dir := t.TempDir()
	changed := fixture(t, filepath.Join(dir, "a"), `{"featureSwitch":{"handleFinder":true}}`)
	untouched := fixture(t, filepath.Join(dir, "b"), `{"featureSwitch":{"handleFinder":false}}`)
	if _, err := Apply([]string{changed, untouched}, Web, stopped); err != nil {
		t.Fatal(err)
	}
	results, err := Apply([]string{changed, untouched}, Restore, stopped)
	if err != nil || len(results) != 2 || !results[0].After || results[1].After || results[1].HasBackup {
		t.Fatalf("restore touched an unrelated config: %+v %v", results, err)
	}
}

func TestConfigSymlinkIsRefused(t *testing.T) {
	path := fixture(t, t.TempDir(), `{"featureSwitch":{"handleFinder":true}}`)
	link := filepath.Join(t.TempDir(), "engineConfig.json")
	if err := os.Symlink(path, link); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if _, err := Apply([]string{link}, Web, stopped); err == nil {
		t.Fatal("symlink target was modified")
	}
	if contents(t, path) != `{"featureSwitch":{"handleFinder":true}}` {
		t.Fatal("symlink target was overwritten")
	}
}

func TestDiscoveryFindsAccountsPackagesAndVersionsWithoutHardcoding(t *testing.T) {
	root := t.TempDir()
	users := filepath.Join(root, "Tencent", "xwechat", "radium", "users")
	var want []string
	for _, parts := range [][3]string{{"account-a", "resource-new", "15"}, {"account-b", "resource-old", "99"}} {
		want = append(want, fixture(t, filepath.Join(users, parts[0], "xworker", "liteapp", "local", "packages", parts[1], "engineConfig", parts[2], "dist"), `{"featureSwitch":{"handleFinder":true}}`))
	}
	fixture(t, filepath.Join(root, "unrelated"), `{"featureSwitch":{"handleFinder":true}}`)
	paths, err := Discover(root, "")
	if err != nil || len(paths) != len(want) {
		t.Fatalf("discover: %v %v", paths, err)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("wrong account or version: %v", paths)
		}
	}
	explicit, err := Discover("", want[0])
	if err != nil || len(explicit) != 1 || explicit[0] != want[0] {
		t.Fatalf("explicit target: %v %v", explicit, err)
	}
	if _, err = Discover(t.TempDir(), ""); err == nil {
		t.Fatal("empty discovery reported success")
	}
}

func TestAtomicWriteDetectsChangedSourceAndPreservesIt(t *testing.T) {
	path := fixture(t, t.TempDir(), `{"featureSwitch":{"handleFinder":true}}`)
	before, err := readSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	newer := []byte(`{"featureSwitch":{"handleFinder":true},"new":1}`)
	if err := os.WriteFile(path, newer, 0600); err != nil {
		t.Fatal(err)
	}
	if err := commitConfig(path, before, snapshot{}, bytes.Replace(before.data, []byte("true"), []byte("false"), 1)); err == nil {
		t.Fatal("concurrent WeChat update was overwritten")
	}
	if contents(t, path) != string(newer) {
		t.Fatal("changed source was clobbered")
	}
}
