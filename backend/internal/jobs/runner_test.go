// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package jobs_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/jobs"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func openJobTestStore(t *testing.T) *sqlite.Store {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.UpsertWorkspace(ctx, store.WorkspaceRecord{
		Slug: "demo", Name: "Demo", Path: t.TempDir(), Engine: "godot4",
	}); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	return st
}

func TestJobRunnerLifecycleProgressLogsSSEAndCancel(t *testing.T) {
	ctx := context.Background()
	st := openJobTestStore(t)
	broker := realtime.NewBroker(realtime.WithCoalesceWindow(10 * time.Millisecond))
	defer broker.Close()
	sub, err := broker.Subscribe(realtime.TopicJob)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	runner := jobs.NewRunner(st, broker, jobs.Options{Workers: 2, DefaultTimeout: 5 * time.Second})
	defer runner.Close()

	runner.Register(jobs.KindUIBake, func(_ context.Context, _ jobs.SubmitRequest, h *jobs.Handle) (any, error) {
		h.Log("step 1")
		h.ReportProgress(50, "halfway")
		h.Log("step 2")
		return map[string]any{"plates": 3}, nil
	})

	startedCh := make(chan struct{}, 1)
	runner.Register(jobs.KindAudioRender, func(jobCtx context.Context, _ jobs.SubmitRequest, h *jobs.Handle) (any, error) {
		h.Log("blocking until cancelled")
		startedCh <- struct{}{}
		<-jobCtx.Done()
		return nil, jobCtx.Err()
	})

	// 1) Successful job with progress, logs, and SSE notifications.
	j1, err := runner.Submit(ctx, jobs.SubmitRequest{WorkspaceSlug: "demo", Kind: jobs.KindUIBake, TargetID: "hud"})
	if err != nil {
		t.Fatalf("submit ui_bake: %v", err)
	}
	var done1 jobs.Job
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		done1, err = runner.Get(ctx, j1.ID)
		if err != nil {
			t.Fatalf("get j1: %v", err)
		}
		if jobs.IsTerminalStatus(done1.Status) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if done1.Status != jobs.StatusSucceeded || done1.ProgressPct != 100 {
		t.Fatalf("j1 final state = %+v, want succeeded 100%%", done1)
	}
	if len(done1.Logs) < 3 {
		t.Fatalf("expected persisted logs on j1, got %v", done1.Logs)
	}

	// Verify SSE TopicJob event arrived with scoped metadata.
	select {
	case batch := <-sub.Batches():
		if !slices.Contains(batch.Topics, realtime.TopicJob) {
			t.Fatalf("expected TopicJob in SSE batch, got %v", batch.Topics)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for TopicJob SSE event")
	}

	// 2) Cancel a running job.
	j2, err := runner.Submit(ctx, jobs.SubmitRequest{WorkspaceSlug: "demo", Kind: jobs.KindAudioRender, TargetID: "sfx"})
	if err != nil {
		t.Fatalf("submit audio_render: %v", err)
	}
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for j2 to start")
	}
	cancelled, err := runner.Cancel(ctx, j2.ID)
	if err != nil {
		t.Fatalf("cancel j2: %v", err)
	}
	if cancelled.Status != jobs.StatusCancelled {
		t.Fatalf("cancelled status = %q, want cancelled", cancelled.Status)
	}

	listed, err := runner.List(ctx, "demo", "", 10)
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("expected 2 persisted jobs, got %d", len(listed))
	}
}

