// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Command gforge is the single static binary serving CLI, MCP, and local Studio daemon modes.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
)

var (
	version   = "v0.1.0-dev"
	gitCommit = "unknown"
	buildTime = "unknown"
)

func main() {
	if err := runMain(os.Args[1:]); err != nil {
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

	// Fast path for version/help without opening SQLite.
	if len(rest) == 0 || rest[0] == "version" || rest[0] == "help" || rest[0] == "-h" || rest[0] == "--help" {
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
			RunDaemon: func(ctx context.Context, host string, port int, p daemon.Paths) error {
				return serveDaemon(ctx, build, host, port, p)
			},
		}
		return cli.DispatchCommand(context.Background(), rt, rest)
	}

	ctx := context.Background()
	application, cleanup, err := assembleCLIApp(ctx, build, paths)
	if err != nil {
		return err
	}
	defer cleanup()

	rt := &cli.Runtime{
		App:     application,
		Build:   build,
		Paths:   paths,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Stdin:   os.Stdin,
		JSONOut: globalOpts.JSONOut,
		RunDaemon: func(dCtx context.Context, host string, port int, p daemon.Paths) error {
			return serveDaemon(dCtx, build, host, port, p)
		},
	}
	return cli.DispatchCommand(ctx, rt, rest)
}
