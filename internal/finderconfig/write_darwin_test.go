package finderconfig

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMacRechecksTargetBeforeBackupAndRestore(t *testing.T) {
	for _, mode := range []Mode{Web, Restore} {
		for _, change := range []string{"parent symlink", "file symlink", "directory", "same bytes new inode", "changed contents", "hard link", "backup symlink"} {
			t.Run(string(mode)+"/"+change, func(t *testing.T) {
				users := macUsers(t)
				path := macResource(t, users, "acct", "pkg", "18")
				paths, err := Discover("", "")
				if err != nil {
					t.Fatal(err)
				}
				if mode == Restore {
					if _, err := Apply(paths, Web, stopped); err != nil {
						t.Fatal(err)
					}
				}
				before := contents(t, path)
				other := fixture(t, t.TempDir(), before)
				backup := path + backupSuffix
				must := func(err error) {
					t.Helper()
					if err != nil {
						t.Fatal(err)
					}
				}
				_, err = Apply(paths, mode, func() error {
					switch change {
					case "parent symlink":
						dir := filepath.Dir(path)
						must(os.Rename(dir, dir+".saved"))
						must(os.Symlink(filepath.Dir(other), dir))
					case "file symlink":
						must(os.Remove(path))
						must(os.Symlink(other, path))
					case "directory":
						must(os.Remove(path))
						must(os.Mkdir(path, 0700))
					case "same bytes new inode":
						must(os.Rename(path, path+".saved"))
						must(os.WriteFile(path, []byte(before), 0600))
					case "changed contents":
						must(os.WriteFile(path, []byte(before+" "), 0600))
					case "hard link":
						must(os.Link(path, path+".link"))
					case "backup symlink":
						if mode == Restore {
							must(os.Remove(backup))
						}
						must(os.Symlink(other, backup))
					}
					return nil
				})
				if err == nil {
					t.Fatal("accepted a changed target")
				}
				if contents(t, other) != before {
					t.Fatal("modified external file")
				}
				if change != "directory" && change != "changed contents" && contents(t, path) != before {
					t.Fatal("modified replacement file")
				}
				if mode == Web && change != "backup symlink" {
					if _, err := os.Lstat(backup); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("unexpected backup: %v", err)
					}
				}
			})
		}
	}
}

func TestMacRejectsUnexpectedTarget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unrelated.json")
	if err := os.WriteFile(path, []byte(`{"featureSwitch":{"handleFinder":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply([]string{path}, Web, stopped); err == nil {
		t.Fatal("unexpected filename was modified")
	}
}
