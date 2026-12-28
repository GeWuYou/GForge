// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestHybridWatcherNativeDetectsWorkspaceAndPaletteChanges(t *testing.T) {
	wsDir := t.TempDir()
	palDir := filepath.Join(wsDir, "art", "palettes")
	fbDir := filepath.Join(wsDir, ".local", "gforge", "feedback")
	if err := os.MkdirAll(palDir, 0o755); err != nil {
		t.Fatalf("mkdir palettes: %v", err)
	}
	if err := os.MkdirAll(fbDir, 0o755); err != nil {
		t.Fatalf("mkdir feedback: %v", err)
	}

	broker := NewBroker(WithCoalesceWindow(20 * time.Millisecond))
	defer broker.Close()
	sub, err := broker.Subscribe(TopicWorkspace, TopicPalette)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}

	watcher, err := NewHybridWatcher(broker)
	if err != nil {
		t.Fatalf("NewHybridWatcher failed: %v", err)
	}
	defer func() { _ = watcher.Close() }()

	if err := watcher.Watch("demo", wsDir); err != nil {
		t.Fatalf("Watch failed: %v", err)
	}
	if slugs := watcher.WatchedSlugs(); !slices.Equal(slugs, []string{"demo"}) {
		t.Fatalf("WatchedSlugs = %v, want [demo]", slugs)
	}

	// Write gforge.toml -> expect TopicWorkspace.
	if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte("name = \"demo\"\n"), 0o644); err != nil {
		t.Fatalf("write gforge.toml: %v", err)
	}
	waitForTopic(t, sub, TopicWorkspace, 2*time.Second)

	// Write palette JSON -> expect TopicPalette.
	if err := os.WriteFile(filepath.Join(palDir, "forest.json"), []byte(`{"id":"forest"}`), 0o644); err != nil {
		t.Fatalf("write palette: %v", err)
	}
	waitForTopic(t, sub, TopicPalette, 2*time.Second)

	// Write feedback JSON -> expect TopicPalette.
	if err := os.WriteFile(filepath.Join(fbDir, "forest.json"), []byte(`{"status":"approved"}`), 0o644); err != nil {
		t.Fatalf("write feedback: %v", err)
	}
	waitForTopic(t, sub, TopicPalette, 2*time.Second)

	watcher.Unwatch("demo")
	if slugs := watcher.WatchedSlugs(); len(slugs) != 0 {
		t.Fatalf("WatchedSlugs after Unwatch = %v, want empty", slugs)
	}
}

func TestHybridWatcherPollModeDetectsCreateModifyDelete(t *testing.T) {
	wsDir := t.TempDir()
	palDir := filepath.Join(wsDir, "art", "palettes")
	if err := os.MkdirAll(palDir, 0o755); err != nil {
		t.Fatalf("mkdir palettes: %v", err)
	}

	broker := NewBroker(WithCoalesceWindow(10 * time.Millisecond))
	defer broker.Close()
	sub, err := broker.Subscribe(TopicWorkspace, TopicPalette)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}

	watcher, err := NewHybridWatcher(broker, WithForcePoll(true), WithPollInterval(25*time.Millisecond))
	if err != nil {
		t.Fatalf("NewHybridWatcher(poll) failed: %v", err)
	}
	defer func() { _ = watcher.Close() }()

	if err := watcher.Watch("poll-ws", wsDir); err != nil {
		t.Fatalf("Watch failed: %v", err)
	}

	// Create palette JSON.
	palFile := filepath.Join(palDir, "desert.json")
	if err := os.WriteFile(palFile, []byte(`{"id":"desert"}`), 0o644); err != nil {
		t.Fatalf("write desert.json: %v", err)
	}
	waitForTopic(t, sub, TopicPalette, 2*time.Second)

	// Modify palette JSON (size + mtime change).
	if err := os.WriteFile(palFile, []byte(`{"id":"desert","name":"Desert Dunes"}`), 0o644); err != nil {
		t.Fatalf("modify desert.json: %v", err)
	}
	waitForTopic(t, sub, TopicPalette, 2*time.Second)

	// Delete palette JSON.
	if err := os.Remove(palFile); err != nil {
		t.Fatalf("remove desert.json: %v", err)
	}
	waitForTopic(t, sub, TopicPalette, 2*time.Second)

	// Create gforge.toml.
	if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte("schema_version = 1\n"), 0o644); err != nil {
		t.Fatalf("write gforge.toml: %v", err)
	}
	waitForTopic(t, sub, TopicWorkspace, 2*time.Second)
}

