// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package adapters

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestToolExecGrandchildCleanupOnCancel(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	t.Setenv("GFORGE_GRANDCHILD_PID_FILE", pidFile)
	restoreGC := SetToolExecHookForTest(fakeCommandHook("spawn-grandchild"))
	defer restoreGC()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			if raw, rErr := os.ReadFile(pidFile); rErr == nil && strings.TrimSpace(string(raw)) != "" {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		cancel()
	}()

	start := time.Now()
	_, runErr := RunGodotHeadless(ctx, GodotHeadlessOptions{
		ProjectPath: t.TempDir(),
		Mode:        "import",
	}, nil)
	elapsed := time.Since(start)
	if runErr == nil {
		t.Fatal("expected cancelled tool run to return error")
	}
	if elapsed > 6*time.Second {
		t.Fatalf("tool cancel took too long (%s), possible pipe deadlock", elapsed)
	}
	rawPID, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("expected grandchild pid file to be written: %v", err)
	}
	gcPID, err := strconv.Atoi(strings.TrimSpace(string(rawPID)))
	if err != nil || gcPID <= 0 {
		t.Fatalf("invalid grandchild pid %q: %v", string(rawPID), err)
	}
	// Poll briefly for kernel reaping after SIGKILL to process group.
	dead := false
	for range 30 {
		if err := syscall.Kill(gcPID, 0); err != nil {
			dead = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !dead {
		_ = syscall.Kill(gcPID, syscall.SIGKILL)
		t.Fatalf("grandchild process %d survived parent cancellation", gcPID)
	}
}
