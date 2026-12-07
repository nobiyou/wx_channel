package cmd

import (
	"context"
	"fmt"
	"os"

	"wx_channel/internal/config"
	"wx_channel/internal/finderconfig"
	"wx_channel/internal/utils"

	"github.com/spf13/cobra"
)

func init() { registerFinderFlags(rootCmd, finderconfig.EnsureWeChatStopped) }

// Kept separate from the normal app/config lifecycle: status and restore must
// not create downloader data, change proxies, or attach to WeChat processes.
func registerFinderFlags(command *cobra.Command, ensureStopped func() error) {
	var mode, path string
	command.Flags().StringVar(&mode, "finder-mode", "", "覆盖 YAML finder_mode：web=备份后启用网页兼容，off=保持现状，status=只读检查后退出，restore=恢复原开关后退出；首次切换需先退出微信并以管理员运行")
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
		if activeMode != "" && activeMode != "off" {
			if activeMode != string(finderconfig.Web) && activeMode != string(finderconfig.Restore) && activeMode != string(finderconfig.Status) {
				return fmt.Errorf("finder_mode / --finder-mode 仅支持空值、off、status、web、restore")
			}
			paths, err := finderconfig.Discover(os.Getenv("APPDATA"), activePath)
			if err != nil {
				return err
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
			if activeMode != string(finderconfig.Web) {
				if activeMode == string(finderconfig.Restore) {
					fmt.Fprintln(cmd.OutOrStdout(), "已恢复有备份文件的原 handleFinder 开关，其他配置保留；请重新打开微信验证。")
				}
				return nil
			}
			fmt.Fprintln(cmd.OutOrStdout(), "网页回退配置已核对，正在启动助手；需要时请重启微信并重新打开视频号。旧网页代理需管理员权限；运行期间每2分钟复查资源配置，需要修改时请完全退出微信，后续检查会自动备份并处理。")
			ctx, cancel := context.WithCancel(cmd.Context())
			done := make(chan struct{})
			go func() {
				defer close(done)
				finderconfig.Watch(ctx, os.Getenv("APPDATA"), activePath, ensureStopped, func(results []finderconfig.Result, err error) {
					for _, result := range results {
						utils.Info("[微信视频号配置] 已自动更新网页兼容开关: %s | 原始备份: %s", result.Path, result.Backup)
					}
					if err != nil {
						utils.Warn("[微信视频号配置] 自动检查未完成，将在后续检查重试: %v", err)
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
