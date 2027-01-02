// Package finderconfig manages the explicit, reversible WeChat Finder web
// fallback. It is independent of the downloader and never starts or stops WeChat.
package finderconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type Mode string

const (
	Web            Mode = "web"
	Restore        Mode = "restore"
	Status         Mode = "status"
	backupSuffix        = ".wx-channel.bak"
	maxConfigBytes      = 1 << 20
)

type Result struct {
	Path, Backup                      string
	Before, After, Changed, HasBackup bool
}

// PathKey matches the platform-specific deduplication used by Apply.
func (r Result) PathKey() string { return configPathKey(r.Path) }

// Discover checks the Windows AppData tree or the current macOS user's WeChat
// container. An explicit target selects just one file in either layout.
func Discover(appData, explicit string) ([]string, error) {
	if explicit != "" {
		if !strings.EqualFold(filepath.Base(explicit), "engineConfig.json") {
			return nil, errors.New("--finder-config 必须指向 engineConfig.json 文件")
		}
		path, err := filepath.Abs(explicit)
		if err != nil {
			return nil, err
		}
		return []string{path}, nil
	}
	if appData == "" {
		return discoverWithoutAppData()
	}
	root := filepath.Join(appData, "Tencent", "xwechat", "radium", "users")
	paths, err := filepath.Glob(filepath.Join(root, "*", "xworker", "liteapp", "local", "packages", "*", "engineConfig", "*", "dist", "engineConfig.json"))
	if err != nil {
		return nil, fmt.Errorf("查找微信配置: %w", err)
	}
	if len(paths) == 0 {
		return nil, errors.New("未找到 engineConfig.json，请先打开过一次微信视频号，或用 --finder-config 指定文件")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, err
		}
		relative, err := filepath.Rel(realRoot, real)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("配置路径超出当前用户的微信数据目录: %s", path)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// Apply validates every target before writing any of them. Restore changes
// only handleFinder: a later resource update's other settings must survive.
// Results returned with an error describe operations already completed.
func Apply(paths []string, mode Mode, ensureStopped func() error) ([]Result, error) {
	if mode != Web && mode != Restore && mode != Status {
		return nil, errors.New("--finder-mode 仅支持 status、web、restore")
	}
	if len(paths) == 0 {
		return nil, errors.New("没有可处理的微信配置")
	}
	if mode != Status {
		if ensureStopped == nil {
			return nil, errors.New("缺少微信进程检查，拒绝修改配置")
		}
	}
	type plan struct {
		result         Result
		before, backup snapshot
		after          []byte
	}
	plans := make([]plan, 0, len(paths))
	seen := make(map[string]bool)
	restoredTargets := 0
	for _, path := range paths {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		key := configPathKey(absolute)
		if seen[key] {
			continue
		}
		seen[key] = true
		original, err := readSnapshot(absolute)
		if err != nil {
			return nil, err
		}
		value, start, end, err := finderValue(original.data)
		if err != nil {
			return nil, fmt.Errorf("读取 %s: %w", absolute, err)
		}
		p := plan{result: Result{Path: absolute, Before: value, After: value}, before: original}
		backup := absolute + backupSuffix
		p.backup, err = readSnapshot(backup)
		if err == nil {
			p.result.Backup, p.result.HasBackup = backup, true
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if mode == Status {
			plans = append(plans, p)
			continue
		}
		var backupValue bool
		if p.result.HasBackup {
			backupValue, _, _, err = finderValue(p.backup.data)
			if err != nil {
				return nil, fmt.Errorf("备份无效，拒绝覆盖或恢复 %s: %w", backup, err)
			}
		}
		switch mode {
		case Web:
			p.result.After = false
			if value && !p.result.HasBackup {
				p.result.Backup = backup
			}
		case Restore:
			if !p.result.HasBackup {
				plans = append(plans, p)
				continue
			}
			restoredTargets++
			p.result.After = backupValue
		}
		p.result.Changed = value != p.result.After
		if p.result.Changed {
			literal := []byte("false")
			if p.result.After {
				literal = []byte("true")
			}
			p.after = append(append(append([]byte(nil), original.data[:start]...), literal...), original.data[end:]...)
		}
		plans = append(plans, p)
	}
	if mode == Restore && restoredTargets == 0 {
		return nil, errors.New("没有本工具保存的原始备份，拒绝猜测恢复值")
	}
	var results []Result
	for _, p := range plans {
		if p.result.Changed {
			if err := ensureStopped(); err != nil {
				return results, err
			}
			if err := commitConfig(p.result.Path, p.before, p.backup, p.after); err != nil {
				return results, err
			}
			p.result.HasBackup = true
		}
		results = append(results, p.result)
	}
	return results, nil
}

type snapshot struct {
	info os.FileInfo
	data []byte
}

func readSnapshot(path string) (snapshot, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return snapshot{}, fmt.Errorf("读取配置 %s: %w", path, err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxConfigBytes {
		return snapshot{}, fmt.Errorf("配置必须是普通文件且不超过 1 MiB: %s", path)
	}
	file, err := openConfig(path, info)
	if err != nil {
		return snapshot{}, fmt.Errorf("打开配置 %s: %w", path, err)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil || len(raw) > maxConfigBytes {
		return snapshot{}, fmt.Errorf("无法完整读取配置或文件过大: %s", path)
	}
	return snapshot{info: info, data: raw}, nil
}

func finderValue(raw []byte) (bool, int, int, error) {
	data := bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	bom := len(raw) - len(data)
	if !utf8.Valid(data) || !json.Valid(data) {
		return false, 0, 0, errors.New("配置不是有效的 UTF-8 JSON")
	}
	start, end, err := objectField(data, "featureSwitch")
	if err != nil {
		return false, 0, 0, err
	}
	from, to, err := objectField(data[start:end], "handleFinder")
	if err != nil {
		return false, 0, 0, err
	}
	start, end = start+from, start+to
	value := data[start:end]
	if !bytes.Equal(value, []byte("true")) && !bytes.Equal(value, []byte("false")) {
		return false, 0, 0, errors.New("featureSwitch.handleFinder 必须是布尔值")
	}
	return bytes.Equal(value, []byte("true")), start + bom, end + bom, nil
}

// Decoder offsets let us replace one literal while preserving formatting,
// large JSON numbers, and every unrelated field byte for byte.
func objectField(raw []byte, name string) (int, int, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return 0, 0, fmt.Errorf("%s 的父级必须是 JSON 对象", name)
	}
	seen := make(map[string]bool)
	start, end := -1, -1
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return 0, 0, err
		}
		key := token.(string)
		if seen[key] {
			return 0, 0, fmt.Errorf("配置包含重复字段 %s", key)
		}
		seen[key] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return 0, 0, err
		}
		if key == name {
			end = int(decoder.InputOffset())
			start = end - len(value)
		}
	}
	if start < 0 {
		return 0, 0, fmt.Errorf("配置缺少字段 %s", name)
	}
	return start, end, nil
}

func writeBackup(file *os.File, original []byte, path string) error {
	_, writeErr := file.Write(original)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("写入原始备份 %s: %w", path, err)
	}
	return nil
}

func writeTemp(file *os.File, after []byte, perm os.FileMode) error {
	_, writeErr := file.Write(after)
	if writeErr == nil {
		writeErr = file.Chmod(perm)
	}
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("准备配置更新 %s: %w", file.Name(), err)
	}
	return nil
}
