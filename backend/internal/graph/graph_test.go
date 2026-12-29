// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package graph_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/graph"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func TestBuildGraphAllEightExportSectionsMissingAndOrphans(t *testing.T) {
	wsDir := t.TempDir()
	if _, err := workspace.InitWorkspace(wsDir, "graph-all", "Graph All", "godot4"); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	// 1. Palette spec + export
	pal := palette.SampleThemeSpec("pal-1", "Pal 1")
	if _, err := workspace.SavePalette(wsDir, pal); err != nil {
		t.Fatal(err)
	}
	palArts, err := palette.CompileExports(pal, []string{palette.TargetRamp})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspace.WriteExports(wsDir, "", palArts); err != nil {
		t.Fatal(err)
	}

	// 2. UI Chrome spec + export
	ch := uichrome.SampleChromeSpec("ui-1", "UI 1", "", "")
	if _, err := workspace.SaveUIChrome(wsDir, ch); err != nil {
		t.Fatal(err)
	}
	uiArts, err := uichrome.CompileExports(ch, ch.RampHex, []string{uichrome.TargetCSS})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspace.WriteUIChromeExports(wsDir, "", uiArts); err != nil {
		t.Fatal(err)
	}

	// 3. Sprite + export (verify workspace-relative path in WrittenArtifact & SOURCE.md)
	img, meta := sprite.SampleSpriteSheet()
	pngBytes, err := sprite.EncodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspace.SaveSprite(wsDir, "spr-1", pngBytes, meta); err != nil {
		t.Fatal(err)
	}
	sprArts, err := sprite.CompileExports("spr-1", pngBytes, meta, []string{sprite.TargetGodot}, sprite.ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sprWritten, _, err := workspace.WriteSpriteExports(wsDir, "", "spr-1", sprArts)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range sprWritten {
		if filepath.IsAbs(w.Path) {
			t.Fatalf("expected workspace-relative WrittenArtifact.Path, got absolute %q", w.Path)
		}
	}

	// 4. Audio + audio-engine export
	aud := audio.SampleAudioPack("aud-1", "Aud 1")
	if _, err := workspace.SaveAudioPack(wsDir, aud); err != nil {
		t.Fatal(err)
	}
	variants, manifest, err := audio.RenderPack(aud, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := workspace.WriteAudioExports(wsDir, "", aud.ID, variants, manifest); err != nil {
		t.Fatal(err)
	}
	engArts, _, err := audio.CompileEngineArtifacts(aud, manifest, variants, audio.TargetUnity, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspace.WriteAudioEngineExports(wsDir, "", aud.ID, engArts); err != nil {
		t.Fatal(err)
	}

	// 5. Portrait + export
	port := portrait.SamplePortraitRig("port-1", "Port 1")
	if _, err := workspace.SavePortrait(wsDir, port); err != nil {
		t.Fatal(err)
	}
	portArts, err := portrait.CompileExports(port, []string{portrait.TargetGodot}, portrait.ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspace.WritePortraitExports(wsDir, "", port.ID, portArts); err != nil {
		t.Fatal(err)
	}

	// 6. Tileset + export
	ts := tileset.SampleTilesetSpec("ts-1", "Tileset 1")
	if _, err := workspace.SaveTileset(wsDir, ts); err != nil {
		t.Fatal(err)
	}
	tsArts, err := tileset.CompileExports(ts, []string{tileset.TargetGodot})
	if err != nil {
		t.Fatal(err)
	}
	tsWritten, provPath, err := workspace.WriteTilesetExports(wsDir, "", ts.ID, tsArts)
	if err != nil {
		t.Fatal(err)
	}
	if len(tsWritten) == 0 || filepath.IsAbs(tsWritten[0].Path) {
		t.Fatalf("expected relative tileset export path, got %+v", tsWritten)
	}

	// 7. Typography + export
	ty := typography.SampleTypographySpec("ty-1", "Typography 1")
	if _, err := workspace.SaveTypography(wsDir, ty); err != nil {
		t.Fatal(err)
	}
	tyArts, err := typography.CompileExports(ty, []string{typography.TargetCSS})
	if err != nil {
		t.Fatal(err)
	}
	tyWritten, _, err := workspace.WriteTypographyExports(wsDir, "", ty.ID, tyArts)
	if err != nil {
		t.Fatal(err)
	}

	// Confirm SOURCE.md contains workspace-relative paths (not absolute wsDir prefix).
	provRaw, err := os.ReadFile(provPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(provRaw), filepath.ToSlash(wsDir)) {
		t.Fatalf("SOURCE.md must store workspace-relative paths, found absolute root:\n%s", string(provRaw))
	}

	// Build graph: ZERO broken refs and ZERO orphans!
	rep, err := graph.Build("graph-all", wsDir, nil)
	if err != nil {
		t.Fatalf("graph.Build: %v", err)
	}
	if rep.Stats.BrokenCount != 0 {
		t.Fatalf("expected 0 broken refs across all 8 export sections, got %+v", rep.BrokenRefs)
	}
	if rep.Stats.OrphanCount != 0 {
		t.Fatalf("expected 0 orphans when all exports are in SOURCE.md, got %v", rep.OrphanFiles)
	}

	// Verify tileset and typography spec nodes and spec->export edges exist.
	hasNode := func(id string) bool {
		for _, n := range rep.Nodes {
			if n.ID == id {
				return true
			}
		}
		return false
	}
	if !hasNode("tileset:ts-1") || !hasNode("typography:ty-1") {
		t.Fatalf("missing tileset or typography spec nodes in graph: %+v", rep.Nodes)
	}

	// Delete tileset export -> expect GRAPH_MISSING_EXPORT; tamper typography export -> expect GRAPH_PROVENANCE_DRIFT; add orphan -> expect exact 1 orphan.
	if err := os.Remove(filepath.Join(wsDir, filepath.FromSlash(tsWritten[0].Path))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, filepath.FromSlash(tyWritten[0].Path)), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	orphanFile := filepath.Join(wsDir, "exports", "gforge", "stray.bin")
	if err := os.WriteFile(orphanFile, []byte("orphan"), 0o600); err != nil {
		t.Fatal(err)
	}

	rep2, err := graph.Build("graph-all", wsDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	foundMissingTileset := false
	for _, b := range rep2.BrokenRefs {
		if b.Code == "GRAPH_MISSING_EXPORT" && b.Domain == "tileset" && b.SourceID == "tileset:ts-1" {
			foundMissingTileset = true
		}
	}
	if !foundMissingTileset {
		t.Fatalf("expected GRAPH_MISSING_EXPORT for tileset:ts-1, got %+v", rep2.BrokenRefs)
	}
	foundDriftTypo := false
	for _, s := range rep2.StaleExports {
		if s.Code == "GRAPH_PROVENANCE_DRIFT" && s.Domain == "typography" {
			foundDriftTypo = true
		}
	}
	if !foundDriftTypo {
		t.Fatalf("expected GRAPH_PROVENANCE_DRIFT for typography, got %+v", rep2.StaleExports)
	}
	if len(rep2.OrphanFiles) != 1 || rep2.OrphanFiles[0] != "exports/gforge/stray.bin" {
		t.Fatalf("expected exactly 1 orphan exports/gforge/stray.bin, got %v", rep2.OrphanFiles)
	}
}
