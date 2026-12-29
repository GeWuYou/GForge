// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"bytes"
	"strings"
	"sync"
)

type toolLineWriter struct {
	mu         sync.Mutex
	dst        *boundedLogBuffer
	streamName string
	onLog      func(string)
	partial    bytes.Buffer
}

func newToolLineWriter(dst *boundedLogBuffer, streamName string, onLog func(string)) *toolLineWriter {
	return &toolLineWriter{dst: dst, streamName: streamName, onLog: onLog}
}

func (w *toolLineWriter) Write(p []byte) (int, error) {
	total := len(p)
	w.mu.Lock()
	defer w.mu.Unlock()
	for len(p) > 0 {
		idx := bytes.IndexByte(p, '\n')
		if idx < 0 {
			if w.partial.Len() < 512*1024 {
				_, _ = w.partial.Write(p)
			}
			break
		}
		if w.partial.Len() < 512*1024 {
			_, _ = w.partial.Write(p[:idx])
		}
		w.emitLocked(strings.TrimSuffix(w.partial.String(), "\r"))
		w.partial.Reset()
		p = p[idx+1:]
	}
	return total, nil
}

func (w *toolLineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.partial.Len() > 0 {
		w.emitLocked(strings.TrimSuffix(w.partial.String(), "\r"))
		w.partial.Reset()
	}
}

func (w *toolLineWriter) emitLocked(line string) {
	w.dst.WriteLine(line)
	if w.onLog != nil && strings.TrimSpace(line) != "" {
		w.onLog(w.streamName + ": " + line)
	}
}

type boundedLogBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (b *boundedLogBuffer) WriteLine(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() >= b.limit {
		return
	}
	if b.buf.Len() > 0 {
		_ = b.buf.WriteByte('\n')
	}
	rem := b.limit - b.buf.Len()
	if len(line) > rem {
		line = line[:rem]
	}
	_, _ = b.buf.WriteString(line)
}

func (b *boundedLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
