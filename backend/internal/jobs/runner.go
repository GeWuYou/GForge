// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
)

const (
	defaultQueueSize     = 64
	defaultTimeoutSec    = 120
	maxTimeoutSec        = 1800
	maxJobLogLines       = 500
	jobStoreOpTimeoutSec = 5
)

// Options configures a Runner worker pool.
type Options struct {
	Workers           int
	QueueSize         int
	DefaultTimeout    time.Duration
	MaxTimeout        time.Duration
	WithStrictContext func(context.Context) context.Context
}

type queuedTask struct {
	jobID string
	req   SubmitRequest
}

// Runner executes persistent async jobs using a bounded worker pool and SQLite storage.
type Runner struct {
	store          store.Store
	broker         *realtime.Broker
	defaultTimeout time.Duration
	maxTimeout     time.Duration
	withStrictCtx  func(context.Context) context.Context

	mu        sync.Mutex
	closed    bool
	executors map[string]Executor
	cancels   map[string]context.CancelFunc
	cancelled map[string]bool
	records   map[string]store.JobRecord
	jobLocks  map[string]*sync.Mutex

	baseCtx    context.Context
	baseCancel context.CancelFunc
	queue      chan queuedTask
	wg         sync.WaitGroup
}

// NewRunner starts a bounded background worker pool for async jobs.
func NewRunner(st store.Store, broker *realtime.Broker, opts Options) *Runner {
	workers := opts.Workers
	if workers <= 0 {
		workers = min(max(runtime.NumCPU(), 2), 4)
	}
	qSize := opts.QueueSize
	if qSize <= 0 {
		qSize = defaultQueueSize
	}
	defTimeout := opts.DefaultTimeout
	if defTimeout <= 0 {
		defTimeout = defaultTimeoutSec * time.Second
	}
	maxTimeout := opts.MaxTimeout
	if maxTimeout <= 0 {
		maxTimeout = maxTimeoutSec * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &Runner{
		store:          st,
		broker:         broker,
		defaultTimeout: defTimeout,
		maxTimeout:     maxTimeout,
		withStrictCtx:  opts.WithStrictContext,
		executors:      make(map[string]Executor),
		cancels:        make(map[string]context.CancelFunc),
		cancelled:      make(map[string]bool),
		records:        make(map[string]store.JobRecord),
		jobLocks:       make(map[string]*sync.Mutex),
		baseCtx:        ctx,
		baseCancel:     cancel,
		queue:          make(chan queuedTask, qSize),
	}
	r.reconcileOrphanedJobs()
	for i := 0; i < workers; i++ {
		r.wg.Add(1)
		go r.workerLoop()
	}
	return r
}

// Register binds an Executor function to a job kind.
func (r *Runner) Register(kind string, exec Executor) {
	if strings.TrimSpace(kind) == "" || exec == nil {
		return
	}
	r.mu.Lock()
	r.executors[kind] = exec
	r.mu.Unlock()
}

// Submit validates, persists, and enqueues a new async job.
func (r *Runner) Submit(ctx context.Context, req SubmitRequest) (Job, error) {
	req.WorkspaceSlug = strings.TrimSpace(req.WorkspaceSlug)
	req.Kind = strings.TrimSpace(req.Kind)
	req.TargetID = strings.TrimSpace(req.TargetID)
	if req.WorkspaceSlug == "" {
		return Job{}, domain.InvalidInputError("job workspaceSlug is required", nil)
	}
	if !IsValidKind(req.Kind) {
		return Job{}, domain.InvalidInputError("unsupported job kind: "+req.Kind, nil)
	}
	if r.store == nil {
		return Job{}, domain.InvalidInputError("job store is unavailable", nil)
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return Job{}, domain.ConflictError("job runner is shutting down", nil)
	}
	if _, ok := r.executors[req.Kind]; !ok {
		r.mu.Unlock()
		return Job{}, domain.InvalidInputError("no executor registered for job kind: "+req.Kind, nil)
	}
	r.mu.Unlock()

	now := time.Now().UTC()
	initialLogs, _ := json.Marshal([]string{fmt.Sprintf("[%s] queued %s job", now.Format(time.RFC3339), req.Kind)})
	rec, err := r.store.CreateJob(ctx, store.JobRecord{
		WorkspaceSlug: req.WorkspaceSlug,
		Kind:          req.Kind,
		TargetID:      req.TargetID,
		ParamsJSON:    marshalScrubbedParams(req.Params),
		Status:        StatusQueued,
		ProgressPct:   0,
		Message:       "queued",
		LogsJSON:      string(initialLogs),
		CreatedAt:     now,
	})
	if err != nil {
		return Job{}, err
	}

	r.mu.Lock()
	if r.closed || r.baseCtx.Err() != nil {
		r.mu.Unlock()
		nowDone := time.Now().UTC()
		rec.Status = StatusCancelled
		rec.Message = "cancelled"
		rec.Error = "job runner is shutting down"
		rec.FinishedAt = &nowDone
		_, _ = r.store.UpdateJob(context.Background(), rec)
		return Job{}, domain.ConflictError("job runner is shutting down", nil)
	}
	r.records[rec.ID] = rec
	select {
	case r.queue <- queuedTask{jobID: rec.ID, req: req}:
		r.mu.Unlock()
	default:
		delete(r.records, rec.ID)
		r.mu.Unlock()
		failMsg := "job queue capacity exceeded"
		nowDone := time.Now().UTC()
		rec.Status = StatusFailed
		rec.Error = failMsg
		rec.Message = failMsg
		rec.FinishedAt = &nowDone
		_, _ = r.store.UpdateJob(ctx, rec)
		return Job{}, domain.ConflictError(failMsg, nil)
	}

	r.publishJobEvent(rec.WorkspaceSlug, rec.ID)
	return recordToJob(rec), nil
}

// Get retrieves a job by ID from persistent storage.
func (r *Runner) Get(ctx context.Context, id string) (Job, error) {
	if r.store == nil {
		return Job{}, domain.InvalidInputError("job store is unavailable", nil)
	}
	rec, err := r.store.GetJob(ctx, strings.TrimSpace(id))
	if err != nil {
		return Job{}, err
	}
	return recordToJob(rec), nil
}

// List retrieves recent jobs optionally filtered by workspace slug and status.
func (r *Runner) List(ctx context.Context, workspaceSlug, status string, limit int) ([]Job, error) {
	if r.store == nil {
		return []Job{}, nil
	}
	recs, err := r.store.ListJobs(ctx, workspaceSlug, status, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(recs))
	for _, rec := range recs {
		out = append(out, recordToJob(rec))
	}
	return out, nil
}

// Cancel cancels a queued or running job without holding r.mu across SQLite writes.
func (r *Runner) Cancel(ctx context.Context, id string) (Job, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return Job{}, domain.InvalidInputError("job id is required", nil)
	}
	if r.store == nil {
		return Job{}, domain.InvalidInputError("job store is unavailable", nil)
	}
	jmu := r.lockJob(cleanID)
	defer jmu.Unlock()

	r.mu.Lock()
	rec, cached := r.records[cleanID]
	cancelFn := r.cancels[cleanID]
	inMemory := cached || cancelFn != nil
	r.mu.Unlock()

	if !cached {
		loaded, err := r.store.GetJob(ctx, cleanID)
		if err != nil {
			return Job{}, err
		}
		rec = loaded
	}
	if IsTerminalStatus(rec.Status) {
		r.mu.Lock()
		delete(r.records, cleanID)
		delete(r.cancelled, cleanID)
		r.mu.Unlock()
		return recordToJob(rec), nil
	}

	now := time.Now().UTC()
	rec.Status = StatusCancelled
	rec.Message = "cancelled"
	rec.Error = "cancelled by user"
	rec.FinishedAt = &now
	rec.LogsJSON = appendLogJSON(rec.LogsJSON, fmt.Sprintf("[%s] cancelled", now.Format(time.RFC3339)))

	updated, err := r.store.UpdateJob(ctx, rec)
	if err != nil {
		return Job{}, err
	}

	r.mu.Lock()
	delete(r.records, cleanID)
	if fn := r.cancels[cleanID]; fn != nil {
		cancelFn = fn
		inMemory = true
	}
	delete(r.cancels, cleanID)
	if updated.Status == StatusCancelled && inMemory {
		r.cancelled[cleanID] = true
	}
	r.mu.Unlock()
	if updated.Status == StatusCancelled && cancelFn != nil {
		cancelFn()
	}

	r.publishJobEvent(updated.WorkspaceSlug, updated.ID)
	return recordToJob(updated), nil
}