func TestJobRunnerCrashRecoveryPersistedParamsScrubAndTerminalImmutability(t *testing.T) {
	ctx := context.Background()
	st := openJobTestStore(t)

	// 1. Seed orphaned queued & running rows to simulate a daemon crash before NewRunner.
	orphanQueued, err := st.CreateJob(ctx, store.JobRecord{
		WorkspaceSlug: "demo",
		Kind:          jobs.KindUIBake,
		TargetID:      "hud-old",
		Status:        jobs.StatusQueued,
		Message:       "queued",
		CreatedAt:     time.Now().UTC().Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("seed queued job: %v", err)
	}
	orphanRunning, err := st.CreateJob(ctx, store.JobRecord{
		WorkspaceSlug: "demo",
		Kind:          jobs.KindAudioRender,
		TargetID:      "sfx-old",
		Status:        jobs.StatusRunning,
		Message:       "running",
		CreatedAt:     time.Now().UTC().Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("seed running job: %v", err)
	}

	runner := jobs.NewRunner(st, nil, jobs.Options{Workers: 2, DefaultTimeout: 5 * time.Second})
	defer runner.Close()

	for _, id := range []string{orphanQueued.ID, orphanRunning.ID} {
		rec, err := runner.Get(ctx, id)
		if err != nil {
			t.Fatalf("get reconciled job %s: %v", id, err)
		}
		if rec.Status != jobs.StatusFailed || !strings.Contains(rec.Error, "interrupted by daemon restart") {
			t.Fatalf("expected orphaned job %s to be marked failed on startup, got %+v", id, rec)
		}
	}

	// 2. Persisted target_id and scrubbed params_json (secrets redacted in SQLite).
	runner.Register(jobs.KindUIBake, func(_ context.Context, _ jobs.SubmitRequest, _ *jobs.Handle) (any, error) {
		return map[string]any{"ok": true}, nil
	})
	submitted, err := runner.Submit(ctx, jobs.SubmitRequest{
		WorkspaceSlug: "demo",
		Kind:          jobs.KindUIBake,
		TargetID:      "hud-main",
		Params: map[string]any{
			"scale":       2,
			"bearerToken": "top-secret-token",
			"nested": map[string]any{
				"api_key": "secret-api-key",
				"safe":    "keep-me",
			},
		},
	})
	if err != nil {
		t.Fatalf("submit job: %v", err)
	}
	rawRec, err := st.GetJob(ctx, submitted.ID)
	if err != nil {
		t.Fatalf("store.GetJob: %v", err)
	}
	if rawRec.TargetID != "hud-main" {
		t.Fatalf("expected persisted target_id=hud-main, got %q", rawRec.TargetID)
	}
	if strings.Contains(rawRec.ParamsJSON, "top-secret-token") || strings.Contains(rawRec.ParamsJSON, "secret-api-key") {
		t.Fatalf("secrets leaked into SQLite params_json: %s", rawRec.ParamsJSON)
	}
	if !strings.Contains(rawRec.ParamsJSON, "[REDACTED]") || !strings.Contains(rawRec.ParamsJSON, "keep-me") {
		t.Fatalf("expected redacted placeholder and safe params in params_json: %s", rawRec.ParamsJSON)
	}

	// 3. Terminal transition immutability in SQLite: cancelled cannot be overwritten by succeeded.
	gateCh := make(chan struct{})
	startedCh := make(chan struct{})
	runner.Register(jobs.KindAudioRender, func(_ context.Context, _ jobs.SubmitRequest, _ *jobs.Handle) (any, error) {
		close(startedCh)
		<-gateCh
		// Deliberately ignore ctx.Err() and attempt to return success after Cancel!
		return map[string]any{"late": true}, nil
	})
	jRace, err := runner.Submit(ctx, jobs.SubmitRequest{WorkspaceSlug: "demo", Kind: jobs.KindAudioRender, TargetID: "sfx"})
	if err != nil {
		t.Fatalf("submit race job: %v", err)
	}
	<-startedCh
	cancelled, err := runner.Cancel(ctx, jRace.ID)
	if err != nil || cancelled.Status != jobs.StatusCancelled {
		t.Fatalf("cancel race job: got %+v err=%v", cancelled, err)
	}
	close(gateCh)
	time.Sleep(100 * time.Millisecond)

	finalRec, err := st.GetJob(ctx, jRace.ID)
	if err != nil {
		t.Fatalf("get final race job: %v", err)
	}
	if finalRec.Status != jobs.StatusCancelled {
		t.Fatalf("cancelled job was overwritten to %q", finalRec.Status)
	}
	// Direct SQLite UpdateJob attempt on terminal row must also be ignored.
	finalRec.Status = jobs.StatusSucceeded
	kept, err := st.UpdateJob(ctx, finalRec)
	if err != nil {
		t.Fatalf("UpdateJob on terminal row: %v", err)
	}
	if kept.Status != jobs.StatusCancelled {
		t.Fatalf("SQLite UpdateJob overwrote terminal status to %q", kept.Status)
	}
}

func TestJobRunnerCancelUpdateErrorDoesNotPoisonState(t *testing.T) {
	ctx := context.Background()
	st := openJobTestStore(t)
	runner := jobs.NewRunner(st, nil, jobs.Options{Workers: 1, DefaultTimeout: 5 * time.Second})
	defer runner.Close()

	startedCh := make(chan struct{})
	proceedCh := make(chan struct{})
	runner.Register(jobs.KindUIBake, func(_ context.Context, _ jobs.SubmitRequest, h *jobs.Handle) (any, error) {
		close(startedCh)
		<-proceedCh
		h.ReportProgress(55, "still active after failed cancel")
		h.Log("continuing after failed cancel")
		return map[string]any{"done": true}, nil
	})

	submitted, err := runner.Submit(ctx, jobs.SubmitRequest{WorkspaceSlug: "demo", Kind: jobs.KindUIBake, TargetID: "hud"})
	if err != nil {
		t.Fatalf("submit job: %v", err)
	}
	<-startedCh

	// Fail Cancel via an already-cancelled caller context so store.UpdateJob fails.
	cancelledCtx, cancelCaller := context.WithCancel(ctx)
	cancelCaller()
	if _, err := runner.Cancel(cancelledCtx, submitted.ID); err == nil {
		t.Fatal("expected Cancel with cancelled caller context to fail")
	}

	// Let the job progress, log, and complete; it must not be poisoned by stale r.cancelled state.
	close(proceedCh)
	var finalJob jobs.Job
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		finalJob, err = runner.Get(ctx, submitted.ID)
		if err != nil {
			t.Fatalf("get job: %v", err)
		}
		if jobs.IsTerminalStatus(finalJob.Status) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalJob.Status != jobs.StatusSucceeded || finalJob.ProgressPct != 100 {
		t.Fatalf("expected job to succeed after failed Cancel, got %+v", finalJob)
	}
	foundLog := false
	for _, line := range finalJob.Logs {
		if strings.Contains(line, "continuing after failed cancel") {
			foundLog = true
			break
		}
	}
	if !foundLog {
		t.Fatalf("expected post-failed-cancel log to be persisted, got %v", finalJob.Logs)
	}
}
