// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/selfupdate"
	"github.com/GeWuYou/GForge/internal/store"
)

// ApplyUpdateInput configures a binary self-update invocation.
type ApplyUpdateInput struct {
	Channel       string
	TargetVersion string
	Force         bool
	RestartDaemon bool
}

// DaemonStatus returns the live local daemon status and watched workspace slugs.
func (a *App) DaemonStatus(ctx context.Context) daemon.Status {
	if a.inDaemon {
		started := a.build.StartedAt
		watched := []string{}
		if a.watcher != nil {
			watched = a.watcher.WatchedSlugs()
		}
		return daemon.Status{
			Running:           true,
			PID:               os.Getpid(),
			URL:               a.studioBase,
			Version:           a.build.Version,
			DataDir:           a.paths.DataDir,
			StateDir:          a.paths.StateDir,
			StartedAt:         &started,
			WatchedWorkspaces: watched,
		}
	}
	return daemon.InspectStatus(ctx, a.paths)
}

// CheckUpdate queries GitHub Releases for a newer GForge binary and caches the result in SQLite.
func (a *App) CheckUpdate(ctx context.Context, channel string) (selfupdate.Result, error) {
	ch := normalizeChannel(channel)
	res, err := selfupdate.Run(ctx, selfupdate.Options{
		CurrentVersion: a.build.Version,
		Channel:        ch,
		CheckOnly:      true,
		GitHubToken:    os.Getenv("GITHUB_TOKEN"),
	})
	if err != nil {
		// Fall back cleanly to cached update status when offline or no releases published yet.
		if cached, cacheErr := a.store.GetUpdateCache(ctx, ch); cacheErr == nil && cached.LatestTag != "" {
			return selfupdate.Result{
				CurrentVersion:  a.build.Version,
				LatestVersion:   cached.LatestVersion,
				LatestTag:       cached.LatestTag,
				ReleaseURL:      cached.ReleaseURL,
				AssetName:       cached.AssetName,
				AssetSHA256:     cached.AssetSHA256,
				UpdateAvailable: selfupdate.IsNewer(a.build.Version, cached.LatestTag),
				Action:          selfupdate.ActionCheckOnly,
				Message:         "Using cached release metadata (" + err.Error() + ")",
			}, nil
		}
		return selfupdate.Result{
			CurrentVersion:  a.build.Version,
			LatestVersion:   a.build.Version,
			LatestTag:       a.build.Version,
			UpdateAvailable: false,
			Action:          selfupdate.ActionCheckOnly,
			Message:         "Unable to reach upstream releases: " + err.Error(),
		}, nil
	}
	_ = a.store.SaveUpdateCache(ctx, store.UpdateCacheRecord{
		Channel:       ch,
		LatestVersion: res.LatestVersion,
		LatestTag:     res.LatestTag,
		ReleaseURL:    res.ReleaseURL,
		AssetName:     res.AssetName,
		AssetSHA256:   res.AssetSHA256,
		CheckedAt:     time.Now().UTC(),
	})
	a.PublishTopics(ctx, realtime.TopicUpdate)
	return res, nil
}

// ApplyUpdate downloads, verifies, smoke-tests, and atomically replaces the current gforge binary.
func (a *App) ApplyUpdate(ctx context.Context, in ApplyUpdateInput) (selfupdate.Result, error) {
	ch := normalizeChannel(in.Channel)
	res, err := selfupdate.Run(ctx, selfupdate.Options{
		CurrentVersion: a.build.Version,
		Channel:        ch,
		TargetVersion:  strings.TrimSpace(in.TargetVersion),
		Force:          in.Force,
		CheckOnly:      false,
		GitHubToken:    os.Getenv("GITHUB_TOKEN"),
	})
	if err != nil {
		return res, err
	}
	if res.Updated && in.RestartDaemon && !a.inDaemon {
		st := daemon.InspectStatus(ctx, a.paths)
		if st.Running {
			_, _ = daemon.Stop(ctx, a.paths)
			_, _ = daemon.Start(ctx, daemon.StartOptions{
				ExecutablePath: res.ExecutablePath,
				Paths:          a.paths,
			})
		}
	}
	a.PublishTopics(ctx, realtime.TopicUpdate)
	return res, nil
}

func normalizeChannel(ch string) string {
	if strings.EqualFold(strings.TrimSpace(ch), "beta") {
		return "beta"
	}
	return "stable"
}
