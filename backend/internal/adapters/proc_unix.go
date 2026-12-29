// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package adapters

import (
	"os/exec"
	"syscall"
	"time"
)

type toolSubprocessGuard struct{}

func newToolSubprocessGuard(cmd *exec.Cmd) *toolSubprocessGuard {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 2 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return &toolSubprocessGuard{}
}

func (*toolSubprocessGuard) Attach(_ *exec.Cmd) {}

func (*toolSubprocessGuard) Close() {}
