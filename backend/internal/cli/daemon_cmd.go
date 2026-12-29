// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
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
		return rt.runDaemonRestart(ctx, rest)
	case "run":
		return rt.runDaemonRun(ctx, rest)
	case "logs":
		return rt.runDaemonLogs(ctx, rest)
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

func (rt *Runtime) runDaemonLogs(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("daemon logs", rt.JSONOut)
	linesFlag := fs.Int("lines", 200, "maximum journalctl lines when falling back to systemd journal")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	raw, source, err := daemon.ReadServiceLogs(ctx, rt.Paths, *linesFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"source": source, "logs": string(raw)})
	}
	_, err = rt.Stdout.Write(raw)
	return err
}

func (rt *Runtime) runDaemonRun(ctx context.Context, args []string) error {
	fs, _ := newFlagSet("daemon run", rt.JSONOut)
	hostFlag := fs.String("host", daemon.DefaultHost, "bind host (loopback by default; non-loopback requires --security-mode bearer)")
	portFlag := fs.Int("port", daemon.DefaultPort, "bind port (0 = auto free port)")
	dataDirFlag := fs.String("data-dir", rt.Paths.DataDir, "daemon data directory")
	stateDirFlag := fs.String("state-dir", rt.Paths.StateDir, "daemon state directory")
	publicURLFlag := fs.String("public-url", strings.TrimSpace(os.Getenv("GFORGE_PUBLIC_URL")), "external public base URL advertised in Studio/delivery links")
	waitPIDFlag := fs.Int("wait-pid", 0, "optional previous daemon PID to wait for before binding")
	secModeFlag := fs.String("security-mode", firstEnvOrDefault("GFORGE_SECURITY_MODE", "loopback"), "HTTP security policy: loopback|bearer")
	bearerFlag := fs.String("bearer-token", strings.TrimSpace(os.Getenv("GFORGE_BEARER_TOKEN")), "Bearer token required when --security-mode bearer")
	originsFlag := fs.String("allowed-origins", strings.TrimSpace(os.Getenv("GFORGE_ALLOWED_ORIGINS")), "comma-separated allowed CORS origins for bearer mode")
	_ = fs.Bool("foreground", true, "run in foreground")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if rt.RunDaemon == nil {
		return errors.New("daemon runner is not configured")
	}
	var allowedOrigins []string
	for _, raw := range strings.Split(*originsFlag, ",") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			allowedOrigins = append(allowedOrigins, trimmed)
		}
	}
	return rt.RunDaemon(ctx, DaemonRunOptions{
		Host:           *hostFlag,
		Port:           *portFlag,
		PublicURL:      strings.TrimRight(strings.TrimSpace(*publicURLFlag), "/"),
		Paths:          daemon.ResolvePaths(*dataDirFlag, *stateDirFlag),
		WaitPID:        *waitPIDFlag,
		SecurityMode:   strings.ToLower(strings.TrimSpace(*secModeFlag)),
		BearerToken:    strings.TrimSpace(*bearerFlag),
		AllowedOrigins: allowedOrigins,
	})
}

func firstEnvOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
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
	var st daemon.Status
	if rt.Remote != nil {
		if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, "/api/v1/daemon/status", nil, &st); err != nil {
			return err
		}
	} else {
		st = rt.App.DaemonStatus(ctx)
	}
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
