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
		managedBy := daemon.ManagedByStandalone
		if daemon.IsManagedBySystemdProcess() {
			managedBy = daemon.ManagedBySystemd
		}
		return daemon.Status{
			Running:           true,
			PID:               os.Getpid(),
			URL:               a.studioBase,
			Version:           a.build.Version,
			GitCommit:         a.build.GitCommit,
			ManagedBy:         managedBy,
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
		GitHubToken:    firstNonEmpty(os.Getenv("GITHUB_TOKEN"), os.Getenv("GH_TOKEN")),
	})
	if err != nil {
		return a.fallbackCachedUpdate(ctx, ch, err), nil
	}
	res.Channel = ch
	res.GitCommit = a.build.GitCommit
	now := time.Now().UTC()
	if res.CheckedAt == nil {
		res.CheckedAt = &now
	}
	_ = a.store.SaveUpdateCache(ctx, store.UpdateCacheRecord{
		Channel:          ch,
		LatestVersion:    res.LatestVersion,
		LatestTag:        res.LatestTag,
		ReleaseURL:       res.ReleaseURL,
		AssetName:        res.AssetName,
		AssetSHA256:      res.AssetSHA256,
		ManifestVerified: res.ManifestVerified,
		ReleaseNotes:     res.ReleaseNotes,
		PublishedAt:      res.PublishedAt,
		CheckedAt:        *res.CheckedAt,
	})
	a.PublishTopics(ctx, realtime.TopicUpdate)
	return res, nil
}

func (a *App) fallbackCachedUpdate(ctx context.Context, ch string, fetchErr error) selfupdate.Result {
	if cached, cacheErr := a.store.GetUpdateCache(ctx, ch); cacheErr == nil && cached.LatestTag != "" {
		checked := cached.CheckedAt
		return selfupdate.Result{
			CurrentVersion:   a.build.Version,
			LatestVersion:    cached.LatestVersion,
			LatestTag:        cached.LatestTag,
			Channel:          ch,
			GitCommit:        a.build.GitCommit,
			ReleaseURL:       cached.ReleaseURL,
			ReleaseNotes:     cached.ReleaseNotes,
			PublishedAt:      cached.PublishedAt,
			CheckedAt:        &checked,
			AssetName:        cached.AssetName,
			AssetSHA256:      cached.AssetSHA256,
			ManifestVerified: cached.ManifestVerified,
			UpdateAvailable:  selfupdate.IsNewer(a.build.Version, cached.LatestTag),
			CanApply:         !selfupdate.IsLocalDevBuild(a.build.Version),
			Action:           selfupdate.ActionCheckOnly,
			Message:          "Using cached release metadata (" + fetchErr.Error() + ")",
			CheckError:       fetchErr.Error(),
			FromCache:        true,
		}
	}
	now := time.Now().UTC()
	return selfupdate.Result{
		CurrentVersion:  a.build.Version,
		LatestVersion:   a.build.Version,
		LatestTag:       a.build.Version,
		Channel:         ch,
		GitCommit:       a.build.GitCommit,
		CheckedAt:       &now,
		UpdateAvailable: false,
		CanApply:        false,
		Action:          selfupdate.ActionCheckOnly,
		Message:         "Unable to reach upstream releases: " + fetchErr.Error(),
		CheckError:      fetchErr.Error(),
	}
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
		GitHubToken:    firstNonEmpty(os.Getenv("GITHUB_TOKEN"), os.Getenv("GH_TOKEN")),
	})
	if err != nil {
		return res, err
	}
	res.Channel = ch
	res.GitCommit = a.build.GitCommit

	if res.Updated && in.RestartDaemon {
		a.handlePostUpdateRestart(ctx, &res)
	}
	a.PublishTopics(ctx, realtime.TopicUpdate)
	return res, nil
}

func (a *App) handlePostUpdateRestart(ctx context.Context, res *selfupdate.Result) {
	if a.inDaemon {
		if a.requestRestart != nil {
			res.RestartScheduled = true
			fn := a.requestRestart
			go func() {
				time.Sleep(200 * time.Millisecond)
				fn()
			}()
		}
		return
	}
	if a.paths == daemon.DefaultPaths() && daemon.IsUserServiceActive(ctx) {
		if err := daemon.ControlUserService(ctx, "restart"); err == nil {
			res.RestartScheduled = true
			return
		}
	}
	st := daemon.InspectStatus(ctx, a.paths)
	if st.Running {
		_, _ = daemon.Stop(ctx, a.paths)
		if _, err := daemon.Start(ctx, daemon.StartOptions{
			ExecutablePath: res.ExecutablePath,
			Paths:          a.paths,
		}); err == nil {
			res.RestartScheduled = true
		}
	}
}

func normalizeChannel(ch string) string {
	if strings.EqualFold(strings.TrimSpace(ch), "beta") {
		return "beta"
	}
	return "stable"
}
