// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package adapters

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type toolSubprocessGuard struct {
	mu        sync.Mutex
	job       windows.Handle
	cancelled bool
	closed    bool
}

func newToolSubprocessGuard(cmd *exec.Cmd) *toolSubprocessGuard {
	g := &toolSubprocessGuard{}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	cmd.WaitDelay = 2 * time.Second
	origCancel := cmd.Cancel
	cmd.Cancel = func() error {
		g.mu.Lock()
		g.cancelled = true
		if g.job != 0 && !g.closed {
			_ = windows.TerminateJobObject(g.job, 1)
		}
		g.mu.Unlock()
		if origCancel != nil {
			return origCancel()
		}
		if cmd.Process != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	return g
}

func (g *toolSubprocessGuard) Attach(cmd *exec.Cmd) {
	if g == nil || cmd == nil || cmd.Process == nil {
		return
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	_, _ = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	procHandle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		_ = windows.AssignProcessToJobObject(job, procHandle)
		_ = windows.CloseHandle(procHandle)
	}
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		_ = windows.CloseHandle(job)
		return
	}
	g.job = job
	if g.cancelled {
		_ = windows.TerminateJobObject(job, 1)
	}
	g.mu.Unlock()
}

func (g *toolSubprocessGuard) Close() {
	if g == nil {
		return
	}
	g.mu.Lock()
	if !g.closed {
		g.closed = true
		if g.job != 0 {
			_ = windows.CloseHandle(g.job)
			g.job = 0
		}
	}
	g.mu.Unlock()
}
