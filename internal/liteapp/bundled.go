package liteapp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DefaultDLL enables the bundled runtime only in the explicit embedded build.
// Other builds keep capture disabled until an external DLL is supplied.
func DefaultDLL() string {
	if len(bundledDLL) != 0 {
		return "embedded"
	}
	return ""
}

func extractBundledDLL() (string, func() error, error) {
	if len(bundledDLL) == 0 {
		return "", nil, errors.New("embedded LiteApp DLL is unavailable in this build")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", nil, fmt.Errorf("locate embedded LiteApp runtime cache: %w", err)
	}
	return writeBundledDLL(filepath.Join(cache, "wx_channel", "liteapp"), bundledDLL)
}

// Each session owns a fresh private directory. It never loads an older cached
// DLL or overwrites a module that another assistant has already mapped.
func writeBundledDLL(root string, payload []byte) (string, func() error, error) {
	if len(payload) == 0 || !filepath.IsAbs(root) {
		return "", nil, errors.New("invalid embedded LiteApp runtime")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", nil, fmt.Errorf("create embedded LiteApp runtime cache: %w", err)
	}
	dir, err := os.MkdirTemp(root, "runtime-")
	if err != nil {
		return "", nil, fmt.Errorf("create private embedded LiteApp runtime directory: %w", err)
	}
	cleanup := func() error {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("clean up embedded LiteApp runtime: %w", err)
		}
		return nil
	}
	path := filepath.Join(dir, "wx_channel_liteapp.dll")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		return "", nil, errors.Join(fmt.Errorf("extract embedded LiteApp DLL: %w", err), cleanup())
	}
	return path, cleanup, nil
}
