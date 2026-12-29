// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestHybridWatcherTilesetAndTypographyDefaultAndCustomPaths(t *testing.T) {
	for _, forcePoll := range []bool{false, true} {
		mode := "native"
		if forcePoll {
			mode = "poll"
		}
		t.Run(mode+"/default_and_custom", func(t *testing.T) {
			wsDir := t.TempDir()
			cfg := `schemaVersion = 1

[project]
id = "ts-ty"
name = "Tileset Typography"
engine = "godot4"

[paths]
palettes = ".gforge/palettes"
exports = "exports/gforge"
references = ".gforge/references"
tilesets = "custom/tilesets"
typography = "custom/typography"
`
			if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte(cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			tsDir := filepath.Join(wsDir, "custom", "tilesets")
			tyDir := filepath.Join(wsDir, "custom", "typography")
			for _, d := range []string{tsDir, tyDir} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}

			broker := NewBroker(WithCoalesceWindow(15 * time.Millisecond))
			defer broker.Close()
			sub, err := broker.Subscribe(TopicTileset, TopicTypography)
			if err != nil {
				t.Fatal(err)
			}

			opts := []WatcherOption{WithDebounceWindow(10 * time.Millisecond)}
			if forcePoll {
				opts = append(opts, WithForcePoll(true), WithPollInterval(25*time.Millisecond))
			}
			watcher, err := NewHybridWatcher(broker, opts...)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = watcher.Close() }()
			if err := watcher.Watch("ts-ty", wsDir); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(filepath.Join(tsDir, "meadow.json"), []byte(`{"id":"meadow"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			waitForTopic(t, sub, TopicTileset, 2*time.Second)

			if err := os.WriteFile(filepath.Join(tyDir, "hud.json"), []byte(`{"id":"hud"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			waitForTopic(t, sub, TopicTypography, 2*time.Second)
		})
	}
}

func TestHybridWatcherReconcilesStaleWatchesOnConfigReload(t *testing.T) {
	wsDir := t.TempDir()
	oldDir := filepath.Join(wsDir, "art", "old-tilesets")
	newDir := filepath.Join(wsDir, "art", "new-tilesets")
	for _, d := range []string{oldDir, newDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cfg1 := `schemaVersion = 1

[project]
id = "reload-ws"
name = "Reload"
engine = "godot4"

[paths]
palettes = ".gforge/palettes"
exports = "exports/gforge"
references = ".gforge/references"
tilesets = "art/old-tilesets"
`
	if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte(cfg1), 0o644); err != nil {
		t.Fatal(err)
	}

	broker := NewBroker(WithCoalesceWindow(15 * time.Millisecond))
	defer broker.Close()
	sub, err := broker.Subscribe(TopicWorkspace, TopicTileset)
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	removed := make([]string, 0)
	added := make([]string, 0)
	watcher, err := NewHybridWatcher(broker, WithDebounceWindow(10*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	watcher.addWatchHook = func(fsw *fsnotify.Watcher, dir string) error {
		mu.Lock()
		added = append(added, filepath.Clean(dir))
		mu.Unlock()
		return fsw.Add(dir)
	}
	watcher.removeWatchHook = func(fsw *fsnotify.Watcher, dir string) error {
		mu.Lock()
		removed = append(removed, filepath.Clean(dir))
		mu.Unlock()
		return fsw.Remove(dir)
	}
	defer func() { _ = watcher.Close() }()

	if err := watcher.Watch("reload-ws", wsDir); err != nil {
		t.Fatal(err)
	}

	// Update gforge.toml to point tilesets at art/new-tilesets -> stale old-tilesets MUST be removed!
	cfg2 := `schemaVersion = 1

[project]
id = "reload-ws"
name = "Reload"
engine = "godot4"

[paths]
palettes = ".gforge/palettes"
exports = "exports/gforge"
references = ".gforge/references"
tilesets = "art/new-tilesets"
`
	if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte(cfg2), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForTopic(t, sub, TopicWorkspace, 2*time.Second)

	absOld, _ := filepath.Abs(oldDir)
	absNew, _ := filepath.Abs(newDir)
	mu.Lock()
	gotRemoved := slices.Contains(removed, filepath.Clean(absOld))
	gotAddedNew := slices.Contains(added, filepath.Clean(absNew))
	mu.Unlock()
	if !gotRemoved {
		t.Fatalf("expected stale dir %s to be removed on gforge.toml reload; removed=%v", absOld, removed)
	}
	if !gotAddedNew {
		t.Fatalf("expected new dir %s to be added on gforge.toml reload; added=%v", absNew, added)
	}

	// Confirm new dir fires TopicTileset events.
	if err := os.WriteFile(filepath.Join(newDir, "t.json"), []byte(`{"id":"t"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForTopic(t, sub, TopicTileset, 2*time.Second)
}

func TestHybridWatcherDirectoryRenameAndPostAttachScan(t *testing.T) {
	wsDir := t.TempDir()
	unitsDir := filepath.Join(wsDir, "game", "assets", "units")
	if err := os.MkdirAll(unitsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `schemaVersion = 2

[project]
id = "rename-ws"
name = "Rename"
engine = "godot4"

[[sources]]
id = "units"
domain = "sprite"
mode = "observe"
kind = "images"
paths = ["game/assets/units"]
globs = ["**/*.png"]
`
	if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	broker := NewBroker(WithCoalesceWindow(15 * time.Millisecond))
	defer broker.Close()
	sub, err := broker.Subscribe(TopicSprite)
	if err != nil {
		t.Fatal(err)
	}

	watcher, err := NewHybridWatcher(broker, WithDebounceWindow(10*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watcher.Close() }()
	if err := watcher.Watch("rename-ws", wsDir); err != nil {
		t.Fatal(err)
	}

	// Stage a directory OUTSIDE the watched subtree with a PNG already inside, then rename it into place.
	staging := filepath.Join(wsDir, "_staging_unit")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "walk.png"), []byte{0x89, 'P', 'N', 'G'}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(staging, filepath.Join(unitsDir, "knight")); err != nil {
		t.Fatal(err)
	}

	// Post-attach scan MUST discover walk.png inside the renamed directory and emit TopicSprite.
	waitForTopic(t, sub, TopicSprite, 2*time.Second)
}

func TestHybridWatcherBoundedPollDepthAndEntries(t *testing.T) {
	wsDir := t.TempDir()
	cfg := `schemaVersion = 2

[project]
id = "bounds-ws"
name = "Bounds"
engine = "godot4"

[[sources]]
id = "units"
domain = "sprite"
mode = "observe"
kind = "images"
paths = ["assets"]
globs = ["**/*.png"]
`
	if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	// Create shallow file (depth 1), mid file (depth 2), and deep file (depth 4 > maxDepth 2).
	shallowFile := filepath.Join(wsDir, "assets", "s0.png")
	deepDir := filepath.Join(wsDir, "assets", "d1", "d2", "d3", "d4")
	if err := os.MkdirAll(deepDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shallowFile, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	deepFile := filepath.Join(deepDir, "too_deep.png")
	if err := os.WriteFile(deepFile, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}

	broker := NewBroker()
	defer broker.Close()
	watcherDepth, err := NewHybridWatcher(broker, WithMaxPollBounds(2, 100))
	if err != nil {
		t.Fatal(err)
	}
	snapDepth := watcherDepth.snapshotWorkspace(wsDir)
	if _, ok := snapDepth[shallowFile]; !ok {
		t.Fatalf("expected shallow file %s in snapshot", shallowFile)
	}
	if _, ok := snapDepth[deepFile]; ok {
		t.Fatalf("expected deep file %s beyond maxDepth=2 to be skipped", deepFile)
	}

	// Verify entry count cap.
	for i := range 20 {
		p := filepath.Join(wsDir, "assets", fmt.Sprintf("f-%02d.png", i))
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	watcherCap, err := NewHybridWatcher(broker, WithMaxPollBounds(16, 5))
	if err != nil {
		t.Fatal(err)
	}
	snapCap := watcherCap.snapshotWorkspace(wsDir)
	if len(snapCap) > 5 {
		t.Fatalf("expected poll snapshot capped at 5 entries, got %d", len(snapCap))
	}
}
