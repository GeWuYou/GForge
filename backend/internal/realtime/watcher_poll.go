// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

func isWatchLimitError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "no space left") ||
		strings.Contains(lower, "too many open files") ||
		strings.Contains(lower, "inotify") ||
		strings.Contains(lower, "watch limit")
}

type slugDebouncer struct {
	window   time.Duration
	onFlush  func(topics []Topic)
	mu       sync.Mutex
	pending  map[Topic]struct{}
	hadEvent bool
	timer    *time.Timer
	stopped  bool
}

func newSlugDebouncer(window time.Duration, onFlush func(topics []Topic)) *slugDebouncer {
	return &slugDebouncer{
		window:  window,
		onFlush: onFlush,
		pending: make(map[Topic]struct{}),
	}
}

func (d *slugDebouncer) push(topic Topic, hasTopic bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopped {
		return
	}
	d.hadEvent = true
	if hasTopic {
		d.pending[topic] = struct{}{}
	}
	if d.window <= 0 {
		d.flushLocked()
		return
	}
	if d.timer == nil {
		d.timer = time.AfterFunc(d.window, d.flush)
	}
}

func (d *slugDebouncer) flush() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.flushLocked()
}

func (d *slugDebouncer) flushLocked() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if d.stopped || !d.hadEvent {
		return
	}
	d.hadEvent = false
	topics := make([]Topic, 0, len(d.pending))
	for t := range d.pending {
		topics = append(topics, t)
	}
	clear(d.pending)
	slices.Sort(topics)
	if d.onFlush != nil {
		d.onFlush(topics)
	}
}

func (d *slugDebouncer) stop() {
	d.mu.Lock()
	d.stopped = true
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.mu.Unlock()
}

func (w *HybridWatcher) publishWorkspaceTopics(slug string, topics []Topic) {
	for _, topic := range topics {
		w.broker.PublishScoped(ScopedScope{
			WorkspaceSlug: slug,
			ProjectID:     slug,
			Domain:        domainForTopic(topic),
		}, topic)
	}
}

func (w *HybridWatcher) runPollLoop(ctx context.Context, slug, root string, prev map[string]fileStamp, done chan struct{}) {
	defer close(done)

	baseInterval := w.pollInterval
	if baseInterval <= 0 {
		baseInterval = defaultPollInterval
	}
	currentInterval := baseInterval
	idleTicks := 0
	timer := time.NewTimer(currentInterval)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			scanStart := time.Now()
			curr := w.snapshotWorkspace(root)
			scanDuration := time.Since(scanStart)
			if topics := w.diffSnapshots(root, prev, curr); len(topics) > 0 {
				w.notifyChange(slug, root)
				w.publishWorkspaceTopics(slug, topics)
				idleTicks = 0
				currentInterval = baseInterval
			} else {
				idleTicks++
				currentInterval = nextAdaptivePollInterval(baseInterval, currentInterval, idleTicks, scanDuration)
			}
			prev = curr
			timer.Reset(currentInterval)
		}
	}
}

func nextAdaptivePollInterval(base, current time.Duration, idleTicks int, scanDuration time.Duration) time.Duration {
	maxInterval := min(base*maxAdaptivePollFactor, maxAdaptivePollCap)
	if maxInterval < base {
		maxInterval = base
	}
	next := current
	if idleTicks >= adaptiveIdleBackoffMin && next < maxInterval {
		next = min(next*2, maxInterval)
	}
	if minByScan := scanDuration * 2; minByScan > next {
		next = min(minByScan, maxAdaptivePollCap)
	}
	return next
}

func (w *HybridWatcher) snapshotWorkspace(root string) map[string]fileStamp {
	snap := make(map[string]fileStamp)
	recordFile := func(p string) {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			snap[p] = fileStamp{
				modUnixNano: info.ModTime().UnixNano(),
				size:        info.Size(),
			}
		}
	}

	recordFile(filepath.Join(root, "gforge.toml"))
	spec := w.specCache.get(root)
	for _, rel := range spec.paletteDirs {
		scanMatchingDir(filepath.Join(root, filepath.FromSlash(rel)), recordFile, ".json")
	}
	if spec.uiChromeDir != "" {
		scanMatchingDir(filepath.Join(root, filepath.FromSlash(spec.uiChromeDir)), recordFile, ".json")
	}
	if spec.spritesDir != "" {
		scanMatchingDir(filepath.Join(root, filepath.FromSlash(spec.spritesDir)), recordFile, ".json", ".png")
	}
	if spec.audioDir != "" {
		scanMatchingDir(filepath.Join(root, filepath.FromSlash(spec.audioDir)), recordFile, ".json")
	}
	if spec.portraitsDir != "" {
		scanMatchingDir(filepath.Join(root, filepath.FromSlash(spec.portraitsDir)), recordFile, ".json")
	}
	if spec.vfxDir != "" {
		scanRecursiveDir(filepath.Join(root, filepath.FromSlash(spec.vfxDir)), recordFile, ".json", ".png")
	}
	if spec.trailersDir != "" {
		scanMatchingDir(filepath.Join(root, filepath.FromSlash(spec.trailersDir)), recordFile, ".json")
	}
	for _, src := range spec.sources {
		for _, f := range src.files {
			recordFile(filepath.Join(root, filepath.FromSlash(f)))
		}
		for _, dir := range src.roots {
			scanRecursiveDir(filepath.Join(root, filepath.FromSlash(dir)), recordFile)
		}
	}
	return snap
}

func scanRecursiveDir(dir string, record func(string), suffixes ...string) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return
	}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // best-effort poll scan skips transient/unreadable paths
		}
		if d.IsDir() {
			if p != dir && isIgnoredWatchDirName(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		lower := strings.ToLower(d.Name())
		if strings.HasSuffix(lower, ".import") {
			return nil
		}
		if len(suffixes) == 0 {
			record(p)
			return nil
		}
		for _, sfx := range suffixes {
			if strings.HasSuffix(lower, sfx) {
				record(p)
				break
			}
		}
		return nil
	})
}

func scanMatchingDir(dir string, record func(string), suffixes ...string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		lower := strings.ToLower(entry.Name())
		for _, sfx := range suffixes {
			if strings.HasSuffix(lower, sfx) {
				record(filepath.Join(dir, entry.Name()))
				break
			}
		}
	}
}

func (w *HybridWatcher) diffSnapshots(root string, prev, curr map[string]fileStamp) []Topic {
	changed := make(map[Topic]bool)
	mark := func(p string) {
		if topic, ok := w.classifyWorkspacePath(root, p); ok {
			changed[topic] = true
		}
	}

	for p, stamp := range curr {
		if prevStamp, ok := prev[p]; !ok || prevStamp != stamp {
			mark(p)
		}
	}
	for p := range prev {
		if _, ok := curr[p]; !ok {
			mark(p)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	out := make([]Topic, 0, len(changed))
	for t := range changed {
		out = append(out, t)
	}
	slices.Sort(out)
	return out
}

func (w *HybridWatcher) classifyWorkspacePath(root, targetPath string) (Topic, bool) {
	rel, err := filepath.Rel(root, targetPath)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	return w.specCache.get(root).classifyRelPath(rel)
}
