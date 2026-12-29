// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/enginekits"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// notifyBridge sends a best-effort loopback hot-reload notification to a configured
// [bridge].hotReloadUrl editor listener (Godot/Unity/Unreal). Returns true when delivered.
func (a *App) notifyBridge(ctx context.Context, wsPath, slug, event string, artifacts []string) bool {
	cfg, err := workspace.LoadConfig(wsPath)
	if err != nil || cfg.Bridge == nil {
		return false
	}
	rawURL := strings.TrimSpace(cfg.Bridge.HotReloadURL)
	if rawURL == "" {
		return false
	}
	if strings.HasPrefix(event, "export") && cfg.Bridge.NotifyOnExport != nil && !*cfg.Bridge.NotifyOnExport {
		return false
	}
	if strings.HasPrefix(event, "build") && cfg.Bridge.NotifyOnBuild != nil && !*cfg.Bridge.NotifyOnBuild {
		return false
	}
	if _, vErr := enginekits.ValidateBridgeURL(rawURL); vErr != nil {
		return false
	}
	ev := enginekits.HotReloadEvent{
		WorkspaceSlug: slug,
		Event:         event,
		Artifacts:     artifacts,
		Timestamp:     time.Now().UTC().Format(time.RFC3339),
	}
	return enginekits.NotifyHotReload(ctx, rawURL, ev, nil) == nil
}
