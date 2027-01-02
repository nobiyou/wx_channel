//go:build !darwin

package finderconfig

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func discoverWithoutAppData() ([]string, error) {
	return nil, errors.New("无法确定微信应用数据目录，请用 --finder-config 指定文件")
}

func configPathKey(path string) string { return strings.ToLower(path) }

func openConfig(path string, _ os.FileInfo) (*os.File, error) { return os.Open(path) }

func commitConfig(path string, before, backup snapshot, after []byte) error {
	if backup.info == nil {
		if err := saveBackup(path+backupSuffix, before.data); err != nil {
			return err
		}
	}
	return replaceConfig(path, before.data, after)
}

func saveBackup(path string, original []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("创建原始备份（不会覆盖已有文件）%s: %w", path, err)
	}
	return writeBackup(file, original, path)
}

func replaceConfig(path string, before, after []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".wx-channel-finder-*")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer os.Remove(temp)
	if err := writeTemp(file, after, info.Mode().Perm()); err != nil {
		return err
	}
	current, err := readSnapshot(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current.data, before) {
		return fmt.Errorf("配置在检查后已发生变化，拒绝覆盖，请重试: %s", path)
	}
	if err := replaceFile(temp, path); err != nil {
		return fmt.Errorf("替换配置 %s: %w", path, err)
	}
	actual, err := readSnapshot(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual.data, after) {
		return fmt.Errorf("配置写入后校验不一致，请检查原始备份: %s", path)
	}
	return nil
}
