package finderconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Unlike filepath.Glob, directory reads surface the macOS privacy error.
// Only visit account, package and version directories in the LiteApp tree.
func discoverWithoutAppData() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, errors.New("无法确定当前用户的主目录，请用 --finder-config 指定 engineConfig.json")
	}
	paths, err := macConfigPaths(home)
	switch {
	case errors.Is(err, os.ErrPermission):
		return nil, fmt.Errorf("macOS 拒绝读取微信配置。请在「系统设置 → 隐私与安全 → 文件与文件夹」点启动助手的应用（如 iTerm）右侧的 ⓘ，检查单独的「微信」开关，无需手选 users 目录。此权限涵盖微信数据容器。授权后可运行 --finder-mode status 复查。%w", err)
	case errors.Is(err, os.ErrNotExist), err == nil && len(paths) == 0:
		return nil, errors.New("未找到微信 LiteApp 的 engineConfig.json，请先打开一次视频号，或用 --finder-config 指定文件")
	case err != nil:
		return nil, fmt.Errorf("查找微信配置失败: %w", err)
	}
	return paths, nil
}

func macConfigPaths(home string) ([]string, error) {
	// Start above the container so a symlink at users itself cannot redirect discovery.
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	const pattern = "Library/Containers/com.tencent.xinWeChat/Data/Documents/app_data/radium/users/" +
		"*/xworker/liteapp/local/packages/*/engineConfig/*/dist/engineConfig.json"
	paths := []string{"."}
	for part := range strings.SplitSeq(pattern, "/") {
		var next []string
		for _, dir := range paths {
			if part == "*" {
				entries, err := fs.ReadDir(root.FS(), dir)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return nil, err
				}
				for _, entry := range entries {
					if entry.IsDir() {
						next = append(next, filepath.Join(dir, entry.Name()))
					}
				}
				continue
			}

			target := filepath.Join(dir, part)
			info, err := root.Lstat(target)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if part == "engineConfig.json" {
				if !info.Mode().IsRegular() {
					return nil, fmt.Errorf("微信配置必须是普通文件: %s", target)
				}
			} else if !info.IsDir() {
				return nil, fmt.Errorf("微信配置路径必须是目录且不能是符号链接: %s", target)
			}
			next = append(next, target)
		}
		paths = next
	}
	for i, rel := range paths {
		paths[i] = filepath.Join(home, rel)
	}
	return paths, nil
}
