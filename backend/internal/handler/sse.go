// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"encoding/json"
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
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	flusher, canFlush := w.(http.Flusher)
	if r.broker == nil {
		return nil
	}

	sub, err := r.broker.Subscribe(realtime.AllTopics()...)
	if err != nil {
		return nil
	}
	defer r.broker.Unsubscribe(sub)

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
		case topics, ok := <-sub.Events():
			if !ok {
				return nil
			}
			writeSSEEvent(w, "invalidate", map[string]any{"topics": topics})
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
