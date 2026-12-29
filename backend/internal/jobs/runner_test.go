// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package jobs_test

import (
	"context"
	"slices"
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
