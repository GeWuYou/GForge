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

func assembleCLIApp(ctx context.Context, build app.BuildInfo, paths daemon.Paths) (*app.App, func(), error) {
	st, err := sqlite.Open(ctx, paths.DBPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open store %s: %w", paths.DBPath, err)
	}
	application := app.New(app.Config{
		Build:    build,
		Paths:    paths,
		Store:    st,
		InDaemon: false,
	})
	cleanup := func() {
		_ = st.Close()
	}
	return application, cleanup, nil
}

func serveDaemon(ctx context.Context, build app.BuildInfo, opts cli.DaemonRunOptions) error {
	host := opts.Host
	if host == "" {
		host = daemon.DefaultHost
	}
	paths := opts.Paths
	waitForPreviousPID(ctx, opts.WaitPID)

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

	ln, actualPort, err := listenLoopback(host, opts.Port)
	if err != nil {
		return err
	}
	baseURL := fmt.Sprintf("http://%s:%d", host, actualPort)

	broker, watcher, err := startRealtimeDeps()
	if err != nil {
		_ = ln.Close()
		return err
	}

	restartCh := make(chan struct{}, 1)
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
		App:    application,
		Broker: broker,
		MCP:    mcpserver.New(application),
	})
	srv := &http.Server{Handler: engine, ReadHeaderTimeout: 10 * time.Second}

	if err := daemon.SaveState(paths.StateFile, daemon.State{
		PID: os.Getpid(), Host: host, Port: actualPort, URL: baseURL,
		Version: build.Version, DataDir: paths.DataDir, StateDir: paths.StateDir, StartedAt: build.StartedAt,
	}); err != nil {
		_ = watcher.Close()
		broker.Close()
		_ = ln.Close()
		return fmt.Errorf("save daemon state: %w", err)
	}
	defer func() { _ = daemon.RemoveState(paths.StateFile) }()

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
	case <-restartCh:
		restarting = true
	case serveErr := <-errCh:
		_ = watcher.Close()
		broker.Close()
		return serveErr
	}

	return shutdownDaemonServer(srv, watcher, broker, errCh, restarting, host, actualPort, paths)
}

func shutdownDaemonServer(
	srv *http.Server,
	watcher *realtime.HybridWatcher,
	broker *realtime.Broker,
	errCh <-chan error,
	restarting bool,
	host string,
	actualPort int,
	paths daemon.Paths,
) error {
	if restarting && !daemon.IsManagedBySystemdProcess() {
		_ = daemon.SpawnRestartHandoff("", host, actualPort, paths, os.Getpid())
	}
	// Close watcher and SSE broker BEFORE http.Server.Shutdown so open SSE streams exit immediately.
	_ = watcher.Close()
	broker.Close()

	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	if serveErr := <-errCh; serveErr != nil {
		return serveErr
	}
	if restarting && daemon.IsManagedBySystemdProcess() {
		return errRestartRequested
	}
	return nil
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
	deadline := time.Now().Add(5 * time.Second)
	for daemon.IsProcessAlive(prevPID) && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func listenLoopback(host string, port int) (net.Listener, int, error) {
	lc := net.ListenConfig{}
	addr := fmt.Sprintf("%s:%d", host, port)
	ln, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil && port == daemon.DefaultPort {
		// Automatically fall back to an ephemeral port if the default Studio port is occupied.
		ln, err = lc.Listen(context.Background(), "tcp", fmt.Sprintf("%s:0", host))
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
