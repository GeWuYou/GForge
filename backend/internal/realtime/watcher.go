// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	defaultPollInterval    = 500 * time.Millisecond
	defaultDebounceWindow  = 30 * time.Millisecond
	maxAdaptivePollFactor  = 4
	maxAdaptivePollCap     = 4 * time.Second
	adaptiveIdleBackoffMin = 4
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
	broker         *Broker
	forcePoll      bool
	pollInterval   time.Duration
	debounceWindow time.Duration
	specCache      *watchSpecCache
	addWatchHook   func(fsw *fsnotify.Watcher, dir string) error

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
	if prev != nil {
		delete(w.entries, cleanSlug)
	}
	entry := w.startEntryLocked(cleanSlug, absRoot)
	w.entries[cleanSlug] = entry
	w.mu.Unlock()

	if prev != nil {
		stopEntry(prev)
		w.specCache.delete(prev.root)
	}
	return nil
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

func (w *HybridWatcher) startEntryLocked(slug, absRoot string) *watchedEntry {
	ctx, cancel := context.WithCancel(context.Background())
	entry := &watchedEntry{
		slug:   slug,
		root:   absRoot,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	if w.forcePoll || isDrvFSOr9p(absRoot) {
		initialSnap := w.snapshotWorkspace(absRoot)
		go w.runPollLoop(ctx, slug, absRoot, initialSnap, entry.done)
		return entry
	}

	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		initialSnap := w.snapshotWorkspace(absRoot)
		go w.runPollLoop(ctx, slug, absRoot, initialSnap, entry.done)
		return entry
	}
	if err := w.addWorkspaceWatches(fsw, absRoot); err != nil {
		_ = fsw.Close()
		initialSnap := w.snapshotWorkspace(absRoot)
		go w.runPollLoop(ctx, slug, absRoot, initialSnap, entry.done)
		return entry
	}
	go w.runNativeLoop(ctx, fsw, slug, absRoot, entry.done)
	return entry
}

func (w *HybridWatcher) addWatchDir(fsw *fsnotify.Watcher, dir string) error {
	if w.addWatchHook != nil {
		return w.addWatchHook(fsw, dir)
	}
	return fsw.Add(dir)
}

func (w *HybridWatcher) addWorkspaceWatches(fsw *fsnotify.Watcher, root string) error {
	if err := w.addWatchDir(fsw, root); err != nil {
		return err
	}
	spec := w.specCache.get(root)
	for _, rel := range spec.watchDirs {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			if addErr := w.addWatchDir(fsw, dir); isWatchLimitError(addErr) {
				return addErr
			}
		}
	}
	for _, rel := range spec.recursiveDirs {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if err := w.watchRecursiveSubdirs(fsw, dir); isWatchLimitError(err) {
			return err
		}
	}
	return nil
}

func (w *HybridWatcher) watchRecursiveSubdirs(fsw *fsnotify.Watcher, dir string) error {
	if !isExistingDir(dir) {
		return nil
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // best-effort recursive watch skips transient/unreadable subdirs
		}
		if !d.IsDir() {
			return nil
		}
		if p != dir && isIgnoredWatchDirName(d.Name()) {
			return filepath.SkipDir
		}
		if addErr := w.addWatchDir(fsw, p); isWatchLimitError(addErr) {
			return addErr
		}
		return nil
	})
}

func (w *HybridWatcher) runNativeLoop(ctx context.Context, fsw *fsnotify.Watcher, slug, root string, done chan struct{}) {
	debouncer := newSlugDebouncer(w.debounceWindow, func(topics []Topic) {
		w.notifyChange(slug, root)
		w.publishWorkspaceTopics(slug, topics)
	})

	for {
		select {
		case <-ctx.Done():
			debouncer.stop()
			_ = fsw.Close()
			close(done)
			return
		case ev, ok := <-fsw.Events:
			if !ok {
				debouncer.stop()
				_ = fsw.Close()
				close(done)
				return
			}
			if fallback := w.handleNativeEvent(fsw, root, ev, debouncer); fallback {
				debouncer.stop()
				_ = fsw.Close()
				initialSnap := w.snapshotWorkspace(root)
				w.runPollLoop(ctx, slug, root, initialSnap, done)
				return
			}
		case watchErr, ok := <-fsw.Errors:
			if !ok {
				debouncer.stop()
				_ = fsw.Close()
				close(done)
				return
			}
			if isWatchLimitError(watchErr) {
				debouncer.stop()
				_ = fsw.Close()
				initialSnap := w.snapshotWorkspace(root)
				w.runPollLoop(ctx, slug, root, initialSnap, done)
				return
			}
		}
	}
}

func (w *HybridWatcher) handleNativeEvent(fsw *fsnotify.Watcher, root string, ev fsnotify.Event, debouncer *slugDebouncer) bool {
	if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
		return false
	}
	if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Rename) != 0 && isWorkspaceConfigPath(root, ev.Name) {
		if err := w.addWorkspaceWatches(fsw, root); isWatchLimitError(err) {
			return true
		}
	}
	if ev.Op&fsnotify.Create != 0 {
		if err := w.maybeWatchSubdir(fsw, root, ev.Name); isWatchLimitError(err) {
			return true
		}
	}
	topic, ok := w.classifyWorkspacePath(root, ev.Name)
	debouncer.push(topic, ok)
	return false
}

func isWorkspaceConfigPath(root, changedPath string) bool {
	rel, err := filepath.Rel(root, changedPath)
	if err != nil {
		return false
	}
	return filepath.ToSlash(filepath.Clean(rel)) == "gforge.toml"
}

func (w *HybridWatcher) maybeWatchSubdir(fsw *fsnotify.Watcher, root, changedPath string) error {
	rel, ok := workspaceRelSlash(root, changedPath)
	if !ok {
		return nil
	}
	spec := w.specCache.get(root)
	if !spec.hasWatchDir(rel) || !isExistingDir(changedPath) {
		return nil
	}
	return w.watchRecursiveSubdirs(fsw, changedPath)
}

func isExistingDir(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

func workspaceRelSlash(root, target string) (string, bool) {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", false
	}
	return filepath.ToSlash(filepath.Clean(rel)), true
}
