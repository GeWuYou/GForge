// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/mcpserver"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func assembleCLIApp(ctx context.Context, build app.BuildInfo, paths daemon.Paths, trustWorkspacePlugins bool) (*app.App, func(), error) {
	st, err := sqlite.Open(ctx, paths.DBPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open store %s: %w", paths.DBPath, err)
	}
	application := app.New(app.Config{
		Build:                 build,
		Paths:                 paths,
		Store:                 st,
		InDaemon:              false,
		TrustWorkspacePlugins: trustWorkspacePlugins,
	})
	cleanup := func() {
		application.Close()
		_ = st.Close()
	}
	return application, cleanup, nil
}

func serveDaemon(ctx context.Context, build app.BuildInfo, opts cli.DaemonRunOptions) error {
	host := opts.Host
	if host == "" {
		host = daemon.DefaultHost
	}
	secPolicy, err := resolveDaemonSecurityPolicy(host, opts)
	if err != nil {
		return err
	}
	paths := opts.Paths
	// Resolve canonical executable path at startup before any self-update replaces the binary on disk
	// (on Linux, /proc/self/exe becomes "<path> (deleted)" after atomic rename).
	exePath := resolveCanonicalExecutablePath()
	waitForPreviousPID(ctx, opts.WaitPID)

	if paths.LockFile != "" {
		unlockDaemon, lockErr := daemon.AcquireLock(paths.LockFile, true)
		if lockErr != nil {
			return fmt.Errorf("another gforge daemon instance already holds %s: %w", paths.LockFile, lockErr)
		}
		defer unlockDaemon()
	}

	st, err := sqlite.Open(ctx, paths.DBPath)
	if err != nil {
		return fmt.Errorf("open store %s: %w", paths.DBPath, err)
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = st.CheckpointWAL(shutCtx)
		_ = st.Close()
	}()

	ln, actualPort, err := listenLoopback(ctx, host, opts.Port, opts.WaitPID > 0)
	if err != nil {
		return err
	}
	baseURL := resolveDaemonPublicURL(host, actualPort, opts.PublicURL)

	broker, watcher, err := startRealtimeDeps()
	if err != nil {
		_ = ln.Close()
		return err
	}

	srv, application, restartCh, shutdownCh := buildDaemonHTTPServer(ctx, build, paths, baseURL, st, broker, watcher, secPolicy)
	defer application.Close()

	if err := daemon.SaveState(paths.StateFile, daemon.State{
		PID: os.Getpid(), Host: host, Port: actualPort, URL: baseURL,
		Version: build.Version, DataDir: paths.DataDir, StateDir: paths.StateDir,
		SecurityMode: string(secPolicy.Mode), AllowedOrigins: append([]string(nil), secPolicy.AllowedOrigins...),
		StartedAt: build.StartedAt,
	}); err != nil {
		_ = watcher.Close()
		broker.Close()
		_ = ln.Close()
		return fmt.Errorf("save daemon state: %w", err)
	}
	defer func() { _ = daemon.RemoveStateIfPID(paths.StateFile, os.Getpid()) }()

	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	restarting := false
	select {
	case <-sigCtx.Done():
	case <-shutdownCh:
	case <-restartCh:
		restarting = true
	case serveErr := <-errCh:
		_ = watcher.Close()
		broker.Close()
		return serveErr
	}

	return shutdownDaemonServer(srv, watcher, broker, errCh, restarting, exePath, host, actualPort, paths, secPolicy)
}

func buildDaemonHTTPServer(
	ctx context.Context,
	build app.BuildInfo,
	paths daemon.Paths,
	baseURL string,
	st *sqlite.Store,
	broker *realtime.Broker,
	watcher *realtime.HybridWatcher,
	secPolicy router.SecurityPolicy,
) (*http.Server, *app.App, <-chan struct{}, <-chan struct{}) {
	restartCh := make(chan struct{}, 1)
	shutdownCh := make(chan struct{}, 1)
	application := app.New(app.Config{
		Build:      build,
		Paths:      paths,
		StudioBase: baseURL,
		Store:      st,
		Broker:     broker,
		Watcher:    watcher,
		InDaemon:   true,
		RequestRestart: func() {
			select {
			case restartCh <- struct{}{}:
			default:
			}
		},
	})
	watcher.SetOnWorkspaceChange(func(_ string, root string) {
		application.InvalidateObserveCache(root)
	})
	application.AttachAllWorkspacesToWatcher(ctx)

	engine := router.New(router.Options{
		App:      application,
		Broker:   broker,
		MCP:      mcpserver.New(application),
		Security: &secPolicy,
		RequestShutdown: func() {
			select {
			case shutdownCh <- struct{}{}:
			default:
			}
		},
	})
	return &http.Server{Handler: engine, ReadHeaderTimeout: 10 * time.Second}, application, restartCh, shutdownCh
}