func TestDrvFSAndMountDetection(t *testing.T) {
	if !isWSLDriveMountPath("/mnt/c/Users/dev/game") {
		t.Fatal("expected /mnt/c/... to be detected as WSL drive mount")
	}
	if !isWSLDriveMountPath("/mnt/d") {
		t.Fatal("expected /mnt/d to be detected as WSL drive mount")
	}
	if isWSLDriveMountPath("/mnt/storage/game") {
		t.Fatal("expected /mnt/storage/... NOT to be treated as single-letter WSL drive mount")
	}

	mountsFile := filepath.Join(t.TempDir(), "mounts")
	content := "rootfs / ext4 rw 0 0\nC:\\134 /win/c 9p rw 0 0\n"
	if err := os.WriteFile(mountsFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write mounts fixture: %v", err)
	}
	if !isMountedAs9pOrDrvFS("/win/c/projects/gforge", mountsFile) {
		t.Fatal("expected /win/c/projects/gforge to match 9p mount")
	}
	if isMountedAs9pOrDrvFS("/home/dev/gforge", mountsFile) {
		t.Fatal("expected /home/dev/gforge to match ext4 root, not 9p")
	}
}

func TestHybridWatcherGForgeTOMLDefaultAndCustomPalettes(t *testing.T) {
	for _, forcePoll := range []bool{false, true} {
		mode := "native"
		if forcePoll {
			mode = "poll"
		}
		t.Run(mode+"/default_dot_gforge_palettes", func(t *testing.T) {
			wsDir := t.TempDir()
			gforgeTOML := `schemaVersion = 1

[project]
id = "demo"
name = "Demo"
engine = "godot4"

[paths]
palettes = ".gforge/palettes"
exports = "exports/gforge"
references = ".gforge/references"
sprites = "art/sprites"
`
			if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte(gforgeTOML), 0o644); err != nil {
				t.Fatalf("write gforge.toml: %v", err)
			}
			palDir := filepath.Join(wsDir, ".gforge", "palettes")
			if err := os.MkdirAll(palDir, 0o755); err != nil {
				t.Fatalf("mkdir .gforge/palettes: %v", err)
			}
			uiDir := filepath.Join(wsDir, ".gforge", "ui-chrome")
			if err := os.MkdirAll(uiDir, 0o755); err != nil {
				t.Fatalf("mkdir .gforge/ui-chrome: %v", err)
			}
			spritesDir := filepath.Join(wsDir, "art", "sprites")
			if err := os.MkdirAll(spritesDir, 0o755); err != nil {
				t.Fatalf("mkdir art/sprites: %v", err)
			}
			audioDir := filepath.Join(wsDir, ".gforge", "audio")
			portraitsDir := filepath.Join(wsDir, ".gforge", "portraits")
			vfxDir := filepath.Join(wsDir, ".gforge", "vfx")
			trailersDir := filepath.Join(wsDir, ".gforge", "trailers")
			for _, d := range []string{audioDir, portraitsDir, vfxDir, trailersDir} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatalf("mkdir %s: %v", d, err)
				}
			}

			broker := NewBroker(WithCoalesceWindow(15 * time.Millisecond))
			defer broker.Close()
			sub, err := broker.Subscribe(
				TopicWorkspace, TopicPalette, TopicUIChrome, TopicSprite,
				TopicAudio, TopicPortrait, TopicMediaQA,
			)
			if err != nil {
				t.Fatalf("Subscribe failed: %v", err)
			}

			opts := []WatcherOption{}
			if forcePoll {
				opts = append(opts, WithForcePoll(true), WithPollInterval(25*time.Millisecond))
			}
			watcher, err := NewHybridWatcher(broker, opts...)
			if err != nil {
				t.Fatalf("NewHybridWatcher failed: %v", err)
			}
			defer func() { _ = watcher.Close() }()

			if err := watcher.Watch("demo", wsDir); err != nil {
				t.Fatalf("Watch failed: %v", err)
			}

			if err := os.WriteFile(filepath.Join(palDir, "demo.json"), []byte(`{"id":"demo"}`), 0o644); err != nil {
				t.Fatalf("write demo.json: %v", err)
			}
			waitForTopic(t, sub, TopicPalette, 2*time.Second)

			if err := os.WriteFile(filepath.Join(palDir, "demo.feedback.json"), []byte(`{"status":"approved"}`), 0o644); err != nil {
				t.Fatalf("write demo.feedback.json: %v", err)
			}
			waitForTopic(t, sub, TopicPalette, 2*time.Second)

			if err := os.WriteFile(filepath.Join(uiDir, "hud.json"), []byte(`{"id":"hud"}`), 0o644); err != nil {
				t.Fatalf("write hud.json: %v", err)
			}
			waitForTopic(t, sub, TopicUIChrome, 2*time.Second)

			if err := os.WriteFile(filepath.Join(spritesDir, "hero.sheet.json"), []byte(`{"cols":1}`), 0o644); err != nil {
				t.Fatalf("write sprite json: %v", err)
			}
			waitForTopic(t, sub, TopicSprite, 2*time.Second)

			if err := os.WriteFile(filepath.Join(spritesDir, "hero.png"), []byte{0x89, 0x50, 0x4E, 0x47}, 0o644); err != nil {
				t.Fatalf("write sprite png: %v", err)
			}
			waitForTopic(t, sub, TopicSprite, 2*time.Second)

			if err := os.WriteFile(filepath.Join(audioDir, "sfx.json"), []byte(`{"id":"sfx"}`), 0o644); err != nil {
				t.Fatalf("write audio json: %v", err)
			}
			waitForTopic(t, sub, TopicAudio, 2*time.Second)

			if err := os.WriteFile(filepath.Join(portraitsDir, "hero.json"), []byte(`{"id":"hero"}`), 0o644); err != nil {
				t.Fatalf("write portrait json: %v", err)
			}
			waitForTopic(t, sub, TopicPortrait, 2*time.Second)

			if err := os.WriteFile(filepath.Join(vfxDir, "fx.json"), []byte(`{"id":"fx"}`), 0o644); err != nil {
				t.Fatalf("write vfx json: %v", err)
			}
			waitForTopic(t, sub, TopicMediaQA, 2*time.Second)

			if err := os.WriteFile(filepath.Join(trailersDir, "launch.json"), []byte(`{"id":"launch"}`), 0o644); err != nil {
				t.Fatalf("write trailer json: %v", err)
			}
			waitForTopic(t, sub, TopicMediaQA, 2*time.Second)
		})

		t.Run(mode+"/custom_paths_palettes", func(t *testing.T) {
			wsDir := t.TempDir()
			gforgeTOML := `schemaVersion = 1

[project]
id = "custom"
name = "Custom"
engine = "generic"

[paths]
palettes = "data/color-themes"
exports = "exports"
references = "refs"
`
			if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte(gforgeTOML), 0o644); err != nil {
				t.Fatalf("write gforge.toml: %v", err)
			}
			customPalDir := filepath.Join(wsDir, "data", "color-themes")
			if err := os.MkdirAll(customPalDir, 0o755); err != nil {
				t.Fatalf("mkdir custom palettes: %v", err)
			}

			broker := NewBroker(WithCoalesceWindow(15 * time.Millisecond))
			defer broker.Close()
			sub, err := broker.Subscribe(TopicWorkspace, TopicPalette)
			if err != nil {
				t.Fatalf("Subscribe failed: %v", err)
			}

			opts := []WatcherOption{}
			if forcePoll {
				opts = append(opts, WithForcePoll(true), WithPollInterval(25*time.Millisecond))
			}
			watcher, err := NewHybridWatcher(broker, opts...)
			if err != nil {
				t.Fatalf("NewHybridWatcher failed: %v", err)
			}
			defer func() { _ = watcher.Close() }()

			if err := watcher.Watch("custom", wsDir); err != nil {
				t.Fatalf("Watch failed: %v", err)
			}

			if err := os.WriteFile(filepath.Join(customPalDir, "cavern.json"), []byte(`{"id":"cavern"}`), 0o644); err != nil {
				t.Fatalf("write cavern.json: %v", err)
			}
			waitForTopic(t, sub, TopicPalette, 2*time.Second)

			if err := os.WriteFile(filepath.Join(customPalDir, "cavern.feedback.json"), []byte(`{"status":"revise"}`), 0o644); err != nil {
				t.Fatalf("write cavern.feedback.json: %v", err)
			}
			waitForTopic(t, sub, TopicPalette, 2*time.Second)
		})
	}
}

