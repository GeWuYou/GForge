// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const defaultPollInterval = 500 * time.Millisecond

// WatcherOption configures a HybridWatcher instance.
type WatcherOption func(*HybridWatcher)

// WithForcePoll forces stat-based polling even on native filesystems.
func WithForcePoll(force bool) WatcherOption {
	return func(w *HybridWatcher) {
		w.forcePoll = force
	}
}

// WithPollInterval overrides the polling cadence for DrvFS/9p or forced-poll watches.
func WithPollInterval(d time.Duration) WatcherOption {
	return func(w *HybridWatcher) {
		if d > 0 {
			w.pollInterval = d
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
// reliable and lightweight stat(mtime+size) polling on DrvFS/9p mounts.
type HybridWatcher struct {
	broker       *Broker
	forcePoll    bool
	pollInterval time.Duration

	mu      sync.Mutex
	closed  bool
	entries map[string]*watchedEntry
}

// NewHybridWatcher constructs a HybridWatcher publishing workspace/palette invalidations to broker.
func NewHybridWatcher(broker *Broker, opts ...WatcherOption) (*HybridWatcher, error) {
	if broker == nil {
		return nil, errors.New("realtime broker is required")
	}
	w := &HybridWatcher{
		broker:       broker,
		pollInterval: defaultPollInterval,
		entries:      make(map[string]*watchedEntry),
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
		initialSnap := snapshotWorkspace(absRoot)
		go w.runPollLoop(ctx, absRoot, initialSnap, entry.done)
		return entry
	}

	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		initialSnap := snapshotWorkspace(absRoot)
		go w.runPollLoop(ctx, absRoot, initialSnap, entry.done)
		return entry
	}
	if err := addWorkspaceWatches(fsw, absRoot); err != nil {
		_ = fsw.Close()
		initialSnap := snapshotWorkspace(absRoot)
		go w.runPollLoop(ctx, absRoot, initialSnap, entry.done)
		return entry
	}
	go w.runNativeLoop(ctx, fsw, absRoot, entry.done)
	return entry
}

func addWorkspaceWatches(fsw *fsnotify.Watcher, root string) error {
	if err := fsw.Add(root); err != nil {
		return err
	}
	spec := resolveWatchSpec(root)
	for _, rel := range spec.watchDirs {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			_ = fsw.Add(dir)
		}
	}
	if spec.vfxDir != "" {
		watchImmediateSubdirs(fsw, filepath.Join(root, filepath.FromSlash(spec.vfxDir)))
	}
	return nil
}

func watchImmediateSubdirs(fsw *fsnotify.Watcher, dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			_ = fsw.Add(filepath.Join(dir, e.Name()))
		}
	}
}

func (w *HybridWatcher) runNativeLoop(ctx context.Context, fsw *fsnotify.Watcher, root string, done chan struct{}) {
	defer close(done)
	defer func() { _ = fsw.Close() }()

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-fsw.Events:
			if !ok {
				return
			}
			w.handleNativeEvent(fsw, root, ev)
		case _, ok := <-fsw.Errors:
			if !ok {
				return
			}
		}
	}
}

func (w *HybridWatcher) handleNativeEvent(fsw *fsnotify.Watcher, root string, ev fsnotify.Event) {
	if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
		return
	}
	if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Rename) != 0 && isWorkspaceConfigPath(root, ev.Name) {
		_ = addWorkspaceWatches(fsw, root)
	}
	if ev.Op&fsnotify.Create != 0 {
		maybeWatchSubdir(fsw, root, ev.Name)
	}
	if topic, ok := classifyWorkspacePath(root, ev.Name); ok {
		w.broker.Publish(topic)
	}
}

func isWorkspaceConfigPath(root, changedPath string) bool {
	rel, err := filepath.Rel(root, changedPath)
	if err != nil {
		return false
	}
	return filepath.ToSlash(filepath.Clean(rel)) == "gforge.toml"
}

func maybeWatchSubdir(fsw *fsnotify.Watcher, root, changedPath string) {
	rel, err := filepath.Rel(root, changedPath)
	if err != nil {
		return
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	spec := resolveWatchSpec(root)
	if !spec.hasWatchDir(rel) {
		return
	}
	if info, err := os.Stat(changedPath); err == nil && info.IsDir() {
		_ = addWorkspaceWatches(fsw, root)
	}
}

func (w *HybridWatcher) runPollLoop(ctx context.Context, root string, prev map[string]fileStamp, done chan struct{}) {
	defer close(done)

	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			curr := snapshotWorkspace(root)
			if topics := diffSnapshots(root, prev, curr); len(topics) > 0 {
				w.broker.Publish(topics...)
			}
			prev = curr
		}
	}
}

func snapshotWorkspace(root string) map[string]fileStamp {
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
	spec := resolveWatchSpec(root)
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
		scanMatchingDirWithSubdirs(filepath.Join(root, filepath.FromSlash(spec.vfxDir)), recordFile, ".json", ".png")
	}
	if spec.trailersDir != "" {
		scanMatchingDir(filepath.Join(root, filepath.FromSlash(spec.trailersDir)), recordFile, ".json")
	}
	return snap
}

func scanMatchingDirWithSubdirs(dir string, record func(string), suffixes ...string) {
	scanMatchingDir(dir, record, suffixes...)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			scanMatchingDir(filepath.Join(dir, e.Name()), record, suffixes...)
		}
	}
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

func diffSnapshots(root string, prev, curr map[string]fileStamp) []Topic {
	changed := make(map[Topic]bool)
	mark := func(p string) {
		if topic, ok := classifyWorkspacePath(root, p); ok {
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

func classifyWorkspacePath(root, targetPath string) (Topic, bool) {
	rel, err := filepath.Rel(root, targetPath)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	return resolveWatchSpec(root).classifyRelPath(rel)
}

// isDrvFSOr9p detects WSL DrvFS (/mnt/<drive>/...) and 9p mounts on Linux where
// inotify events from the host OS are not reliably delivered.
func isDrvFSOr9p(absRoot string) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if isWSLDriveMountPath(absRoot) {
		return true
	}
	return isMountedAs9pOrDrvFS(absRoot, "/proc/self/mounts")
}

func isWSLDriveMountPath(p string) bool {
	cleaned := filepath.ToSlash(filepath.Clean(p))
	if !strings.HasPrefix(cleaned, "/mnt/") || len(cleaned) < 6 {
		return false
	}
	drive := cleaned[5]
	isLetter := (drive >= 'a' && drive <= 'z') || (drive >= 'A' && drive <= 'Z')
	if !isLetter {
		return false
	}
	return len(cleaned) == 6 || cleaned[6] == '/'
}

func isMountedAs9pOrDrvFS(absRoot, mountsFile string) bool {
	raw, err := os.ReadFile(mountsFile) //nolint:gosec // G304: reads Linux /proc/self/mounts
	if err != nil {
		return false
	}
	cleanedRoot := filepath.Clean(absRoot)
	bestLen := -1
	bestFS := ""
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		mountPoint := filepath.Clean(fields[1])
		fsType := strings.ToLower(fields[2])
		if !pathWithinMount(cleanedRoot, mountPoint) {
			continue
		}
		if len(mountPoint) > bestLen {
			bestLen = len(mountPoint)
			bestFS = fsType
		}
	}
	return bestFS == "9p" || bestFS == "drvfs"
}

func pathWithinMount(target, mountPoint string) bool {
	if mountPoint == "/" {
		return strings.HasPrefix(target, "/")
	}
	return target == mountPoint || strings.HasPrefix(target, mountPoint+"/")
}