func resolveDaemonSecurityPolicy(host string, opts cli.DaemonRunOptions) (router.SecurityPolicy, error) {
	modeStr := strings.ToLower(strings.TrimSpace(opts.SecurityMode))
	if modeStr == "" {
		modeStr = string(router.SecurityModeLoopback)
	}
	switch router.SecurityPolicyMode(modeStr) {
	case router.SecurityModeLoopback:
		if !isLoopbackBindHost(host) {
			return router.SecurityPolicy{}, fmt.Errorf("non-loopback bind host %q requires --security-mode bearer with --bearer-token", host)
		}
		return router.DefaultSecurityPolicy(), nil
	case router.SecurityModeBearer:
		token := strings.TrimSpace(opts.BearerToken)
		if token == "" {
			return router.SecurityPolicy{}, errors.New("--security-mode bearer requires a non-empty --bearer-token (or GFORGE_BEARER_TOKEN)")
		}
		return router.SecurityPolicy{
			Mode:           router.SecurityModeBearer,
			BearerToken:    token,
			AllowedOrigins: append([]string(nil), opts.AllowedOrigins...),
		}, nil
	default:
		return router.SecurityPolicy{}, fmt.Errorf("unsupported --security-mode %q (expected: loopback|bearer)", opts.SecurityMode)
	}
}

func isLoopbackBindHost(host string) bool {
	h := strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if h == "" || h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func shutdownDaemonServer(
	srv *http.Server,
	watcher *realtime.HybridWatcher,
	broker *realtime.Broker,
	errCh <-chan error,
	restarting bool,
	exePath string,
	host string,
	actualPort int,
	paths daemon.Paths,
	secPolicy router.SecurityPolicy,
) error {
	var handoffErr error
	if restarting && !daemon.IsManagedBySystemdProcess() {
		secOpts := daemon.SecurityOptions{
			Mode:           string(secPolicy.Mode),
			BearerToken:    secPolicy.BearerToken,
			AllowedOrigins: append([]string(nil), secPolicy.AllowedOrigins...),
		}
		if err := daemon.SpawnRestartHandoff(exePath, host, actualPort, paths, os.Getpid(), secOpts); err != nil {
			handoffErr = fmt.Errorf("restart handoff: %w", err)
			_, _ = fmt.Fprintf(os.Stderr, "gforge daemon: %v\n", handoffErr)
		}
	}
	// Close watcher and SSE broker BEFORE http.Server.Shutdown so open SSE streams exit immediately.
	_ = watcher.Close()
	broker.Close()

	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	if serveErr := <-errCh; serveErr != nil {
		if handoffErr != nil {
			return errors.Join(serveErr, handoffErr)
		}
		return serveErr
	}
	if handoffErr != nil {
		return handoffErr
	}
	if restarting && daemon.IsManagedBySystemdProcess() {
		return errRestartRequested
	}
	return nil
}

func resolveCanonicalExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, evalErr := filepath.EvalSymlinks(exe); evalErr == nil {
		return resolved
	}
	return filepath.Clean(exe)
}

func startRealtimeDeps() (*realtime.Broker, *realtime.HybridWatcher, error) {
	broker := realtime.NewBroker()
	watcher, err := realtime.NewHybridWatcher(broker)
	if err != nil {
		broker.Close()
		return nil, nil, fmt.Errorf("init hybrid watcher: %w", err)
	}
	return broker, watcher, nil
}

func waitForPreviousPID(ctx context.Context, prevPID int) {
	if prevPID <= 0 || prevPID == os.Getpid() {
		return
	}
	deadline := time.Now().Add(15 * time.Second)
	for daemon.IsProcessAlive(prevPID) && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func resolveDaemonPublicURL(host string, port int, publicURL string) string {
	if trimmed := strings.TrimRight(strings.TrimSpace(publicURL), "/"); trimmed != "" {
		return trimmed
	}
	displayHost := strings.Trim(strings.TrimSpace(host), "[]")
	switch displayHost {
	case "", "0.0.0.0":
		displayHost = "127.0.0.1"
	case "::":
		displayHost = "::1"
	}
	return "http://" + net.JoinHostPort(displayHost, strconv.Itoa(port))
}

func listenLoopback(ctx context.Context, host string, port int, retryBind bool) (net.Listener, int, error) {
	lc := net.ListenConfig{}
	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	addr := net.JoinHostPort(cleanHost, strconv.Itoa(port))
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil && retryBind && port > 0 {
		deadline := time.Now().Add(3 * time.Second)
		for err != nil && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return nil, 0, ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			ln, err = lc.Listen(ctx, "tcp", addr)
		}
	}
	if err != nil && port == daemon.DefaultPort {
		// Automatically fall back to an ephemeral port if the default Studio port is occupied.
		ln, err = lc.Listen(ctx, "tcp", net.JoinHostPort(cleanHost, "0"))
	}
	if err != nil {
		return nil, 0, fmt.Errorf("listen %s: %w", addr, err)
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return nil, 0, errors.New("unexpected non-TCP listener address")
	}
	return ln, tcpAddr.Port, nil
}
