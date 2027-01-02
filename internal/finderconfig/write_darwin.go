package finderconfig

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func configPathKey(path string) string { return path }

// macOS exposes the system temporary directories through these two aliases.
// Resolve only the OS prefix, never a link in the selected configuration tree.
func macPath(path string) string {
	if strings.HasPrefix(path, "/var/") || strings.HasPrefix(path, "/tmp/") {
		return "/private" + path
	}
	return path
}

func openConfig(path string, expected os.FileInfo) (*os.File, error) {
	file, err := os.OpenFile(macPath(path), os.O_RDONLY|unix.O_NOFOLLOW_ANY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(expected, info) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		file.Close()
		return nil, fmt.Errorf("文件类型或标识发生变化，或存在多个硬链接")
	}
	return file, nil
}

// Re-read the named file, then confirm the pinned directory still contains
// that same regular file. Neither a replacement with identical bytes nor a
// symlink to an unchanged file is a valid continuation of the preflight.
func checkTarget(dir int, path string, expected snapshot) error {
	current, err := readSnapshot(path)
	if err != nil {
		return err
	}
	var entry unix.Stat_t
	if err := unix.Fstatat(dir, filepath.Base(path), &entry, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	id := expected.info.Sys().(*syscall.Stat_t)
	if entry.Mode&unix.S_IFMT != unix.S_IFREG || entry.Nlink != 1 ||
		entry.Dev != id.Dev || entry.Ino != id.Ino ||
		!os.SameFile(current.info, expected.info) || !bytes.Equal(current.data, expected.data) {
		return fmt.Errorf("配置路径、文件类型或内容已变化，拒绝写入: %s", path)
	}
	return nil
}

func createExclusive(dir int, name string) (*os.File, error) {
	fd, err := unix.Openat(dir, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, fmt.Errorf("创建 %s 失败: %w", name, err)
	}
	return os.NewFile(uintptr(fd), name), nil
}

// Pin the parent after the process guard. All writes, cleanup and the atomic
// rename use this descriptor, even if WeChat replaces a resource directory.
func commitConfig(path string, before, backup snapshot, after []byte) error {
	name := filepath.Base(path)
	if name != "engineConfig.json" {
		return fmt.Errorf("仅允许修改 engineConfig.json: %s", path)
	}
	dir, err := unix.Open(macPath(filepath.Dir(path)), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW_ANY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("无法确认配置目录，拒绝写入: %w", err)
	}
	defer unix.Close(dir)
	if err := checkTarget(dir, path, before); err != nil {
		return err
	}
	if backup.info == nil {
		file, err := createExclusive(dir, name+backupSuffix)
		if err != nil {
			return err
		}
		backup.info, err = file.Stat()
		if err != nil {
			file.Close()
			return err
		}
		backup.data = before.data
		if err := writeBackup(file, backup.data, path+backupSuffix); err != nil {
			return err
		}
	}
	temp := ".wx-channel-finder-" + rand.Text()
	file, err := createExclusive(dir, temp)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(dir, temp, 0)
	tempInfo, err := file.Stat()
	if err != nil {
		file.Close()
		return err
	}
	if err := writeTemp(file, after, before.info.Mode().Perm()); err != nil {
		return err
	}
	output := snapshot{info: tempInfo, data: after}
	if err := checkTarget(dir, filepath.Join(filepath.Dir(path), temp), output); err != nil {
		return err
	}
	if err := checkTarget(dir, path+backupSuffix, backup); err != nil {
		return err
	}
	if err := checkTarget(dir, path, before); err != nil {
		return err
	}
	if err := unix.Renameat(dir, temp, dir, name); err != nil {
		return fmt.Errorf("替换配置 %s: %w", path, err)
	}
	if err := checkTarget(dir, path, output); err != nil {
		return fmt.Errorf("写入后校验失败，请检查原始备份: %w", err)
	}
	return nil
}
