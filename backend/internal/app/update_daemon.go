// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/selfupdate"
	"github.com/GeWuYou/GForge/internal/store"
)

const (
	updateCheckCacheTTL   = 10 * time.Minute
	updateCheckFetchLimit = 30 * time.Second
)

type updateFlight struct {
	done chan struct{}
	res  selfupdate.Result
	err  error
}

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
// Unless refresh is true, a fresh (<10m) cached entry is returned immediately without hitting upstream.
// Concurrent upstream fetches for the same channel are coalesced.
func (a *App) CheckUpdate(ctx context.Context, channel string, refresh bool) (selfupdate.Result, error) {
	ch := normalizeChannel(channel)
	if !refresh && a.store != nil {
		if cached, cacheErr := a.store.GetUpdateCache(ctx, ch); cacheErr == nil && cached.LatestTag != "" && time.Since(cached.CheckedAt) < updateCheckCacheTTL {
			return a.freshCachedUpdateResult(ch, cached), nil
		}
	}
	return a.coalescedCheckUpdate(ctx, ch)
}

func (a *App) coalescedCheckUpdate(ctx context.Context, ch string) (selfupdate.Result, error) {
	a.updateFlightMu.Lock()
	if a.updateFlights == nil {
		a.updateFlights = make(map[string]*updateFlight)
	}
	if flight, ok := a.updateFlights[ch]; ok {
		a.updateFlightMu.Unlock()
		return waitUpdateFlight(ctx, flight)
	}
	flight := &updateFlight{done: make(chan struct{})}
	a.updateFlights[ch] = flight
	a.updateFlightMu.Unlock()

	go func() {
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), updateCheckFetchLimit)
		defer cancel()
		res, err := a.fetchAndCacheUpdate(fetchCtx, ch)

		a.updateFlightMu.Lock()
		flight.res = res
		flight.err = err
		if a.updateFlights[ch] == flight {
			delete(a.updateFlights, ch)
		}
		a.updateFlightMu.Unlock()
		close(flight.done)
	}()

	return waitUpdateFlight(ctx, flight)
}

func waitUpdateFlight(ctx context.Context, flight *updateFlight) (selfupdate.Result, error) {
	select {
	case <-flight.done:
		return flight.res, flight.err
	case <-ctx.Done():
		return selfupdate.Result{}, ctx.Err()
	}
}

func (a *App) fetchAndCacheUpdate(ctx context.Context, ch string) (selfupdate.Result, error) {
	runner := a.updateRunner
	if runner == nil {
		runner = selfupdate.Run
	}
	res, err := runner(ctx, selfupdate.Options{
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
	if a.store != nil {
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
	}
	return res, nil
}

func (a *App) freshCachedUpdateResult(ch string, cached store.UpdateCacheRecord) selfupdate.Result {
	checked := cached.CheckedAt
	updateAvail := selfupdate.IsNewer(a.build.Version, cached.LatestTag)
	canApply := !selfupdate.IsLocalDevBuild(a.build.Version)
	var msg string
	switch {
	case !canApply:
		msg = fmt.Sprintf("Local build %s; latest %s release is %s", a.build.Version, ch, cached.LatestTag)
	case updateAvail:
		msg = fmt.Sprintf("Update available: %s -> %s", a.build.Version, cached.LatestTag)
	default:
		msg = fmt.Sprintf("Already up to date (%s)", a.build.Version)
	}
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
		UpdateAvailable:  updateAvail,
		CanApply:         canApply,
		Action:           selfupdate.ActionCheckOnly,
		Message:          msg,
		CheckError:       "",
		FromCache:        true,
	}
}

func (a *App) fallbackCachedUpdate(ctx context.Context, ch string, fetchErr error) selfupdate.Result {
	if a.store != nil {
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
	if !a.updateApplyMu.TryLock() {
		return selfupdate.Result{}, domain.ConflictError("an update is already in progress", nil)
	}
	defer a.updateApplyMu.Unlock()

	ch := normalizeChannel(in.Channel)
	targetVersion := strings.TrimSpace(in.TargetVersion)
	if targetVersion != "" {
		if _, ok := selfupdate.ParseSemVer(targetVersion); !ok {
			return selfupdate.Result{}, domain.InvalidInputError("invalid target version (expected SemVer such as v0.2.0)", map[string]string{"targetVersion": targetVersion})
		}
	}
	runner := a.updateRunner
	if runner == nil {
		runner = selfupdate.Run
	}
	res, err := runner(ctx, selfupdate.Options{
		CurrentVersion: a.build.Version,
		Channel:        ch,
		TargetVersion:  targetVersion,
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
		prevState, _ := daemon.LoadState(a.paths.StateFile)
		_, _ = daemon.Stop(ctx, a.paths)
		if _, err := daemon.Start(ctx, daemon.StartOptions{
			ExecutablePath: res.ExecutablePath,
			Host:           prevState.Host,
			Port:           prevState.Port,
			Paths:          a.paths,
			Security: daemon.SecurityOptions{
				Mode:           prevState.SecurityMode,
				AllowedOrigins: prevState.AllowedOrigins,
				BearerToken:    strings.TrimSpace(os.Getenv("GFORGE_BEARER_TOKEN")),
			},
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
