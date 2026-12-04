package cmd

import (
	"fmt"
	"os"

	"wx_channel/internal/finderconfig"

	"github.com/spf13/cobra"
)

func init() { registerFinderFlags(rootCmd, finderconfig.EnsureWeChatStopped) }

// Kept separate from the normal app/config lifecycle: status and restore must
// not create downloader data, change proxies, or attach to WeChat processes.
func registerFinderFlags(command *cobra.Command, ensureStopped func() error) {
	var mode, path string
	command.Flags().StringVar(&mode, "finder-mode", "", "视频号兼容模式：web=备份后关闭 LiteApp 接管并启动助手，status=只读检查后退出，restore=恢复原开关后退出；默认不修改微信")
	command.Flags().StringVar(&path, "finder-config", "", "仅处理指定的 engineConfig.json；未指定时查找当前 Windows 用户所有账号和资源版本，需搭配 --finder-mode")
	run, runE := command.Run, command.RunE
	command.RunE = func(cmd *cobra.Command, args []string) error {
		if mode == "" && path != "" {
			return fmt.Errorf("--finder-config 需搭配 --finder-mode status、web 或 restore")
		}
		if mode != "" {
			if mode != string(finderconfig.Web) && mode != string(finderconfig.Restore) && mode != string(finderconfig.Status) {
				return fmt.Errorf("--finder-mode 仅支持 status、web、restore")
			}
			paths, err := finderconfig.Discover(os.Getenv("APPDATA"), path)
			if err != nil {
				return err
			}
			results, applyErr := finderconfig.Apply(paths, finderconfig.Mode(mode), ensureStopped)
			for _, result := range results {
				fmt.Fprintf(cmd.OutOrStdout(), "[微信视频号配置] %s | handleFinder=%t → %t | 已修改=%t\n", result.Path, result.Before, result.After, result.Changed)
				if result.HasBackup {
					fmt.Fprintf(cmd.OutOrStdout(), "  原始备份: %s\n", result.Backup)
				} else if mode == string(finderconfig.Restore) {
					fmt.Fprintln(cmd.OutOrStdout(), "  无本工具备份，保留当前开关。")
				}
			}
			if applyErr != nil {
				if len(results) > 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "部分文件已处理；以上记录可供核对，需要撤回时使用 --finder-mode restore。")
				}
				return applyErr
			}
			if mode != string(finderconfig.Web) {
				if mode == string(finderconfig.Restore) {
					fmt.Fprintln(cmd.OutOrStdout(), "已恢复有备份文件的原 handleFinder 开关，其他配置保留；请重新打开微信验证。")
				}
				return nil
			}
			fmt.Fprintln(cmd.OutOrStdout(), "网页回退配置已核对，正在启动助手；请重新打开微信和视频号验证下载按钮。微信资源更新后可能需要重新设置。")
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