// Close cancels active jobs, waits for workers to exit, and marks queued tasks cancelled.
func (r *Runner) Close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	cancels := make([]context.CancelFunc, 0, len(r.cancels))
	for _, fn := range r.cancels {
		cancels = append(cancels, fn)
	}
	r.mu.Unlock()

	for _, fn := range cancels {
		fn()
	}
	r.baseCancel()
	r.wg.Wait()
	r.drainQueuedAsCancelled()

	r.mu.Lock()
	clear(r.cancelled)
	clear(r.records)
	clear(r.jobLocks)
	r.mu.Unlock()
}

func (r *Runner) workerLoop() {
	defer r.wg.Done()
	for {
		if r.baseCtx.Err() != nil {
			return
		}
		select {
		case <-r.baseCtx.Done():
			return
		case task := <-r.queue:
			if r.baseCtx.Err() != nil {
				return
			}
			r.executeTask(task)
		}
	}
}

func (r *Runner) executeTask(task queuedTask) {
	jmu := r.lockJob(task.jobID)
	r.mu.Lock()
	if r.closed || r.baseCtx.Err() != nil || r.cancelled[task.jobID] {
		delete(r.cancelled, task.jobID)
		delete(r.records, task.jobID)
		r.mu.Unlock()
		jmu.Unlock()
		return
	}
	execFn := r.executors[task.req.Kind]
	rec, ok := r.records[task.jobID]
	r.mu.Unlock()

	if !ok {
		loadCtx, cancel := context.WithTimeout(context.Background(), jobStoreOpTimeoutSec*time.Second)
		loaded, err := r.store.GetJob(loadCtx, task.jobID)
		cancel()
		if err != nil || IsTerminalStatus(loaded.Status) {
			jmu.Unlock()
			return
		}
		rec = loaded
	}

	timeout := r.resolveTimeout(task.req.TimeoutSec)
	jobCtx, cancel := context.WithTimeout(r.baseCtx, timeout)
	defer cancel()
	if task.req.StrictOrigin && r.withStrictCtx != nil {
		jobCtx = r.withStrictCtx(jobCtx)
	}

	now := time.Now().UTC()
	rec.Status = StatusRunning
	rec.ProgressPct = max(rec.ProgressPct, 1)
	rec.Message = "running"
	rec.StartedAt = &now
	rec.LogsJSON = appendLogJSON(rec.LogsJSON, fmt.Sprintf("[%s] started %s (timeout=%s)", now.Format(time.RFC3339), task.req.Kind, timeout))
	updated := r.persistRecord(rec)

	r.mu.Lock()
	if r.cancelled[task.jobID] || IsTerminalStatus(updated.Status) {
		delete(r.cancels, task.jobID)
		delete(r.records, task.jobID)
		r.mu.Unlock()
		jmu.Unlock()
		return
	}
	r.cancels[task.jobID] = cancel
	r.records[task.jobID] = updated
	r.mu.Unlock()
	jmu.Unlock()

	r.publishJobEvent(updated.WorkspaceSlug, updated.ID)

	handle := &Handle{runner: r, jobID: task.jobID}
	result, execErr := runExecutorSafely(jobCtx, execFn, task.req, handle)
	r.finishTask(task.jobID, updated, result, execErr)
}

