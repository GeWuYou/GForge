// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package jobs

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
)

func runExecutorSafely(ctx context.Context, execFn Executor, req SubmitRequest, handle *Handle) (result any, execErr error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			execErr = fmt.Errorf("job panicked: %v", recovered)
		}
	}()
	return execFn(ctx, req, handle)
}

func (r *Runner) drainQueuedAsCancelled() {
	for {
		select {
		case task := <-r.queue:
			r.mu.Lock()
			rec, ok := r.records[task.jobID]
			delete(r.records, task.jobID)
			delete(r.cancelled, task.jobID)
			r.mu.Unlock()
			if !ok && r.store != nil {
				ctx, cancel := context.WithTimeout(context.Background(), jobStoreOpTimeoutSec*time.Second)
				loaded, err := r.store.GetJob(ctx, task.jobID)
				cancel()
				if err != nil {
					continue
				}
				rec = loaded
			}
			if IsTerminalStatus(rec.Status) {
				continue
			}
			now := time.Now().UTC()
			rec.Status = StatusCancelled
			rec.Message = "cancelled"
			rec.Error = "daemon shutting down"
			rec.FinishedAt = &now
			rec.LogsJSON = appendLogJSON(rec.LogsJSON, fmt.Sprintf("[%s] cancelled on shutdown", now.Format(time.RFC3339)))
			_ = r.persistRecord(rec)
		default:
			return
		}
	}
}

func (r *Runner) resolveTimeout(requestedSec int) time.Duration {
	if requestedSec <= 0 {
		return r.defaultTimeout
	}
	d := time.Duration(requestedSec) * time.Second
	if d > r.maxTimeout {
		return r.maxTimeout
	}
	return d
}

func (r *Runner) updateProgress(jobID string, pct int, msg string) {
	clamped := min(max(pct, 0), 100)
	jmu := r.lockJob(jobID)
	defer jmu.Unlock()

	r.mu.Lock()
	rec, ok := r.records[jobID]
	if !ok || IsTerminalStatus(rec.Status) || r.cancelled[jobID] {
		r.mu.Unlock()
		return
	}
	rec.ProgressPct = clamped
	if trimmed := strings.TrimSpace(msg); trimmed != "" {
		rec.Message = trimmed
	}
	r.records[jobID] = rec
	r.mu.Unlock()

	persisted := r.persistRecord(rec)
	r.mu.Lock()
	if IsTerminalStatus(persisted.Status) {
		delete(r.records, jobID)
	} else if _, still := r.records[jobID]; still {
		r.records[jobID] = persisted
	}
	r.mu.Unlock()
	r.publishJobEvent(persisted.WorkspaceSlug, persisted.ID)
}

func (r *Runner) appendLog(jobID, line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}
	jmu := r.lockJob(jobID)
	defer jmu.Unlock()

	r.mu.Lock()
	rec, ok := r.records[jobID]
	if !ok || IsTerminalStatus(rec.Status) || r.cancelled[jobID] {
		r.mu.Unlock()
		return
	}
	rec.LogsJSON = appendLogJSON(rec.LogsJSON, fmt.Sprintf("[%s] %s", time.Now().UTC().Format(time.RFC3339), trimmed))
	r.records[jobID] = rec
	r.mu.Unlock()

	persisted := r.persistRecord(rec)
	r.mu.Lock()
	if IsTerminalStatus(persisted.Status) {
		delete(r.records, jobID)
	} else if _, still := r.records[jobID]; still {
		r.records[jobID] = persisted
	}
	r.mu.Unlock()
	r.publishJobEvent(persisted.WorkspaceSlug, persisted.ID)
}

func (r *Runner) lockJob(jobID string) *sync.Mutex {
	r.mu.Lock()
	mu, ok := r.jobLocks[jobID]
	if !ok {
		mu = &sync.Mutex{}
		r.jobLocks[jobID] = mu
	}
	r.mu.Unlock()
	mu.Lock()
	return mu
}

func (r *Runner) releaseJobLock(jobID string) {
	r.mu.Lock()
	if _, active := r.records[jobID]; !active {
		delete(r.jobLocks, jobID)
	}
	r.mu.Unlock()
}

func (r *Runner) persistRecord(rec store.JobRecord) store.JobRecord {
	if r.store == nil {
		return rec
	}
	ctx, cancel := context.WithTimeout(context.Background(), jobStoreOpTimeoutSec*time.Second)
	defer cancel()
	updated, err := r.store.UpdateJob(ctx, rec)
	if err != nil {
		return rec
	}
	return updated
}

func (r *Runner) publishJobEvent(slug, jobID string) {
	if r.broker == nil {
		return
	}
	r.broker.PublishScoped(realtime.ScopedScope{
		WorkspaceSlug: slug,
		ProjectID:     slug,
		Domain:        "job",
		TargetID:      jobID,
	}, realtime.TopicJob)
}
