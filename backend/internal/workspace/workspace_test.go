// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

func TestInitLoadAndPaletteLifecycle(t *testing.T) {
	root := t.TempDir()

	cfg, err := InitWorkspace(root, "sample-project", "Sample Project", "godot4")
	if err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}
	if cfg.Project.ID != "sample-project" || cfg.Project.Engine != "godot4" {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	loaded, err := LoadConfig(root)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if !reflect.DeepEqual(loaded, cfg) {
		t.Fatalf("loaded config mismatch: got %+v want %+v", loaded, cfg)
	}

	spec := palette.SampleThemeSpec("overworld", "Overworld Biomes")
	savedPath, err := SavePalette(root, spec)
	if err != nil {
		t.Fatalf("SavePalette failed: %v", err)
	}
	if _, err := os.Stat(savedPath); err != nil {
		t.Fatalf("expected saved palette file at %s: %v", savedPath, err)
	}

	list, err := ListPalettes(root)
	if err != nil {
		t.Fatalf("ListPalettes failed: %v", err)
	}
	if len(list) != 1 || list[0].ID != "overworld" || list[0].BiomeCount != 3 {
		t.Fatalf("unexpected palette list: %+v", list)
	}

	gotSpec, gotPath, err := LoadPalette(root, "overworld")
	if err != nil {
		t.Fatalf("LoadPalette failed: %v", err)
	}
	if gotPath != savedPath || gotSpec.Name != spec.Name || len(gotSpec.Biomes) != 3 {
		t.Fatalf("loaded palette mismatch: path=%s spec=%+v", gotPath, gotSpec)
	}

	// Feedback missing returns ErrNotFound, then SaveFeedback persists cleanly.
	if _, err := LoadFeedback(root, "overworld"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing feedback, got %v", err)
	}
	fb := palette.Feedback{
		SchemaVersion: 1,
		PaletteID:     "overworld",
		Status:        palette.FeedbackApproved,
		Notes:         "Looks sharp across all 3 biomes.",
		BiomeNotes: []palette.FeedbackNote{
			{BiomeID: "meadow", Status: palette.FeedbackApproved, Note: "Great separation."},
		},
	}
	if _, err := SaveFeedback(root, fb); err != nil {
		t.Fatalf("SaveFeedback failed: %v", err)
	}
	loadedFB, err := LoadFeedback(root, "overworld")
	if err != nil {
		t.Fatalf("LoadFeedback failed: %v", err)
	}
	if loadedFB.Status != palette.FeedbackApproved || len(loadedFB.BiomeNotes) != 1 {
		t.Fatalf("unexpected feedback: %+v", loadedFB)
	}
}

func TestResolveSafePathRejectsTraversalAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	// Reject classic dot-dot traversal, root-relative, drive-relative, and absolute outside paths.
	for _, bad := range []string{
		"../escape.txt",
		"sub/../../escape.txt",
		outside,
		filepath.Join(outside, "a.txt"),
		"/etc",
		`\Windows\System32`,
		`\\server\share\file`,
		`C:relative.txt`,
		`C:\Windows\System32`,
	} {
		if _, err := ResolveSafePath(root, bad); !errors.Is(err, domain.ErrPathEscape) {
			t.Fatalf("expected ErrPathEscape for %q, got %v", bad, err)
		}
	}

	// Valid relative and in-root absolute paths must still resolve inside root.
	for _, okPath := range []string{"sub/ok.txt", filepath.Join(root, "sub", "ok.txt")} {
		if _, err := ResolveSafePath(root, okPath); err != nil {
			t.Fatalf("expected safe path %q to succeed, got %v", okPath, err)
		}
	}

	// Reject symlink pointing outside workspace root (both existing file and nested non-existent target).
	linkPath := filepath.Join(root, "sneaky-link")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Skipf("symlink creation unavailable on this platform: %v", err)
	}
	if _, err := ResolveSafePath(root, "sneaky-link/stolen.json"); !errors.Is(err, domain.ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape for symlink escape, got %v", err)
	}
}