func (r *Runner) finishTask(jobID string, fallbackRec store.JobRecord, result any, execErr error) {
	finished := time.Now().UTC()
	jmu := r.lockJob(jobID)
	defer func() {
		jmu.Unlock()
		r.releaseJobLock(jobID)
	}()

	r.mu.Lock()
	delete(r.cancels, jobID)
	wasCancelled := r.cancelled[jobID]
	delete(r.cancelled, jobID)
	rec, exists := r.records[jobID]
	delete(r.records, jobID)
	r.mu.Unlock()

	if !exists {
		if wasCancelled {
			return
		}
		rec = fallbackRec
	}
	if IsTerminalStatus(rec.Status) {
		return
	}

	rec.FinishedAt = &finished
	switch {
	case wasCancelled || errors.Is(execErr, context.Canceled):
		rec.Status = StatusCancelled
		rec.Message = "cancelled"
		if rec.Error == "" {
			rec.Error = "cancelled"
		}
		rec.LogsJSON = appendLogJSON(rec.LogsJSON, fmt.Sprintf("[%s] job cancelled", finished.Format(time.RFC3339)))
	case execErr != nil:
		rec.Status = StatusFailed
		rec.Error = execErr.Error()
		rec.Message = "failed"
		rec.LogsJSON = appendLogJSON(rec.LogsJSON, fmt.Sprintf("[%s] failed: %s", finished.Format(time.RFC3339), execErr.Error()))
	default:
		rec.Status = StatusSucceeded
		rec.ProgressPct = 100
		rec.Message = "succeeded"
		rec.Error = ""
		if result != nil {
			if raw, err := json.Marshal(result); err == nil {
				rec.ResultJSON = string(raw)
			}
		}
		rec.LogsJSON = appendLogJSON(rec.LogsJSON, fmt.Sprintf("[%s] succeeded", finished.Format(time.RFC3339)))
	}

	persisted := r.persistRecord(rec)
	r.publishJobEvent(persisted.WorkspaceSlug, persisted.ID)
}
