// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Command gforge is the single static binary serving CLI, MCP, and local Studio daemon modes.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/selfupdate"
)

var (
	version   = "dev"
	gitCommit = "unknown"
	buildTime = "unknown"
)

var errRestartRequested = errors.New("daemon restart requested after self-update")

func main() {
	if err := runMain(os.Args[1:]); err != nil {
		if errors.Is(err, errRestartRequested) {
			os.Exit(daemon.ServiceRestartExitCode)
		}
		var exitErr *cli.ExitCodeError
		if errors.As(err, &exitErr) {
			fmt.Fprintf(os.Stderr, "gforge: %v\n", exitErr)
			os.Exit(exitErr.Code)
		}
		fmt.Fprintf(os.Stderr, "gforge: %v\n", err)
		os.Exit(1)
	}
}

func runMain(rawArgs []string) error {
	globalOpts, rest, err := cli.ParseGlobalFlags(rawArgs)
	if err != nil {
		return err
	}
	paths := daemon.ResolvePaths(globalOpts.DataDir, globalOpts.StateDir)
	build := app.BuildInfo{
		Version:   version,
		GitCommit: gitCommit,
		BuildTime: buildTime,
		StartedAt: time.Now().UTC(),
	}

	// Fast path for version/help/completion without opening SQLite.
	if len(rest) == 0 || isFastPathCmd(rest[0]) {
		rt := &cli.Runtime{
			Build:   build,
			Paths:   paths,
			Stdout:  os.Stdout,
			Stderr:  os.Stderr,
			Stdin:   os.Stdin,
			JSONOut: globalOpts.JSONOut,
		}
		return cli.DispatchCommand(context.Background(), rt, rest)
	}

	// Foreground daemon runner manages its own SQLite/Broker/Watcher lifecycle cleanly.
	if len(rest) >= 2 && rest[0] == "daemon" && rest[1] == "run" {
		rt := &cli.Runtime{
			Build:   build,
			Paths:   paths,
			Stdout:  os.Stdout,
			Stderr:  os.Stderr,
			Stdin:   os.Stdin,
			JSONOut: globalOpts.JSONOut,
			RunDaemon: func(ctx context.Context, opts cli.DaemonRunOptions) error {
				return serveDaemon(ctx, build, opts)
			},
		}
		return cli.DispatchCommand(context.Background(), rt, rest)
	}

	ctx := context.Background()
	var notifier *selfupdate.NotifierHandle
	if shouldRunUpdateNotifier(rest[0], globalOpts.JSONOut, rest) {
		notifier = selfupdate.StartBackgroundCheck(ctx, selfupdate.NotifierOptions{
			CurrentVersion: build.Version,
			CachePath:      filepath.Join(paths.StateDir, "update-check.json"),
			IsTTY:          isStderrTTY(),
		})
	}

	application, cleanup, err := assembleCLIApp(ctx, build, paths, globalOpts.TrustWorkspacePlugins)
	if err != nil {
		return err
	}
	defer cleanup()

	var remote *cli.RemoteClient
	if globalOpts.ServerURL != "" {
		remote = cli.NewRemoteClient(globalOpts.ServerURL, globalOpts.Token)
	}
	rt := &cli.Runtime{
		App:          application,
		Build:        build,
		Paths:        paths,
		Remote:       remote,
		ReviewStore:  globalOpts.ReviewStore,
		PreviewStore: globalOpts.PreviewStore,
		Stdout:       os.Stdout,
		Stderr:       os.Stderr,
		Stdin:        os.Stdin,
		JSONOut:      globalOpts.JSONOut,
		RunDaemon: func(dCtx context.Context, opts cli.DaemonRunOptions) error {
			return serveDaemon(dCtx, build, opts)
		},
	}
	err = cli.DispatchCommand(ctx, rt, rest)
	if err == nil && notifier != nil {
		if notice := notifier.WaitNotice(); notice != "" {
			_, _ = fmt.Fprint(os.Stderr, "\n"+notice)
		}
	}
	return err
}

func isFastPathCmd(cmd string) bool {
	switch cmd {
	case "version", "-v", "--version", "help", "-h", "--help", "completion", "schema":
		return true
	default:
		return false
	}
}

func shouldRunUpdateNotifier(cmd string, globalJSON bool, args []string) bool {
	if globalJSON {
		return false
	}
	switch cmd {
	case "mcp", "daemon", "update", "upgrade", "self-update":
		return false
	}
	for _, a := range args {
		if a == "--json" {
			return false
		}
	}
	return true
}

func isStderrTTY() bool {
	info, err := os.Stderr.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}
