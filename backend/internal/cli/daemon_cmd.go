// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/selfupdate"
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
		return rt.runDaemonRestart(ctx, rest)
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
		return rt.runDaemonInstallService(ctx, rest)
	case "uninstall-service":
		return rt.runDaemonUninstallService(ctx, rest)
	default:
		return fmt.Errorf("unknown daemon subcommand %q", sub)
	}
}

func (rt *Runtime) runDaemonInstallService(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("daemon install-service", rt.JSONOut)
	portFlag := fs.Int("port", daemon.DefaultPort, "service port")
	enableFlag := fs.Bool("enable", true, "reload systemd and enable+start gforge.service")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var unitPath string
	enabled := false
	if *enableFlag {
		unitPath, err = daemon.EnableAndStartUserService(ctx, exe, rt.Paths, *portFlag)
		if err != nil {
			return err
		}
		enabled = true
	} else {
		unitPath, err = daemon.InstallUserService(exe, rt.Paths, *portFlag)
		if err != nil {
			return err
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"installed": true, "enabled": enabled, "unitPath": unitPath})
	}
	if enabled {
		_, err = fmt.Fprintf(rt.Stdout, "Installed and started systemd user service: %s\n", unitPath)
		return err
	}
	_, err = fmt.Fprintf(rt.Stdout, "Installed user service unit: %s\n", unitPath)
	return err
}

func (rt *Runtime) runDaemonUninstallService(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("daemon uninstall-service", rt.JSONOut)
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	unitPath, err := daemon.DisableAndStopUserService(ctx)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"uninstalled": true, "unitPath": unitPath})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Disabled and removed user service unit: %s\n", unitPath)
	return err
}

func (rt *Runtime) runDaemonRun(ctx context.Context, args []string) error {
	fs, _ := newFlagSet("daemon run", rt.JSONOut)
	hostFlag := fs.String("host", daemon.DefaultHost, "loopback bind host")
	portFlag := fs.Int("port", daemon.DefaultPort, "bind port (0 = auto free port)")
	dataDirFlag := fs.String("data-dir", rt.Paths.DataDir, "daemon data directory")
	stateDirFlag := fs.String("state-dir", rt.Paths.StateDir, "daemon state directory")
	waitPIDFlag := fs.Int("wait-pid", 0, "optional previous daemon PID to wait for before binding")
	_ = fs.Bool("foreground", true, "run in foreground")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if rt.RunDaemon == nil {
		return errors.New("daemon runner is not configured")
	}
	return rt.RunDaemon(ctx, DaemonRunOptions{
		Host:    *hostFlag,
		Port:    *portFlag,
		Paths:   daemon.ResolvePaths(*dataDirFlag, *stateDirFlag),
		WaitPID: *waitPIDFlag,
	})
}

func (rt *Runtime) useSystemdService() bool {
	return rt.Paths == daemon.DefaultPaths() && daemon.IsUserServiceInstalled()
}