func TestHybridWatcherOnWorkspaceChangeCallback(t *testing.T) {
	for _, forcePoll := range []bool{false, true} {
		mode := "native"
		if forcePoll {
			mode = "poll"
		}
		t.Run(mode, func(t *testing.T) {
			wsDir := t.TempDir()
			broker := NewBroker(WithCoalesceWindow(15 * time.Millisecond))
			defer broker.Close()

			changedCh := make(chan string, 4)
			opts := []WatcherOption{
				WithOnWorkspaceChange(func(slug, root string) {
					select {
					case changedCh <- slug + "|" + root:
					default:
					}
				}),
			}
			if forcePoll {
				opts = append(opts, WithForcePoll(true), WithPollInterval(25*time.Millisecond))
			}
			watcher, err := NewHybridWatcher(broker, opts...)
			if err != nil {
				t.Fatalf("NewHybridWatcher failed: %v", err)
			}
			defer func() { _ = watcher.Close() }()

			if err := watcher.Watch("cb-ws", wsDir); err != nil {
				t.Fatalf("Watch failed: %v", err)
			}
			if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte("schemaVersion = 2\n"), 0o644); err != nil {
				t.Fatalf("write gforge.toml: %v", err)
			}
			select {
			case got := <-changedCh:
				absDir, _ := filepath.Abs(wsDir)
				want := "cb-ws|" + absDir
				if got != want {
					t.Fatalf("onChange got %q, want %q", got, want)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("timed out waiting for onChange callback (%s)", mode)
			}
		})
	}
}

func waitForTopic(t *testing.T, sub *Subscriber, want Topic, timeout time.Duration) {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case batch, ok := <-sub.Events():
			if !ok {
				t.Fatalf("subscriber closed while waiting for topic %q", want)
			}
			if slices.Contains(batch, want) {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for topic %q", want)
		}
	}
}
