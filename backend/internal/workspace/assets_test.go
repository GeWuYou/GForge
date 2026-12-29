// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
)

func TestUIChromePersistenceAndExports(t *testing.T) {
	root := t.TempDir()
	if _, err := InitWorkspace(root, "ui-ws", "UI WS", "godot4"); err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}

	spec := uichrome.SampleChromeSpec("forged-hud", "Forged HUD", "", "")
	savedPath, err := SaveUIChrome(root, spec)
	if err != nil {
		t.Fatalf("SaveUIChrome failed: %v", err)
	}
	if _, err := os.Stat(savedPath); err != nil {
		t.Fatalf("expected saved ui-chrome at %s: %v", savedPath, err)
	}

	list, err := ListUIChromes(root)
	if err != nil {
		t.Fatalf("ListUIChromes failed: %v", err)
	}
	if len(list) != 1 || list[0].ID != "forged-hud" || list[0].PlateCount != 3 {
		t.Fatalf("unexpected ui-chrome list: %+v", list)
	}

	got, gotPath, err := LoadUIChrome(root, "forged-hud")
	if err != nil {
		t.Fatalf("LoadUIChrome failed: %v", err)
	}
	if gotPath != savedPath || got.Name != spec.Name {
		t.Fatalf("loaded ui-chrome mismatch: path=%s spec=%+v", gotPath, got)
	}

	// Reject schema-invalid spec.
	bad := spec
	bad.ID = "INVALID ID"
	if _, err := SaveUIChrome(root, bad); !errors.Is(err, domain.ErrSchemaValidation) {
		t.Fatalf("expected ErrSchemaValidation for invalid ui-chrome id, got %v", err)
	}

	// Export and verify SOURCE.md provenance.
	artifacts, err := uichrome.CompileExports(spec, spec.RampHex, []string{uichrome.TargetAll})
	if err != nil {
		t.Fatalf("CompileExports failed: %v", err)
	}
	written, provPath, err := WriteUIChromeExports(root, "", artifacts)
	if err != nil {
		t.Fatalf("WriteUIChromeExports failed: %v", err)
	}
	if len(written) != len(artifacts) {
		t.Fatalf("written count mismatch: got %d want %d", len(written), len(artifacts))
	}
	provRaw, err := os.ReadFile(provPath)
	if err != nil {
		t.Fatalf("read SOURCE.md: %v", err)
	}
	if !strings.Contains(string(provRaw), "gforge:provenance:uichrome-exports:"+spec.ID+":start") {
		t.Fatalf("SOURCE.md missing per-pack uichrome-exports provenance marker: %s", string(provRaw))
	}
}

func TestSpritePersistenceAndStandalonePNGSynthesis(t *testing.T) {
	root := t.TempDir()
	if _, err := InitWorkspace(root, "sprite-ws", "Sprite WS", "godot4"); err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}

	img, meta := sprite.SampleSpriteSheet()
	pngBytes, err := sprite.EncodePNG(img)
	if err != nil {
		t.Fatalf("EncodePNG failed: %v", err)
	}

	pngPath, metaPath, err := SaveSprite(root, "hero", pngBytes, meta)
	if err != nil {
		t.Fatalf("SaveSprite failed: %v", err)
	}
	if _, err := os.Stat(pngPath); err != nil {
		t.Fatalf("expected png at %s: %v", pngPath, err)
	}
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("expected meta at %s: %v", metaPath, err)
	}

	// Write a standalone PNG without .sheet.json to verify 1x1 synthesis.
	standalonePath := filepath.Join(filepath.Dir(pngPath), "icon_raw.png")
	if err := os.WriteFile(standalonePath, pngBytes, 0o600); err != nil {
		t.Fatalf("write standalone png: %v", err)
	}

	list, err := ListSprites(root)
	if err != nil {
		t.Fatalf("ListSprites failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 sprites, got %d: %+v", len(list), list)
	}

	gotBytes, gotMeta, _, err := LoadSprite(root, "hero")
	if err != nil {
		t.Fatalf("LoadSprite(hero) failed: %v", err)
	}
	if len(gotBytes) != len(pngBytes) || gotMeta.Cols != 4 || gotMeta.Rows != 4 {
		t.Fatalf("unexpected hero load: len=%d meta=%+v", len(gotBytes), gotMeta)
	}

	_, synthMeta, _, err := LoadSprite(root, "icon_raw")
	if err != nil {
		t.Fatalf("LoadSprite(icon_raw) failed: %v", err)
	}
	if synthMeta.Cols != 1 || synthMeta.Rows != 1 || synthMeta.CellWidth != img.Bounds().Dx() || synthMeta.CellHeight != img.Bounds().Dy() {
		t.Fatalf("unexpected synthesized 1x1 meta: %+v", synthMeta)
	}

	// Reject schema-invalid meta.
	badMeta := meta
	badMeta.Cols = 0
	if _, _, err := SaveSprite(root, "bad", pngBytes, badMeta); !errors.Is(err, domain.ErrSchemaValidation) {
		t.Fatalf("expected ErrSchemaValidation for cols=0, got %v", err)
	}
}
