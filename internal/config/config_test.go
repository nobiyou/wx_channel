package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wx_channel/internal/version"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func cleanupEnv() {
	for _, env := range os.Environ() {
		pair := strings.SplitN(env, "=", 2)
		if strings.HasPrefix(pair[0], "WX_CHANNEL_") {
			os.Unsetenv(pair[0])
		}
	}
}

func setupIsolatedTestEnv(t *testing.T) {
	t.Helper()
	viper.Reset()
	globalConfig = nil
	cleanupEnv()

	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Chdir(tmpDir)
}

func TestLoad_Defaults(t *testing.T) {
	setupIsolatedTestEnv(t)

	cfg := Load()

	assert.NotNil(t, cfg)
	assert.Equal(t, 2025, cfg.Port)
	assert.Equal(t, version.Current, cfg.Version)
	assert.Equal(t, int64(2<<20), cfg.ChunkSize)
	assert.Equal(t, "", cfg.DownloadFilenameTemplate)
	assert.Equal(t, 500*time.Millisecond, cfg.SaveDelay)
	assert.False(t, cfg.RadarEnabled)
	assert.True(t, cfg.AutoOpenChannels)
	assert.Equal(t, "web", cfg.FinderMode)
	assert.Equal(t, "", cfg.FinderConfig)
	assert.Equal(t, []string{
		"http://127.0.0.1:2025",
		"http://localhost:2025",
		"https://channels.weixin.qq.com",
		"https://mp.weixin.qq.com",
	}, cfg.AllowedOrigins)
	assert.Equal(t, DefaultCloudHubURL, cfg.CloudHubURL)
}

func TestLoad_GeneratedConfigFileIncludesRadarEnabled(t *testing.T) {
	setupIsolatedTestEnv(t)

	_ = Load()

	content, err := os.ReadFile("config.yaml")
	if err != nil {
		t.Fatalf("无法读取自动生成的配置文件: %v", err)
	}

	assert.Contains(t, string(content), "download_filename_template: \"\"")
	assert.Contains(t, string(content), "radar_enabled: false")
	assert.Contains(t, string(content), "auto_open_channels: true")
	assert.Contains(t, string(content), "finder_mode: web")
	assert.Contains(t, string(content), "finder_config: \"\"")
	assert.Contains(t, string(content), "cloud_hub_url: "+DefaultCloudHubURL)
	assert.NotContains(t, string(content), "bind_token:")
	assert.NotContains(t, string(content), "hub_sync:")
}

func TestLoad_EnvVars(t *testing.T) {
	setupIsolatedTestEnv(t)

	t.Setenv("WX_CHANNEL_PORT", "9999")
	t.Setenv("WX_CHANNEL_LOG_FILE", "test.log")

	cfg := Load()

	assert.Equal(t, 9999, cfg.Port)
	assert.Equal(t, "test.log", cfg.LogFile)
}

func TestLoad_ConfigFile(t *testing.T) {
	setupIsolatedTestEnv(t)

	// 创建临时配置文件
	tmpDir := t.TempDir()
	configFile := filepath.Join(tmpDir, "config.yaml")
	content := []byte(`
port: 8888
version: "6.0.0"
download_dir: "/tmp/downloads"
cloud_hub_url: "ws://hub.example.test/ws/client"
`)
	if err := os.WriteFile(configFile, content, 0644); err != nil {
		t.Fatalf("无法创建配置文件: %v", err)
	}

	// 显式设置配置文件路径 (模拟 --config flag)
	viper.SetConfigFile(configFile)

	cfg := Load()

	assert.Equal(t, 8888, cfg.Port)
	assert.Equal(t, "6.0.0", cfg.Version)
	assert.Equal(t, "/tmp/downloads", cfg.DownloadsDir)
	assert.Equal(t, "ws://hub.example.test/ws/client", cfg.CloudHubURL)
}

func TestLoad_ConfigFileCanDisableAutomaticChannelsOpen(t *testing.T) {
	setupIsolatedTestEnv(t)

	tmpDir := t.TempDir()
	configFile := filepath.Join(tmpDir, "config.yaml")
	content := []byte("auto_open_channels: false\n")
	if err := os.WriteFile(configFile, content, 0644); err != nil {
		t.Fatalf("无法创建自动打开配置文件: %v", err)
	}

	viper.SetConfigFile(configFile)
	cfg := Load()

	assert.False(t, cfg.AutoOpenChannels)
}

func TestSetPort(t *testing.T) {
	cfg := &Config{Port: 8080}
	cfg.SetPort(9090)
	assert.Equal(t, 9090, cfg.Port)
}
