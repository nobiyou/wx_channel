package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

// These options are consumed before the app starts. Reading them must not
// generate a device identity, create runtime files, or initialize a proxy.
type FinderStartupConfig struct {
	FinderMode   string `mapstructure:"finder_mode"`
	FinderConfig string `mapstructure:"finder_config"`
}

func setFinderDefaults(settings *viper.Viper) {
	settings.SetDefault("finder_mode", "web")
	settings.SetDefault("finder_config", "")
}

func ReadFinderStartup(configFile string) (FinderStartupConfig, error) {
	settings := viper.New()
	setFinderDefaults(settings)
	settings.SetEnvPrefix("WX_CHANNEL")
	settings.AutomaticEnv()
	if configFile != "" {
		settings.SetConfigFile(configFile)
	} else {
		settings.SetConfigName("config")
		settings.SetConfigType("yaml")
		settings.AddConfigPath(".")
		if exe, err := os.Executable(); err == nil {
			if exeDir := filepath.Dir(exe); exeDir != "" && exeDir != "." {
				settings.AddConfigPath(exeDir)
			}
		}
		settings.AddConfigPath("$HOME/.wx_channel")
	}
	if err := settings.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if configFile != "" || !errors.As(err, &notFound) {
			return FinderStartupConfig{}, fmt.Errorf("读取视频号启动配置: %w", err)
		}
	}
	mode, modeOK := settings.Get("finder_mode").(string)
	path, pathOK := settings.Get("finder_config").(string)
	if !modeOK || !pathOK {
		return FinderStartupConfig{}, errors.New("finder_mode 和 finder_config 必须是字符串；保持现状请填写空字符串或 finder_mode: off")
	}
	return FinderStartupConfig{FinderMode: mode, FinderConfig: path}, nil
}
