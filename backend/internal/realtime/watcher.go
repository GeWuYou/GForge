// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	defaultPollInterval       = 500 * time.Millisecond
	defaultDebounceWindow     = 30 * time.Millisecond
	maxAdaptivePollFactor     = 4
	maxAdaptivePollCap        = 4 * time.Second
	adaptiveIdleBackoffMin    = 4
	defaultMaxPollWalkDepth   = 16
	defaultMaxPollWalkEntries = 20000
)

// WatcherOption configures a HybridWatcher instance.
type WatcherOption func(*HybridWatcher)

// WithForcePoll forces stat-based polling even on native filesystems.
func WithForcePoll(force bool) WatcherOption {
	return func(w *HybridWatcher) {
		w.forcePoll = force
	}
}

// WithPollInterval overrides the base polling cadence for DrvFS/9p or forced-poll watches.
func WithPollInterval(d time.Duration) WatcherOption {
	return func(w *HybridWatcher) {
		if d > 0 {
			w.pollInterval = d
		}
	}
}

// WithDebounceWindow overrides the per-slug native event debounce interval.
func WithDebounceWindow(d time.Duration) WatcherOption {
	return func(w *HybridWatcher) {
		if d >= 0 {
			w.debounceWindow = d
		}
	}
}

// WithOnWorkspaceChange registers a callback invoked whenever a watched workspace changes on disk.
func WithOnWorkspaceChange(fn func(slug, root string)) WatcherOption {
	return func(w *HybridWatcher) {
		w.onChange = fn
	}
}

// WithMaxPollBounds overrides maximum recursive directory depth and scanned entry budget.
func WithMaxPollBounds(maxDepth, maxEntries int) WatcherOption {
	return func(w *HybridWatcher) {
		if maxDepth > 0 {
			w.maxPollDepth = maxDepth
		}
		if maxEntries > 0 {
			w.maxPollEntries = maxEntries
		}
	}
}

type watchedEntry struct {
	slug   string
	root   string
	cancel context.CancelFunc
	done   chan struct{}
}

type fileStamp struct {
	modUnixNano int64
	size        int64
}

// HybridWatcher watches multiple registered workspaces using native fsnotify where
// reliable and adaptive stat(mtime+size) polling on DrvFS/9p mounts or when inotify
// watch limits (ENOSPC/EMFILE) are reached.
type HybridWatcher struct {
	broker          *Broker
	forcePoll       bool
	pollInterval    time.Duration
	debounceWindow  time.Duration
	maxPollDepth    int
	maxPollEntries  int
	specCache       *watchSpecCache
	addWatchHook    func(fsw *fsnotify.Watcher, dir string) error
	removeWatchHook func(fsw *fsnotify.Watcher, dir string) error

	mu       sync.Mutex
	closed   bool
	entries  map[string]*watchedEntry
	onChange func(slug, root string)
}

// SetOnWorkspaceChange registers or replaces the callback invoked when a watched workspace changes on disk.
func (w *HybridWatcher) SetOnWorkspaceChange(fn func(slug, root string)) {
	w.mu.Lock()
	w.onChange = fn
	w.mu.Unlock()
}

func (w *HybridWatcher) notifyChange(slug, root string) {
	w.mu.Lock()
	fn := w.onChange
	w.mu.Unlock()
	if fn != nil {
		fn(slug, root)
	}
}

// NewHybridWatcher constructs a HybridWatcher publishing scoped workspace/domain invalidations to broker.
func NewHybridWatcher(broker *Broker, opts ...WatcherOption) (*HybridWatcher, error) {
	if broker == nil {
		return nil, errors.New("realtime broker is required")
	}
	w := &HybridWatcher{
		broker:         broker,
		pollInterval:   defaultPollInterval,
		debounceWindow: defaultDebounceWindow,
		maxPollDepth:   defaultMaxPollWalkDepth,
		maxPollEntries: defaultMaxPollWalkEntries,
		specCache:      newWatchSpecCache(),
		entries:        make(map[string]*watchedEntry),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(w)
		}
	}
	return w, nil
}