func TestSchemaValidationRejectsInvalidDocuments(t *testing.T) {
	root := t.TempDir()
	if _, err := InitWorkspace(root, "valid-ws", "Valid WS", "godot4"); err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}

	invalid := palette.SampleThemeSpec("INVALID ID!", "Bad")
	if _, err := SavePalette(root, invalid); !errors.Is(err, domain.ErrSchemaValidation) {
		t.Fatalf("expected ErrSchemaValidation for invalid palette id, got %v", err)
	}

	badFB := palette.Feedback{
		SchemaVersion: 1,
		PaletteID:     "overworld",
		Status:        "bogus-status",
	}
	if _, err := SaveFeedback(root, badFB); !errors.Is(err, domain.ErrSchemaValidation) {
		t.Fatalf("expected ErrSchemaValidation for invalid feedback status, got %v", err)
	}
}

func TestWriteExportsAndDeterministicProvenance(t *testing.T) {
	root := t.TempDir()
	if _, err := InitWorkspace(root, "export-ws", "Export WS", "gframework"); err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}

	spec := palette.SampleThemeSpec("biomes", "Biomes")
	artifacts, err := palette.CompileExports(spec, []string{palette.TargetRamp, palette.TargetAseprite, palette.TargetGFramework})
	if err != nil {
		t.Fatalf("CompileExports failed: %v", err)
	}

	written1, prov1, err := WriteExports(root, "", artifacts)
	if err != nil {
		t.Fatalf("WriteExports #1 failed: %v", err)
	}
	if len(written1) != len(artifacts) {
		t.Fatalf("written count mismatch: got %d want %d", len(written1), len(artifacts))
	}
	rawProv1, err := os.ReadFile(prov1)
	if err != nil {
		t.Fatalf("read SOURCE.md #1: %v", err)
	}
	if !strings.Contains(string(rawProv1), artifacts[0].SHA256) {
		t.Fatalf("SOURCE.md missing SHA-256 digest %s", artifacts[0].SHA256)
	}

	// Second identical write must keep SOURCE.md byte-for-byte identical.
	_, prov2, err := WriteExports(root, "", artifacts)
	if err != nil {
		t.Fatalf("WriteExports #2 failed: %v", err)
	}
	rawProv2, err := os.ReadFile(prov2)
	if err != nil {
		t.Fatalf("read SOURCE.md #2: %v", err)
	}
	if string(rawProv1) != string(rawProv2) {
		t.Fatalf("SOURCE.md was not deterministic across repeated exports")
	}
}

