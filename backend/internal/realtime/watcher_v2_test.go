// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestHybridWatcherV2SourcesRecursiveScopedAndENOSPCFallback(t *testing.T) {
	wsDir := t.TempDir()
	nestedDir := filepath.Join(wsDir, "game", "assets", "units", "hero")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	v2Config := `schemaVersion = 2

[project]
id = "v2-watch"
name = "V2 Watch"
engine = "godot4"

[[sources]]
id = "units"
domain = "sprite"
mode = "observe"
kind = "images"
paths = ["game/assets/units"]
globs = ["**/*.png"]
`
	if err := os.WriteFile(filepath.Join(wsDir, "gforge.toml"), []byte(v2Config), 0o644); err != nil {
		t.Fatalf("write gforge.toml: %v", err)
	}

	broker := NewBroker(WithCoalesceWindow(15 * time.Millisecond))
	defer broker.Close()
	sub, err := broker.Subscribe(TopicSprite, TopicWorkspace)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	// Simulate inotify watch limit exhaustion (ENOSPC) so watcher falls back to polling automatically.
	watcher, err := NewHybridWatcher(broker, WithPollInterval(25*time.Millisecond), WithDebounceWindow(10*time.Millisecond))
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	watcher.addWatchHook = func(_ *fsnotify.Watcher, _ string) error {
		return syscall.ENOSPC
	}
	defer func() { _ = watcher.Close() }()

	if err := watcher.Watch("v2-watch", wsDir); err != nil {
		t.Fatalf("watch: %v", err)
	}

	// Write a deeply nested sprite under [[sources]] path and verify scoped SSE invalidation.
	if err := os.WriteFile(filepath.Join(nestedDir, "idle.png"), []byte{0x89, 0x50, 0x4E, 0x47}, 0o644); err != nil {
		t.Fatalf("write nested png: %v", err)
	}

	deadline := time.After(3 * time.Second)
	for {
		select {
		case batch, ok := <-sub.Batches():
			if !ok {
				t.Fatal("batch channel closed")
			}
			if slices.Contains(batch.Topics, TopicSprite) {
				if len(batch.Scopes) == 0 || batch.Scopes[0].WorkspaceSlug != "v2-watch" || batch.Scopes[0].Domain != "sprite" {
					t.Fatalf("expected scoped batch for v2-watch/sprite, got %+v", batch.Scopes)
				}
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for v2 [[sources]] ENOSPC fallback scoped TopicSprite")
		}
	}
}

func TestBrokerScopedSortingAndTopicJob(t *testing.T) {
	b := NewBroker(WithCoalesceWindow(30 * time.Millisecond))
	defer b.Close()

	sub, err := b.Subscribe(AllTopics()...)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if !slices.Contains(AllTopics(), TopicJob) {
		t.Fatal("expected TopicJob in AllTopics()")
	}

	b.PublishScoped(ScopedScope{WorkspaceSlug: "z-ws", Domain: "sprite", TargetID: "b"}, TopicSprite)
	b.PublishScoped(ScopedScope{WorkspaceSlug: "a-ws", Domain: "job", TargetID: "job-1"}, TopicJob)

	select {
	case batch := <-sub.Batches():
		if !slices.Equal(batch.Topics, []Topic{TopicJob, TopicSprite}) {
			t.Fatalf("topics = %v, want [job sprite]", batch.Topics)
		}
		if len(batch.Scopes) != 2 || batch.Scopes[0].WorkspaceSlug != "a-ws" || batch.Scopes[1].WorkspaceSlug != "z-ws" {
			t.Fatalf("scopes not deterministically sorted: %+v", batch.Scopes)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for coalesced scoped batch")
	}
}

func TestAdaptivePollIntervalBackoff(t *testing.T) {
	base := 100 * time.Millisecond
	cur := base
	// Before threshold, interval stays at base.
	if next := nextAdaptivePollInterval(base, cur, 2, 5*time.Millisecond); next != base {
		t.Fatalf("got %s, want %s", next, base)
	}
	// After idle threshold, interval doubles up to 4x.
	cur = nextAdaptivePollInterval(base, cur, adaptiveIdleBackoffMin, 5*time.Millisecond)
	if cur != 200*time.Millisecond {
		t.Fatalf("after idle backoff got %s, want 200ms", cur)
	}
	cur = nextAdaptivePollInterval(base, cur, adaptiveIdleBackoffMin+1, 5*time.Millisecond)
	if cur != 400*time.Millisecond {
		t.Fatalf("second backoff got %s, want 400ms", cur)
	}
	// Slow scan duration adapts interval to >= 2 * scanDuration.
	if next := nextAdaptivePollInterval(base, base, 0, 350*time.Millisecond); next != 700*time.Millisecond {
		t.Fatalf("slow scan adaptation got %s, want 700ms", next)
	}
}
