package finderconfig

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func macUsers(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "用户 [a]")
	t.Setenv("HOME", home)
	return filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents", "app_data", "radium", "users")
}

func macResource(t *testing.T, users, account, resource, version string) string {
	t.Helper()
	return fixture(t, filepath.Join(users, account, "xworker", "liteapp", "local", "packages", resource, "engineConfig", version, "dist"), `{"featureSwitch":{"handleFinder":true,"handleFinderLive":true}}`)
}

func TestMacFinderDiscoveryAndWatch(t *testing.T) {
	users := macUsers(t)
	first := macResource(t, users, ".one", "pkg1", "15")
	second := macResource(t, users, "two", "pkg2", "7")
	fixture(t, filepath.Join(users, "two", "logs"), `{}`)
	paths, err := Discover("", "")
	if err != nil || !slices.Equal(paths, []string{first, second}) {
		t.Fatalf("discover = %v err %v", paths, err)
	}
	w := watcher{ensureStopped: stopped}
	if w.check(context.Background()) {
		t.Fatal("unexpected failure on initial scan")
	}
	third := macResource(t, users, "two", "pkg2", "10")
	if w.check(context.Background()) {
		t.Fatal("unexpected failure while detecting new version")
	}
	if contents(t, third) != `{"featureSwitch":{"handleFinder":false,"handleFinderLive":true}}` {
		t.Fatal("new resource not handled")
	}
	if _, err := Apply([]string{third}, Restore, stopped); err != nil || contents(t, third) != contents(t, third+backupSuffix) {
		t.Fatalf("restore failed: %v", err)
	}
}

func TestMacFinderDiscoveryDistinguishesDeniedFromMissing(t *testing.T) {
	users := macUsers(t)
	if _, err := Discover("", ""); err == nil || !strings.Contains(err.Error(), "未找到") {
		t.Fatalf("missing: %v", err)
	}
	path := macResource(t, users, "user", "package", "10")
	for _, dir := range []string{users, filepath.Dir(filepath.Dir(filepath.Dir(path)))} {
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		_, blocked := os.ReadDir(dir)
		_, err := Discover("", "")
		if e := os.Chmod(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if errors.Is(blocked, os.ErrPermission) {
			if !errors.Is(err, os.ErrPermission) {
				t.Fatalf("permission error hidden: %v", err)
			}
			for _, hint := range []string{"文件与文件夹", "启动助手的应用", "「微信」开关", "无需手选", "--finder-mode status"} {
				if !strings.Contains(err.Error(), hint) {
					t.Fatalf("missing permission hint %q: %v", hint, err)
				}
			}
		}
	}
}

func TestMacFinderDiscoveryRejectsEscape(t *testing.T) {
	users := macUsers(t)
	other := t.TempDir()
	target := macResource(t, other, "account", "pkg", "7")
	if err := os.MkdirAll(users, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "account"), filepath.Join(users, "account")); err != nil {
		t.Fatal(err)
	}
	if paths, err := Discover("", ""); err == nil || len(paths) != 0 {
		t.Fatalf("escaped users dir: %v %v", paths, err)
	}
	if paths, err := Discover("", target); err != nil || !slices.Equal(paths, []string{target}) {
		t.Fatalf("explicit path failed %v %v", paths, err)
	}
}

func TestMacDiscoveryRefusesSymlinksInFixedPath(t *testing.T) {
	for _, subdir := range []string{"", "user/xworker", "user/xworker/liteapp/local/packages/pkg/engineConfig/7/dist"} {
		t.Run("users/"+subdir, func(t *testing.T) {
			users := macUsers(t)
			external := t.TempDir()
			original := macResource(t, external, "user", "pkg", "7")
			link := filepath.Join(users, subdir)
			if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(external, subdir), link); err != nil {
				t.Fatal(err)
			}
			if paths, err := Discover("", ""); err == nil || len(paths) != 0 {
				t.Fatalf("discovered external resource: %v, %v", paths, err)
			}
			if _, err := os.Stat(original + backupSuffix); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unexpected backup", err)
			}
		})
	}
}
