//go:build !windows

package liteapp

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}