// Watch starts watching a registered workspace root under slug.
// Re-watching an existing slug cleanly replaces its previous watch.
func (w *HybridWatcher) Watch(slug, root string) error {
	cleanSlug := strings.TrimSpace(slug)
	if cleanSlug == "" {
		return errors.New("workspace slug is required")
	}
	absRoot, err := filepath.Abs(strings.TrimSpace(root))
	if err != nil {
		return fmt.Errorf("resolve workspace root %q: %w", root, err)
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return fmt.Errorf("stat workspace root %q: %w", absRoot, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("workspace root %q is not a directory", absRoot)
	}

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return errors.New("hybrid watcher is closed")
	}
	prev := w.entries[cleanSlug]
	if prev != nil && prev.root == absRoot {
		w.mu.Unlock()
		return nil
	}
	w.mu.Unlock()

	// Build initial snapshot or attach fsnotify watches OUTSIDE w.mu so disk walks
	// never block Close(), Unwatch(), or other workspaces' callbacks.
	prep := w.prepareEntry(absRoot)

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		if prep.fsw != nil {
			_ = prep.fsw.Close()
		}
		return errors.New("hybrid watcher is closed")
	}
	prev = w.entries[cleanSlug]
	if prev != nil && prev.root == absRoot {
		w.mu.Unlock()
		if prep.fsw != nil {
			_ = prep.fsw.Close()
		}
		return nil
	}
	entry := w.launchPreparedEntry(cleanSlug, absRoot, prep)
	w.entries[cleanSlug] = entry
	w.mu.Unlock()

	if prev != nil {
		stopEntry(prev)
		w.specCache.delete(prev.root)
	}
	return nil
}

type preparedWatchEntry struct {
	fsw         *fsnotify.Watcher
	watched     map[string]struct{}
	initialSnap map[string]fileStamp
}

func (w *HybridWatcher) prepareEntry(absRoot string) preparedWatchEntry {
	if w.forcePoll || isDrvFSOr9p(absRoot) {
		return preparedWatchEntry{initialSnap: w.snapshotWorkspace(absRoot)}
	}
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return preparedWatchEntry{initialSnap: w.snapshotWorkspace(absRoot)}
	}
	watched := make(map[string]struct{})
	if err := w.reconcileWorkspaceWatches(fsw, absRoot, watched); err != nil {
		_ = fsw.Close()
		return preparedWatchEntry{initialSnap: w.snapshotWorkspace(absRoot)}
	}
	return preparedWatchEntry{fsw: fsw, watched: watched}
}

func (w *HybridWatcher) launchPreparedEntry(slug, absRoot string, prep preparedWatchEntry) *watchedEntry {
	ctx, cancel := context.WithCancel(context.Background())
	entry := &watchedEntry{
		slug:   slug,
		root:   absRoot,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	if prep.fsw == nil {
		go w.runPollLoop(ctx, slug, absRoot, prep.initialSnap, entry.done)
		return entry
	}
	go w.runNativeLoop(ctx, prep.fsw, slug, absRoot, prep.watched, entry.done)
	return entry
}

// Unwatch stops watching the workspace identified by slug.
func (w *HybridWatcher) Unwatch(slug string) {
	cleanSlug := strings.TrimSpace(slug)
	w.mu.Lock()
	entry := w.entries[cleanSlug]
	delete(w.entries, cleanSlug)
	w.mu.Unlock()
	if entry != nil {
		stopEntry(entry)
		w.specCache.delete(entry.root)
	}
}

// WatchedSlugs returns all currently watched workspace slugs in sorted order.
func (w *HybridWatcher) WatchedSlugs() []string {
	w.mu.Lock()
	slugs := make([]string, 0, len(w.entries))
	for slug := range w.entries {
		slugs = append(slugs, slug)
	}
	w.mu.Unlock()
	slices.Sort(slugs)
	return slugs
}

// Close stops all active workspace watchers and waits for background goroutines to exit.
func (w *HybridWatcher) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	entries := make([]*watchedEntry, 0, len(w.entries))
	for _, e := range w.entries {
		entries = append(entries, e)
	}
	clear(w.entries)
	w.mu.Unlock()

	for _, e := range entries {
		stopEntry(e)
		w.specCache.delete(e.root)
	}
	return nil
}

func stopEntry(e *watchedEntry) {
	e.cancel()
	<-e.done
}
