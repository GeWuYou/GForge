// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/GeWuYou/GForge/internal/workspace"
)

func TestObserveWorkspaceAllThreeUniversalObserversReadOnly(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	// Build a realistic multi-domain nested repo layout without any .gforge/ files.
	writePNG := func(rel string, w, h int) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		img.SetNRGBA(0, 0, color.NRGBA{R: 120, G: 200, B: 240, A: 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeText := func(rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writePNG("game/assets/units/hero_sheet.png", 128, 32)
	writeText("assets/art_src/hero_sheet.aseprite", "ase")
	writeText("assets/art_manifest.json", `{"schemaVersion":1,"sprites":[{"id":"hero_sheet","image":"hero_sheet.png","cellWidth":32,"cellHeight":32,"columns":4,"rows":1,"animations":{"idle":{"row":0,"frames":4,"fps":8,"loop":true}}}]}`)
	writePNG("game/assets/portraits/scout/portrait_sheet.png", 184, 230)
	writePNG("game/assets/portraits/scout/master_ref.png", 184, 230)
	writeText("game/assets/portraits/scout/portrait_anim.json", `{"frameWidth":184,"frameHeight":230,"frameCount":1,"sequence":[{"frame":0,"durationSec":0.2}]}`)
	writePNG("game/assets/ui/frames/panel_main.png", 48, 48)
	writeText("game/presentation/theme.tres", "[resource]\naccent = Color(0.22, 0.85, 0.91, 1)\n")

	// Minimal valid 16-bit mono PCM WAV for audio observer + dot/PascalCase cue ID + custom DSP layer in recipes.
	writeWAV := func(rel string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		dataLen := uint32(1600)
		b.WriteString("RIFF")
		_ = binary.Write(&b, binary.LittleEndian, 36+dataLen)
		b.WriteString("WAVEfmt ")
		_ = binary.Write(&b, binary.LittleEndian, uint32(16))
		_ = binary.Write(&b, binary.LittleEndian, uint16(1))
		_ = binary.Write(&b, binary.LittleEndian, uint16(1))
		_ = binary.Write(&b, binary.LittleEndian, uint32(16000))
		_ = binary.Write(&b, binary.LittleEndian, uint32(32000))
		_ = binary.Write(&b, binary.LittleEndian, uint16(2))
		_ = binary.Write(&b, binary.LittleEndian, uint16(16))
		b.WriteString("data")
		_ = binary.Write(&b, binary.LittleEndian, dataLen)
		for i := 0; i < int(dataLen/2); i++ {
			_ = binary.Write(&b, binary.LittleEndian, int16(4000))
		}
		if err := os.WriteFile(full, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeWAV("game/assets/audio/sfx/hit_01.wav")
	writeText("game/assets/audio/audio_manifest.json", `{"cues":[{"cueId":"Combat.Hit","bus":"sfx","variants":["res://assets/audio/sfx/hit_01.wav"]}],"bgm":{"title":"res://assets/audio/music/title.ogg"}}`)
	writeText("art/audio_synth/recipes.json", `{"cues":[{"id":"Combat.Hit","layers":[{"type":"custom_arc_beam"}]}]}`)

	// UI audit manifest + snake_case trailer manifest + specimen manifest using `file` field.
	writePNG("artifacts/ui-audit/01_title.png", 64, 36)
	writeText("artifacts/ui-audit/audit_manifest.json", `{"screens":[{"id":"01_title","screenshot":"01_title.png","issues":[]}]}`)
	writePNG("artifacts/preview/unit_01.png", 32, 32)
	writeText("artifacts/preview/preview_manifest.json", `{"specimens":[{"key":"unit_01","file":"unit_01.png","category":"custom_vector"}]}`)
	writeText("docs/media/trailer/trailer.mp4", "fake-mp4")
	writeText("docs/media/trailer/trailer_manifest.json", `{"schema_version":1,"target_duration_sec":30,"variants":{"main_zh":{"path":"trailer.mp4","duration_sec":30,"size_mb":4.2}}}`)

	// Write gforge.toml v2 (observe-only).
	cfg := workspace.Config{
		SchemaVersion: 2,
		Project: workspace.ProjectConfig{
			ID:           "demo-observe",
			Name:         "Demo Observe",
			Engine:       "godot4",
			GodotResRoot: "game",
			Theme:        "game/presentation/theme.tres",
		},
		Sources: []workspace.SourceConfig{
			{ID: "art", Domain: "sprite", Mode: "observe", Kind: "images", Paths: []string{"game/assets/units"}, Globs: []string{"**/*.png"}, Manifests: []string{"assets/art_manifest.json"}, SourceDirs: []string{"assets/art_src"}},
			{ID: "portraits", Domain: "portrait", Mode: "observe", Kind: "images", Paths: []string{"game/assets/portraits"}},
			{ID: "ui", Domain: "uichrome", Mode: "observe", Kind: "images", Paths: []string{"game/assets/ui/frames"}, Globs: []string{"*.png"}},
			{ID: "audio", Domain: "audio", Mode: "observe", Kind: "audio", Paths: []string{"game/assets/audio"}, Manifests: []string{"game/assets/audio/audio_manifest.json"}, Recipes: []string{"art/audio_synth/recipes.json"}},
			{ID: "media", Domain: "mediaqa", Mode: "observe", Kind: "media", Paths: []string{"artifacts", "docs/media"}, Globs: []string{"**/audit_manifest.json", "**/preview_manifest.json", "**/trailer_manifest.json"}},
		},
	}
	if err := workspace.SaveConfig(root, cfg); err != nil {
		t.Fatalf("save v2 config: %v", err)
	}

	// Verify FindConfigRoot finds gforge.toml from nested subdir.
	if found, ok := workspace.FindConfigRoot(filepath.Join(root, "game", "assets", "units")); !ok || found != root {
		t.Fatalf("FindConfigRoot got (%q, %v), want %q", found, ok, root)
	}

	catalog, err := workspace.ObserveWorkspace(ctx, root, "")
	if err != nil {
		t.Fatalf("observe workspace: %v", err)
	}
	byDomain := map[string]int{}
	for _, a := range catalog.Assets {
		byDomain[a.Domain]++
	}
	if byDomain["sprite"] != 1 || byDomain["portrait"] != 1 || byDomain["uichrome"] != 1 || byDomain["audio"] != 1 || byDomain["mediaqa"] != 3 {
		t.Fatalf("unexpected domain counts: %+v (warnings=%v)", byDomain, catalog.Warnings)
	}

	// Verify strict read-only invariant: zero .sheet.json files created under game/assets.
	_ = filepath.WalkDir(filepath.Join(root, "game", "assets"), func(p string, _ os.DirEntry, err error) error {
		if err == nil && filepath.Ext(p) == ".json" && filepath.Base(p) != "portrait_anim.json" && filepath.Base(p) != "audio_manifest.json" {
			t.Fatalf("observer wrote unexpected json in game/assets: %s", p)
		}
		return nil
	})
}
