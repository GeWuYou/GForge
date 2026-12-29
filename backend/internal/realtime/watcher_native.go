// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fsnotify/fsnotify"
)

func (w *HybridWatcher) addWatchDir(fsw *fsnotify.Watcher, dir string) error {
	if w.addWatchHook != nil {
		return w.addWatchHook(fsw, dir)
	}
	return fsw.Add(dir)
}

func (w *HybridWatcher) removeWatchDir(fsw *fsnotify.Watcher, dir string) error {
	if w.removeWatchHook != nil {
		return w.removeWatchHook(fsw, dir)
	}
	return fsw.Remove(dir)
}

func (w *HybridWatcher) reconcileWorkspaceWatches(fsw *fsnotify.Watcher, root string, watched map[string]struct{}) error {
	desired := w.collectDesiredWatchDirs(root)
	for dir := range watched {
		if _, keep := desired[dir]; !keep {
			_ = w.removeWatchDir(fsw, dir)
			delete(watched, dir)
		}
	}
	ordered := make([]string, 0, len(desired))
	for dir := range desired {
		if _, already := watched[dir]; !already {
			ordered = append(ordered, dir)
		}
	}
	slices.Sort(ordered)
	for _, dir := range ordered {
		if err := w.addWatchDir(fsw, dir); err != nil {
			if dir == root || isWatchLimitError(err) {
				return err
			}
			continue
		}
		watched[dir] = struct{}{}
	}
	return nil
}

func (w *HybridWatcher) collectDesiredWatchDirs(root string) map[string]struct{} {
	desired := map[string]struct{}{filepath.Clean(root): {}}
	spec := w.specCache.get(root)
	for _, rel := range spec.watchDirs {
		dir := filepath.Clean(filepath.Join(root, filepath.FromSlash(rel)))
		if isExistingDir(dir) {
			desired[dir] = struct{}{}
		}
	}
	entries := len(desired)
	for _, rel := range spec.recursiveDirs {
		if entries >= w.pollEntriesLimit() {
			break
		}
		dir := filepath.Clean(filepath.Join(root, filepath.FromSlash(rel)))
		w.collectRecursiveDirs(dir, desired, &entries)
	}
	return desired
}

func (w *HybridWatcher) collectRecursiveDirs(dir string, desired map[string]struct{}, entries *int) {
	if !isExistingDir(dir) {
		return
	}
	maxDepth := w.pollDepthLimit()
	maxEntries := w.pollEntriesLimit()
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // best-effort recursive watch skips transient/unreadable subdirs
		}
		if !d.IsDir() {
			return nil
		}
		if p != dir && (isIgnoredWatchDirName(d.Name()) || relPathDepth(dir, p) > maxDepth) {
			return filepath.SkipDir
		}
		if *entries >= maxEntries {
			return fs.SkipAll
		}
		clean := filepath.Clean(p)
		if _, exists := desired[clean]; !exists {
			desired[clean] = struct{}{}
			*entries++
		}
		return nil
	})
}

func (w *HybridWatcher) runNativeLoop(ctx context.Context, fsw *fsnotify.Watcher, slug, root string, watched map[string]struct{}, done chan struct{}) {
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
			if fallback := w.handleNativeEvent(fsw, root, ev, watched, debouncer); fallback {
				debouncer.flushAndStop()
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
				debouncer.flushAndStop()
				_ = fsw.Close()
				initialSnap := w.snapshotWorkspace(root)
				w.runPollLoop(ctx, slug, root, initialSnap, done)
				return
			}
		}
	}
}

func (w *HybridWatcher) handleNativeEvent(
	fsw *fsnotify.Watcher,
	root string,
	ev fsnotify.Event,
	watched map[string]struct{},
	debouncer *slugDebouncer,
) bool {
	if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
		return false
	}
	if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Rename) != 0 && isWorkspaceConfigPath(root, ev.Name) {
		w.specCache.delete(root)
		if err := w.reconcileWorkspaceWatches(fsw, root, watched); isWatchLimitError(err) {
			return true
		}
	}
	if ev.Op&(fsnotify.Create|fsnotify.Rename) != 0 {
		if err := w.maybeWatchSubdir(fsw, root, ev.Name, watched, debouncer); isWatchLimitError(err) {
			return true
		}
	}
	if ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 && !isExistingDir(ev.Name) {
		w.pruneWatchedSubtree(fsw, ev.Name, watched)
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

func (w *HybridWatcher) maybeWatchSubdir(
	fsw *fsnotify.Watcher,
	root, changedPath string,
	watched map[string]struct{},
	debouncer *slugDebouncer,
) error {
	rel, ok := workspaceRelSlash(root, changedPath)
	if !ok {
		return nil
	}
	spec := w.specCache.get(root)
	if !spec.hasWatchDir(rel) || !isExistingDir(changedPath) {
		return nil
	}
	toWatch := w.collectSubdirTargets(root, changedPath, rel, spec)
	ordered := make([]string, 0, len(toWatch))
	for dir := range toWatch {
		ordered = append(ordered, dir)
	}
	slices.Sort(ordered)
	for _, dir := range ordered {
		if _, exists := watched[dir]; exists {
			continue
		}
		if err := w.addWatchDir(fsw, dir); err != nil {
			if isWatchLimitError(err) {
				return err
			}
			continue
		}
		watched[dir] = struct{}{}
	}
	w.postAttachScanSubdir(root, changedPath, spec, debouncer)
	return nil
}

func (w *HybridWatcher) collectSubdirTargets(root, changedPath, rel string, spec watchSpec) map[string]struct{} {
	toWatch := make(map[string]struct{})
	if spec.isRecursiveDir(rel) {
		entries := 0
		w.collectRecursiveDirs(changedPath, toWatch, &entries)
		return toWatch
	}
	toWatch[filepath.Clean(changedPath)] = struct{}{}
	for _, wdir := range spec.watchDirs {
		if isUnderDir(wdir, rel) {
			full := filepath.Clean(filepath.Join(root, filepath.FromSlash(wdir)))
			if isExistingDir(full) {
				toWatch[full] = struct{}{}
			}
		}
	}
	entries := len(toWatch)
	for _, rdir := range spec.recursiveDirs {
		if isUnderDir(rdir, rel) {
			full := filepath.Clean(filepath.Join(root, filepath.FromSlash(rdir)))
			w.collectRecursiveDirs(full, toWatch, &entries)
		}
	}
	return toWatch
}

func (w *HybridWatcher) postAttachScanSubdir(root, dir string, spec watchSpec, debouncer *slugDebouncer) {
	maxDepth := w.pollDepthLimit()
	maxEntries := w.pollEntriesLimit()
	scanned := 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // best-effort post-attach scan skips transient paths
		}
		if d.IsDir() {
			if p != dir && (isIgnoredWatchDirName(d.Name()) || relPathDepth(dir, p) > maxDepth) {
				return filepath.SkipDir
			}
			return nil
		}
		scanned++
		if scanned > maxEntries {
			return fs.SkipAll
		}
		if rel, ok := workspaceRelSlash(root, p); ok {
			if topic, matched := spec.classifyRelPath(rel); matched {
				debouncer.push(topic, true)
			}
		}
		return nil
	})
}

func (w *HybridWatcher) pruneWatchedSubtree(fsw *fsnotify.Watcher, target string, watched map[string]struct{}) {
	clean := filepath.Clean(target)
	prefix := clean + string(filepath.Separator)
	for dir := range watched {
		if dir == clean || strings.HasPrefix(dir, prefix) {
			_ = w.removeWatchDir(fsw, dir)
			delete(watched, dir)
		}
	}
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
