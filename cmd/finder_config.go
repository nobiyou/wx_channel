package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"wx_channel/internal/config"
	"wx_channel/internal/finderconfig"
	"wx_channel/internal/liteapp"
	"wx_channel/internal/utils"

	"github.com/spf13/cobra"
)

var finderWebReport *finderconfig.WebReport

func init() { registerFinderFlags(rootCmd, finderconfig.EnsureWeChatStopped, &liteAppOptions) }

// Kept separate from the normal app/config lifecycle: status and restore must
// not create downloader data, change proxies, or attach to WeChat processes.
func registerFinderFlags(command *cobra.Command, ensureStopped func() error, liteOpts *liteapp.Options) {
	var mode, path string
	command.Flags().StringVar(&mode, "finder-mode", "", "覆盖 YAML finder_mode：web=默认网页兼容(不加载LiteApp DLL)，off=关闭web并启用LiteApp DLL，status=只读检查后退出，restore=恢复原开关后退出")
	command.Flags().StringVar(&path, "finder-config", "", "覆盖 YAML finder_config：仅处理指定的 engineConfig.json；空值自动查找当前 Windows 用户所有账号和资源版本")
	run, runE := command.Run, command.RunE
	command.RunE = func(cmd *cobra.Command, args []string) error {
		configFile := ""
		if cmd.Flags().Lookup("config") != nil {
			configFile, _ = cmd.Flags().GetString("config")
		}
		settings, err := config.ReadFinderStartup(configFile)
		if err != nil {
			return err
		}
		activeMode, activePath := settings.FinderMode, settings.FinderConfig
		if cmd.Flags().Changed("finder-mode") {
			activeMode = mode
		}
		if cmd.Flags().Changed("finder-config") {
			activePath = path
		}
		if activeMode == "" && activePath != "" && cmd.Flags().Changed("finder-config") {
			return fmt.Errorf("--finder-config 需搭配 --finder-mode status、web 或 restore")
		}
		// 仅在关闭 web 模式（off 或 ""）时加载 LiteApp DLL 读取通道；web 模式下默认不加载 DLL。
		if liteOpts != nil && activeMode == string(finderconfig.Web) {
			if cmd.Flags().Lookup("liteapp-dll") == nil || !cmd.Flags().Changed("liteapp-dll") {
				liteOpts.DLL = ""
			}
		}
		finderWebReport = nil
		if activeMode != "" && activeMode != "off" {
			if activeMode != string(finderconfig.Web) && activeMode != string(finderconfig.Restore) && activeMode != string(finderconfig.Status) {
				return fmt.Errorf("finder_mode / --finder-mode 仅支持空值、off、status、web、restore")
			}
			paths, discoverErr := finderconfig.Discover(os.Getenv("APPDATA"), activePath)
			if activeMode != string(finderconfig.Web) {
				if discoverErr != nil {
					return discoverErr
				}
				results, applyErr := finderconfig.Apply(paths, finderconfig.Mode(activeMode), ensureStopped)
				for _, result := range results {
					fmt.Fprintf(cmd.OutOrStdout(), "[微信视频号配置] %s | handleFinder=%t → %t | 已修改=%t\n", result.Path, result.Before, result.After, result.Changed)
					if result.HasBackup {
						fmt.Fprintf(cmd.OutOrStdout(), "  原始备份: %s\n", result.Backup)
					} else if activeMode == string(finderconfig.Restore) {
						fmt.Fprintln(cmd.OutOrStdout(), "  无本工具备份，保留当前开关。")
					}
				}
				if applyErr != nil {
					if len(results) > 0 {
						fmt.Fprintln(cmd.OutOrStdout(), "部分文件已处理；以上记录可供核对，需要撤回时使用 --finder-mode restore。")
					}
					return applyErr
				}
				if activeMode == string(finderconfig.Restore) {
					fmt.Fprintln(cmd.OutOrStdout(), "已恢复有备份文件的原 handleFinder 开关，其他配置保留；请重新打开微信验证。")
				}
				return nil
			}

			report := &finderconfig.WebReport{Enabled: true, DiscoverErr: discoverErr}
			if discoverErr == nil {
				report.StatusResults, _ = finderconfig.Apply(paths, finderconfig.Status, nil)
				report.Results, report.ApplyErr = finderconfig.Apply(paths, finderconfig.Web, ensureStopped)
				for _, r := range report.Results {
					if r.Changed {
						report.ChangedCount++
					}
				}
				if report.ApplyErr != nil {
					for _, sr := range report.StatusResults {
						if sr.Before {
							report.UnclosedCount++
						}
					}
				}
			}
			finderWebReport = report

			initialDelay := 2 * time.Minute
			if report.UnclosedCount > 0 || report.ApplyErr != nil {
				initialDelay = 5 * time.Second
			}
			ctx, cancel := context.WithCancel(cmd.Context())
			done := make(chan struct{})
			go func() {
				defer close(done)
				finderconfig.WatchWithInterval(ctx, os.Getenv("APPDATA"), activePath, ensureStopped, initialDelay, func(results []finderconfig.Result, err error) {
					for _, result := range results {
						utils.LogFileInfo("[微信视频号配置] 巡检自动关闭 LiteApp: %s | handleFinder=%t -> %t | 原始备份: %s",
							result.Path, result.Before, result.After, result.Backup)
					}
					if len(results) > 0 {
						utils.Info("✓ [微信视频号配置] 检测到微信已退出并自动关闭 %d 份新版 LiteApp 配置，现在可以重新打开微信使用网页模式", len(results))
					}
					if err != nil {
						utils.LogFileInfo("[微信视频号配置] 自动巡检等待重试: %v", err)
					}
				})
			}()
			defer func() {
				cancel()
				<-done
			}()
		}
		if runE != nil {
			return runE(cmd, args)
		}
		if run != nil {
			run(cmd, args)
		}
		return nil
	}
}