func (rt *Runtime) runDaemonStart(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("daemon start", rt.JSONOut)
	hostFlag := fs.String("host", daemon.DefaultHost, "loopback host")
	portFlag := fs.Int("port", daemon.DefaultPort, "bind port (0 = auto free port)")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if rt.useSystemdService() && *hostFlag == daemon.DefaultHost && *portFlag == daemon.DefaultPort {
		if err := daemon.ControlUserService(ctx, "start"); err != nil {
			return err
		}
		st := rt.App.DaemonStatus(ctx)
		if *jsonFlag {
			return writeJSON(rt.Stdout, st)
		}
		_, err := fmt.Fprintf(rt.Stdout, "GForge Studio service running (PID %d, systemd): %s\n", st.PID, st.URL)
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
	if rt.useSystemdService() && daemon.IsUserServiceActive(ctx) {
		if err := daemon.ControlUserService(ctx, "stop"); err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, map[string]any{"stopped": true, "managedBy": daemon.ManagedBySystemd})
		}
		_, err := fmt.Fprintln(rt.Stdout, "GForge Studio systemd service stopped.")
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

func (rt *Runtime) runDaemonRestart(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("daemon restart", rt.JSONOut)
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if rt.useSystemdService() {
		if err := daemon.ControlUserService(ctx, "restart"); err != nil {
			return err
		}
		st := rt.App.DaemonStatus(ctx)
		if *jsonFlag {
			return writeJSON(rt.Stdout, st)
		}
		_, err := fmt.Fprintf(rt.Stdout, "GForge Studio service restarted (PID %d, systemd): %s\n", st.PID, st.URL)
		return err
	}
	_, _ = daemon.Stop(ctx, rt.Paths)
	return rt.runDaemonStart(ctx, args)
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
	mode := st.ManagedBy
	if mode == "" {
		mode = daemon.ManagedByStandalone
	}
	_, err := fmt.Fprintf(rt.Stdout, "GForge Studio daemon: running (PID %d, %s) %s [%s]\n", st.PID, mode, st.URL, st.Version)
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
		return rt.RunDaemon(ctx, DaemonRunOptions{
			Host:  *hostFlag,
			Port:  *portFlag,
			Paths: rt.Paths,
		})
	}
	st, err := rt.ensureDaemonRunning(ctx, *hostFlag, *portFlag)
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

func (rt *Runtime) ensureDaemonRunning(ctx context.Context, host string, port int) (daemon.State, error) {
	if rt.useSystemdService() && host == daemon.DefaultHost && port == daemon.DefaultPort {
		if !daemon.IsUserServiceActive(ctx) {
			if err := daemon.ControlUserService(ctx, "start"); err != nil {
				return daemon.State{}, err
			}
		}
		st := rt.App.DaemonStatus(ctx)
		if st.Running {
			return daemon.State{PID: st.PID, URL: st.URL, Version: st.Version}, nil
		}
	}
	return daemon.Start(ctx, daemon.StartOptions{
		Host:  host,
		Port:  port,
		Paths: rt.Paths,
	})
}

func (rt *Runtime) runUpdate(ctx context.Context, args []string) error {
	sub := ""
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}
	switch sub {
	case "check":
		return rt.runUpdateCheck(ctx, rest)
	case "apply":
		return rt.runUpdateApply(ctx, rest)
	case "":
		return rt.runUpdateShorthand(ctx, rest)
	default:
		return fmt.Errorf("unknown update subcommand %q (expected: check|apply)", sub)
	}
}

func (rt *Runtime) runUpdateCheck(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("update check", rt.JSONOut)
	chFlag := fs.String("channel", "stable", "release channel: stable|beta")
	refreshFlag := fs.Bool("refresh", false, "bypass cached update metadata and query upstream")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	res, err := rt.App.CheckUpdate(ctx, *chFlag, *refreshFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	return printUpdateResult(rt.Stdout, res)
}

func (rt *Runtime) runUpdateApply(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("update apply", rt.JSONOut)
	chFlag := fs.String("channel", "stable", "release channel: stable|beta")
	verFlag := fs.String("version", "", "explicit version tag")
	forceFlag := fs.Bool("force", false, "overwrite dev build")
	restartFlag := fs.Bool("restart-daemon", true, "restart running daemon after swap")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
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
	return printUpdateResult(rt.Stdout, res)
}

func (rt *Runtime) runUpdateShorthand(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("update", rt.JSONOut)
	checkFlag := fs.Bool("check", false, "check for updates without downloading or replacing")
	refreshFlag := fs.Bool("refresh", false, "bypass cached update metadata when used with --check")
	chFlag := fs.String("channel", "stable", "release channel: stable|beta")
	verFlag := fs.String("version", "", "explicit version tag")
	forceFlag := fs.Bool("force", false, "overwrite dev build")
	restartFlag := fs.Bool("restart-daemon", true, "restart running daemon after swap")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if *checkFlag {
		res, err := rt.App.CheckUpdate(ctx, *chFlag, *refreshFlag)
		if err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, res)
		}
		return printUpdateResult(rt.Stdout, res)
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
	return printUpdateResult(rt.Stdout, res)
}

func printUpdateResult(w io.Writer, res selfupdate.Result) error {
	if _, err := fmt.Fprintln(w, res.Message); err != nil {
		return err
	}
	if errMsg := strings.TrimSpace(res.CheckError); errMsg != "" {
		if _, err := fmt.Fprintf(w, "Warning: update check error: %s\n", errMsg); err != nil {
			return err
		}
	}
	return nil
}
