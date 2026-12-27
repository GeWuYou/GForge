// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
)

func (rt *Runtime) runDaemon(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("daemon requires a subcommand: start|stop|status|restart|run|logs|install-service|uninstall-service")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "start":
		return rt.runDaemonStart(ctx, rest)
	case "stop":
		return rt.runDaemonStop(ctx, rest)
	case "status":
		return rt.runDaemonStatus(ctx, rest)
	case "restart":
		_, _ = daemon.Stop(ctx, rt.Paths)
		return rt.runDaemonStart(ctx, rest)
	case "run":
		return rt.runDaemonRun(ctx, rest)
	case "logs":
		raw, err := os.ReadFile(rt.Paths.LogFile)
		if err != nil {
			return fmt.Errorf("read daemon log %s: %w", rt.Paths.LogFile, err)
		}
		_, err = rt.Stdout.Write(raw)
		return err
	case "install-service":
		fs, jsonFlag := newFlagSet("daemon install-service", rt.JSONOut)
		portFlag := fs.Int("port", daemon.DefaultPort, "service port")
		if _, err := splitFlagsAndPositionals(fs, rest); err != nil {
			return err
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		unitPath, err := daemon.InstallUserService(exe, rt.Paths, *portFlag)
		if err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, map[string]any{"installed": true, "unitPath": unitPath})
		}
		_, err = fmt.Fprintf(rt.Stdout, "Installed user service unit: %s\n", unitPath)
		return err
	case "uninstall-service":
		fs, jsonFlag := newFlagSet("daemon uninstall-service", rt.JSONOut)
		if _, err := splitFlagsAndPositionals(fs, rest); err != nil {
			return err
		}
		unitPath, err := daemon.UninstallUserService()
		if err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, map[string]any{"uninstalled": true, "unitPath": unitPath})
		}
		_, err = fmt.Fprintf(rt.Stdout, "Removed user service unit: %s\n", unitPath)
		return err
	default:
		return fmt.Errorf("unknown daemon subcommand %q", sub)
	}
}

func (rt *Runtime) runDaemonRun(ctx context.Context, args []string) error {
	fs, _ := newFlagSet("daemon run", rt.JSONOut)
	hostFlag := fs.String("host", daemon.DefaultHost, "loopback bind host")
	portFlag := fs.Int("port", daemon.DefaultPort, "bind port (0 = auto free port)")
	dataDirFlag := fs.String("data-dir", rt.Paths.DataDir, "daemon data directory")
	stateDirFlag := fs.String("state-dir", rt.Paths.StateDir, "daemon state directory")
	_ = fs.Bool("foreground", true, "run in foreground")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if rt.RunDaemon == nil {
		return errors.New("daemon runner is not configured")
	}
	return rt.RunDaemon(ctx, *hostFlag, *portFlag, daemon.ResolvePaths(*dataDirFlag, *stateDirFlag))
}

func (rt *Runtime) runDaemonStart(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("daemon start", rt.JSONOut)
	hostFlag := fs.String("host", daemon.DefaultHost, "loopback host")
	portFlag := fs.Int("port", daemon.DefaultPort, "bind port (0 = auto free port)")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	st, err := daemon.Start(ctx, daemon.StartOptions{
		Host:  *hostFlag,
		Port:  *portFlag,
		Paths: rt.Paths,
	})
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, st)
	}
	_, err = fmt.Fprintf(rt.Stdout, "GForge Studio daemon running (PID %d): %s\n", st.PID, st.URL)
	return err
}

func (rt *Runtime) runDaemonStop(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("daemon stop", rt.JSONOut)
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	stopped, err := daemon.Stop(ctx, rt.Paths)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"stopped": stopped})
	}
	if stopped {
		_, err = fmt.Fprintln(rt.Stdout, "GForge Studio daemon stopped.")
		return err
	}
	_, err = fmt.Fprintln(rt.Stdout, "GForge Studio daemon is not running.")
	return err
}

func (rt *Runtime) runDaemonStatus(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("daemon status", rt.JSONOut)
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	st := rt.App.DaemonStatus(ctx)
	if *jsonFlag {
		return writeJSON(rt.Stdout, st)
	}
	if !st.Running {
		_, err := fmt.Fprintln(rt.Stdout, "GForge Studio daemon: stopped")
		return err
	}
	_, err := fmt.Fprintf(rt.Stdout, "GForge Studio daemon: running (PID %d) %s [%s]\n", st.PID, st.URL, st.Version)
	return err
}

func (rt *Runtime) runStudio(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("studio", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace directory to register")
	paletteFlag := fs.String("palette", "", "optional palette ID deep-link")
	hostFlag := fs.String("host", daemon.DefaultHost, "loopback host")
	portFlag := fs.Int("port", daemon.DefaultPort, "daemon port")
	fgFlag := fs.Bool("foreground", false, "run studio server in foreground")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}

	var slug string
	if strings.TrimSpace(*wsFlag) != "" {
		summary, err := rt.App.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
			Path:          *wsFlag,
			InitIfMissing: true,
		})
		if err != nil {
			return err
		}
		slug = summary.Slug
	}
	if *fgFlag {
		if rt.RunDaemon == nil {
			return errors.New("daemon runner is not configured")
		}
		return rt.RunDaemon(ctx, *hostFlag, *portFlag, rt.Paths)
	}
	st, err := daemon.Start(ctx, daemon.StartOptions{
		Host:  *hostFlag,
		Port:  *portFlag,
		Paths: rt.Paths,
	})
	if err != nil {
		return err
	}
	url := st.URL
	if slug != "" {
		url = fmt.Sprintf("%s/w/%s/palette", strings.TrimRight(st.URL, "/"), slug)
		if strings.TrimSpace(*paletteFlag) != "" {
			url += "/" + strings.TrimSpace(*paletteFlag)
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"url": url, "pid": st.PID, "workspace": slug})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Studio ready: %s\n", url)
	return err
}

func (rt *Runtime) runUpdate(ctx context.Context, args []string) error {
	sub := "check"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}
	switch sub {
	case "check":
		fs, jsonFlag := newFlagSet("update check", rt.JSONOut)
		chFlag := fs.String("channel", "stable", "release channel: stable|beta")
		if _, err := splitFlagsAndPositionals(fs, rest); err != nil {
			return err
		}
		res, err := rt.App.CheckUpdate(ctx, *chFlag)
		if err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, res)
		}
		_, err = fmt.Fprintln(rt.Stdout, res.Message)
		return err
	case "apply":
		fs, jsonFlag := newFlagSet("update apply", rt.JSONOut)
		chFlag := fs.String("channel", "stable", "release channel: stable|beta")
		verFlag := fs.String("version", "", "explicit version tag")
		forceFlag := fs.Bool("force", false, "overwrite dev build")
		restartFlag := fs.Bool("restart-daemon", true, "restart running daemon after swap")
		if _, err := splitFlagsAndPositionals(fs, rest); err != nil {
			return err
		}
		res, err := rt.App.ApplyUpdate(ctx, app.ApplyUpdateInput{
			Channel:       *chFlag,
			TargetVersion: *verFlag,
			Force:         *forceFlag,
			RestartDaemon: *restartFlag,
		})
		if err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, res)
		}
		_, err = fmt.Fprintln(rt.Stdout, res.Message)
		return err
	default:
		return fmt.Errorf("unknown update subcommand %q (expected: check|apply)", sub)
	}
}