func TestWorkspaceConfigMinimalAndMultiDomainPaths(t *testing.T) {
	t.Run("minimal v1 config", func(t *testing.T) {
		root := t.TempDir()
		minimal := `schemaVersion = 1

[project]
id = "minimal-ws"
name = "Minimal Workspace"
engine = "godot4"

[paths]
palettes = ".gforge/palettes"
exports = "exports/gforge"
references = ".gforge/references"
`
		if err := os.WriteFile(filepath.Join(root, ConfigFileName), []byte(minimal), 0o600); err != nil {
			t.Fatalf("write minimal gforge.toml: %v", err)
		}
		cfg, err := LoadConfig(root)
		if err != nil {
			t.Fatalf("LoadConfig(minimal) failed: %v", err)
		}
		if cfg.Paths.Palettes != ".gforge/palettes" || cfg.Paths.UIChrome != "" || cfg.Paths.Trailers != "" {
			t.Fatalf("unexpected minimal paths: %+v", cfg.Paths)
		}
	})

	t.Run("extended multi-domain v1 config", func(t *testing.T) {
		root := t.TempDir()
		extended := `schemaVersion = 1

[project]
id = "multi-domain-ws"
name = "Multi-Domain Workspace"
engine = "gframework"

[paths]
palettes = ".gforge/palettes"
exports = "exports/gforge"
references = ".gforge/references"
uiChrome = ".gforge/ui-chrome"
sprites = ".gforge/sprites"
audio = ".gforge/audio"
portraits = ".gforge/portraits"
trailers = ".gforge/trailers"
`
		if err := os.WriteFile(filepath.Join(root, ConfigFileName), []byte(extended), 0o600); err != nil {
			t.Fatalf("write extended gforge.toml: %v", err)
		}
		cfg, err := LoadConfig(root)
		if err != nil {
			t.Fatalf("LoadConfig(extended) failed: %v", err)
		}
		if cfg.Paths.UIChrome != ".gforge/ui-chrome" ||
			cfg.Paths.Sprites != ".gforge/sprites" ||
			cfg.Paths.Audio != ".gforge/audio" ||
			cfg.Paths.Portraits != ".gforge/portraits" ||
			cfg.Paths.Trailers != ".gforge/trailers" {
			t.Fatalf("unexpected multi-domain paths: %+v", cfg.Paths)
		}
	})

	t.Run("rejects unknown path key", func(t *testing.T) {
		root := t.TempDir()
		bad := `schemaVersion = 1

[project]
id = "bad-ws"
name = "Bad Workspace"
engine = "generic"

[paths]
palettes = ".gforge/palettes"
exports = "exports/gforge"
references = ".gforge/references"
unknownDomain = ".gforge/unknown"
`
		if err := os.WriteFile(filepath.Join(root, ConfigFileName), []byte(bad), 0o600); err != nil {
			t.Fatalf("write bad gforge.toml: %v", err)
		}
		if _, err := LoadConfig(root); !errors.Is(err, domain.ErrSchemaValidation) {
			t.Fatalf("expected ErrSchemaValidation for unknown path key, got %v", err)
		}
	})
}

func TestMissingConfigFallbackAndCorruptListResilience(t *testing.T) {
	root := t.TempDir()

	// Without gforge.toml, ListPalettes and ObserveWorkspace must return empty results cleanly.
	pals, err := ListPalettes(root)
	if err != nil || len(pals) != 0 {
		t.Fatalf("ListPalettes without gforge.toml = (%d, %v), want (0, nil)", len(pals), err)
	}
	cat, err := ObserveWorkspace(context.Background(), root, "")
	if err != nil || len(cat.Assets) != 0 {
		t.Fatalf("ObserveWorkspace without gforge.toml = (%d, %v), want (0, nil)", len(cat.Assets), err)
	}

	// Corrupt individual files in each asset directory must be skipped rather than failing the list call.
	for _, rel := range []string{
		".gforge/audio/corrupt.json",
		".gforge/ui-chrome/corrupt.json",
		".gforge/portraits/corrupt.json",
		".gforge/vfx/corrupt.json",
		".gforge/trailers/corrupt.json",
		".gforge/sprites/corrupt.png",
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte("{not valid content"), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	if items, err := ListAudioPacks(root); err != nil || len(items) != 0 {
		t.Fatalf("ListAudioPacks should skip corrupt file: len=%d err=%v", len(items), err)
	}
	if items, err := ListUIChromes(root); err != nil || len(items) != 0 {
		t.Fatalf("ListUIChromes should skip corrupt file: len=%d err=%v", len(items), err)
	}
	if items, err := ListSprites(root); err != nil || len(items) != 0 {
		t.Fatalf("ListSprites should skip corrupt file: len=%d err=%v", len(items), err)
	}
	if items, err := ListPortraits(root); err != nil || len(items) != 0 {
		t.Fatalf("ListPortraits should skip corrupt file: len=%d err=%v", len(items), err)
	}
	if items, err := ListVfxManifests(root); err != nil || len(items) != 0 {
		t.Fatalf("ListVfxManifests should skip corrupt file: len=%d err=%v", len(items), err)
	}
	if items, err := ListTrailerManifests(root); err != nil || len(items) != 0 {
		t.Fatalf("ListTrailerManifests should skip corrupt file: len=%d err=%v", len(items), err)
	}
}
