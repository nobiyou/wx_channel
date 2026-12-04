package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestReadFinderStartupIsReadOnlyAndEnvironmentOverridesYAML(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("WX_CHANNEL_FINDER_MODE", "")
	t.Setenv("WX_CHANNEL_FINDER_CONFIG", "")
	path := filepath.Join(t.TempDir(), "settings.yaml")
	body := []byte("finder_mode: web\nfinder_config: 'C:/example/engineConfig.json'\n")
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	settings, err := ReadFinderStartup(path)
	if err != nil || settings.FinderMode != "web" || settings.FinderConfig != "C:/example/engineConfig.json" {
		t.Fatal(settings, err)
	}
	t.Setenv("WX_CHANNEL_FINDER_MODE", "status")
	settings, err = ReadFinderStartup(path)
	if err != nil || settings.FinderMode != "status" {
		t.Fatal(settings, err)
	}
	files, _ := os.ReadDir(".")
	if len(files) != 0 {
		t.Fatal("startup option reading created runtime files", files)
	}
}

func TestLoadFinderStartupFromConfig(t *testing.T) {
	setupIsolatedTestEnv(t)
	path := filepath.Join(t.TempDir(), "settings.yaml")
	if err := os.WriteFile(path, []byte("finder_mode: web\nfinder_config: 'C:/example/engineConfig.json'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	viper.SetConfigFile(path)
	settings := Load()
	if settings.FinderMode != "web" || settings.FinderConfig != "C:/example/engineConfig.json" {
		t.Fatal("main config disagrees with startup options", settings.FinderMode, settings.FinderConfig)
	}
}

func TestReadFinderStartupRejectsBadTypesAndExplicitMissingFile(t *testing.T) {
	t.Setenv("WX_CHANNEL_FINDER_MODE", "")
	t.Setenv("WX_CHANNEL_FINDER_CONFIG", "")
	for _, body := range []string{"finder_mode: false\n", "finder_config: [a,b]\n", "finder_mode: [\n"} {
		path := filepath.Join(t.TempDir(), "settings.yaml")
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadFinderStartup(path); err == nil {
			t.Fatal("accepted invalid startup settings", body)
		}
	}
	if _, err := ReadFinderStartup(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("missing explicit config ignored")
	}
}
