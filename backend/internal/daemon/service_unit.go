// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"fmt"
	"strings"
)

// RenderSystemdUserUnit renders a systemd --user unit file for running GForge Studio
// in the background on Linux workstations.
func RenderSystemdUserUnit(exePath string, paths Paths, port int) string {
	paths = ensurePaths(paths)
	if port <= 0 {
		port = DefaultPort
	}
	exe := strings.TrimSpace(exePath)
	if exe == "" {
		exe = "gforge"
	}
	return fmt.Sprintf(`[Unit]
Description=GForge Local Studio Daemon
After=network.target

[Service]
Type=simple
Environment=GFORGE_MANAGED_SERVICE=systemd
ExecStart=%s daemon run --foreground --host %s --port %d --data-dir %s --state-dir %s
Restart=on-failure
RestartForceExitStatus=%d
RestartSec=2

[Install]
WantedBy=default.target
`, quoteSystemdArg(exe), DefaultHost, port, quoteSystemdArg(paths.DataDir), quoteSystemdArg(paths.StateDir), ServiceRestartExitCode)
}

func quoteSystemdArg(s string) string {
	if !strings.ContainsAny(s, " \t\"'\\") {
		return s
	}
	escaped := strings.ReplaceAll(s, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, "\"", "\\\"")
	return `"` + escaped + `"`
}
