// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveStateIfPIDOnlyRemovesMatchingPID(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "daemon.json")
	if err := SaveState(stateFile, State{PID: 424242, Host: DefaultHost, Port: 4173}); err != nil {
		t.Fatalf("SaveState: %v", err)
	}

	// Non-matching PID must preserve the state file.
	if err := RemoveStateIfPID(stateFile, 111111); err != nil {
		t.Fatalf("RemoveStateIfPID mismatch: %v", err)
	}
	if _, err := os.Stat(stateFile); err != nil {
		t.Fatalf("expected state file to remain when PID does not match, stat err=%v", err)
	}

	// Matching PID removes the state file.
	if err := RemoveStateIfPID(stateFile, 424242); err != nil {
		t.Fatalf("RemoveStateIfPID match: %v", err)
	}
	if _, err := os.Stat(stateFile); !os.IsNotExist(err) {
		t.Fatalf("expected state file removed when PID matches, stat err=%v", err)
	}
}

func TestStopRefusesUnverifiedProcessIdentity(t *testing.T) {
	// Fake non-GForge HTTP server returning non-GForge JSON on /api/v1/health.
	otherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"not-gforge"}`))
	}))
	defer otherSrv.Close()

	paths := ResolvePaths(filepath.Join(t.TempDir(), "data"), filepath.Join(t.TempDir(), "state"))
	// Point daemon state at our own alive PID + the fake server URL.
	if err := SaveState(paths.StateFile, State{
		PID:      os.Getpid(),
		Host:     DefaultHost,
		Port:     4173,
		URL:      otherSrv.URL,
		Version:  "0.1.0",
		DataDir:  paths.DataDir,
		StateDir: paths.StateDir,
	}); err != nil {
		t.Fatalf("SaveState: %v", err)
	}

	// Stop MUST refuse to signal our process because /api/v1/health did not verify GForge!
	if _, err := Stop(context.Background(), paths); err == nil {
		t.Fatalf("expected Stop to refuse when /api/v1/health fails GForge identity check")
	}
}
