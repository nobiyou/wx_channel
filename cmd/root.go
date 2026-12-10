package cmd

import (
	"os"
	"wx_channel/internal/app"
	"wx_channel/internal/config"
	"wx_channel/internal/liteapp"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile        string
	port           int
	dev            string
	token          string
	loopbackOnly   bool
	downloadDir    string
	liteAppOptions liteapp.Options
)

var rootCmd = &cobra.Command{
	Use:   "wx_channel",
	Short: "WeChat Channel Video Downloader",
	Long:  `A tool to download videos from WeChat Channels with auto-decryption and de-duplication.`,
	Run: func(cmd *cobra.Command, args []string) {
		cfg := config.Load()
		// 应用标志到配置
		if port != 0 {
			cfg.SetPort(port)
		}
		if token != "" {
			cfg.SecretToken = token
		}
		if loopbackOnly {
			cfg.LoopbackOnly = true
		}
		if downloadDir != "" {
			cfg.DownloadsDir = downloadDir
		}

		// 创建并运行应用
		application := app.NewApp(cfg)
		application.LiteAppOptions = liteAppOptions
		application.FinderWebReport = finderWebReport
		application.Run()
	},
}

func Execute() {
	// 允许在 Windows 上直接双击运行（禁用 Mousetrap 检测）
	cobra.MousetrapHelpText = ""

	if code := finishCommand(rootCmd.Execute(), os.Stdin, os.Stdout, standaloneConsole()); code != 0 {
		os.Exit(code)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	// 持久化标志
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.wx_channel/config.yaml)")
	rootCmd.PersistentFlags().IntVarP(&port, "port", "p", 0, "Proxy server network port")
	rootCmd.PersistentFlags().StringVarP(&dev, "dev", "d", "", "Proxy server network device")
	rootCmd.PersistentFlags().StringVar(&token, "token", "", "Secret token for API authentication")
	rootCmd.PersistentFlags().BoolVar(&loopbackOnly, "loopback-only", false, "Bind API and WebSocket server to 127.0.0.1 only")
	rootCmd.PersistentFlags().StringVar(&downloadDir, "download-dir", "", "Custom downloads directory")
	rootCmd.Flags().StringVar(&liteAppOptions.DLL, "liteapp-dll", liteapp.DefaultDLL(), "LiteApp 原生 DLL：内置版本默认使用 embedded，也可指定 DLL 绝对路径")

	// 绑定标志到 viper
	_ = viper.BindPFlag("port", rootCmd.PersistentFlags().Lookup("port"))
	_ = viper.BindPFlag("dev", rootCmd.PersistentFlags().Lookup("dev"))
	_ = viper.BindPFlag("secret_token", rootCmd.PersistentFlags().Lookup("token"))
	_ = viper.BindPFlag("loopback_only", rootCmd.PersistentFlags().Lookup("loopback-only"))
	_ = viper.BindPFlag("download_dir", rootCmd.PersistentFlags().Lookup("download-dir"))
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	}
	// 配置加载由 config.Load() 在 rootCmd.Run 中完成
}
