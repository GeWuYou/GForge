// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/GeWuYou/GForge/internal/realtime"
)

const sseHeartbeatInterval = 20 * time.Second

type sseStreamResponse struct {
	ctx    context.Context
	broker *realtime.Broker
}

func (r *sseStreamResponse) VisitGetEventStreamResponse(w http.ResponseWriter) error {
	if r.broker == nil {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		return nil
	}

	sub, err := r.broker.Subscribe(realtime.AllTopics()...)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		if errors.Is(err, realtime.ErrCapacityExceeded) {
			_ = json.NewEncoder(w).Encode(map[string]string{
				"code":    "stream_capacity_exceeded",
				"message": "realtime stream capacity exceeded",
			})
			return nil
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"code":    "stream_unavailable",
			"message": "realtime stream unavailable",
		})
		return nil
	}
	defer r.broker.Unsubscribe(sub)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	flusher, canFlush := w.(http.Flusher)

	writeSSEEvent(w, "connected", map[string]any{"topics": realtime.AllTopics()})
	if canFlush {
		flusher.Flush()
	}

	ticker := time.NewTicker(sseHeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.ctx.Done():
			return nil
		case batch, ok := <-sub.Batches():
			if !ok {
				return nil
			}
			payload := map[string]any{"topics": batch.Topics}
			if len(batch.Scopes) > 0 {
				payload["scopes"] = batch.Scopes
				payload["workspaceSlug"] = batch.Scopes[0].WorkspaceSlug
				payload["projectId"] = batch.Scopes[0].ProjectID
				payload["domain"] = batch.Scopes[0].Domain
				payload["targetId"] = batch.Scopes[0].TargetID
			}
			writeSSEEvent(w, "invalidate", payload)
			if canFlush {
				flusher.Flush()
			}
		case <-ticker.C:
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			if canFlush {
				flusher.Flush()
			}
		}
	}
}

func writeSSEEvent(w http.ResponseWriter, event string, payload any) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, encoded)
}
