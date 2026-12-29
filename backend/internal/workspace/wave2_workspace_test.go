// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
)

func TestEmbeddedSchemasIncludeTilesetAndTypographyAndValidate(t *testing.T) {
	names := ListEmbeddedSchemas()
	if !slices.Contains(names, "tileset.v1") || !slices.Contains(names, "typography.v1") {
		t.Fatalf("expected tileset.v1 and typography.v1 in ListEmbeddedSchemas(), got %v", names)
	}
	for _, s := range []string{"tileset.v1", "typography.v1"} {
		raw, err := ReadEmbeddedSchema(s)
		if err != nil || len(raw) == 0 {
			t.Fatalf("ReadEmbeddedSchema(%q) failed: len=%d err=%v", s, len(raw), err)
		}
	}

	root := t.TempDir()
	if _, err := InitWorkspace(root, "schema-ws", "Schema WS", "godot4"); err != nil {
		t.Fatal(err)
	}

	// Valid specs save & load cleanly.
	ts := tileset.SampleTilesetSpec("valid-ts", "Valid TS")
	if _, err := SaveTileset(root, ts); err != nil {
		t.Fatalf("SaveTileset valid: %v", err)
	}
	if _, _, err := LoadTileset(root, "valid-ts"); err != nil {
		t.Fatalf("LoadTileset valid: %v", err)
	}

	// Invalid tileset rejected by schema validation.
	badTS := ts
	badTS.ID = "bad-ts"
	badTS.AutotileMode = "invalid-mode"
	if _, err := SaveTileset(root, badTS); !errors.Is(err, domain.ErrSchemaValidation) {
		t.Fatalf("expected ErrSchemaValidation for invalid autotileMode, got %v", err)
	}

	ty := typography.SampleTypographySpec("valid-ty", "Valid TY")
	if _, err := SaveTypography(root, ty); err != nil {
		t.Fatalf("SaveTypography valid: %v", err)
	}
	if _, _, err := LoadTypography(root, "valid-ty"); err != nil {
		t.Fatalf("LoadTypography valid: %v", err)
	}

	// Invalid typography (empty fontFamily) rejected by schema validation.
	badTY := ty
	badTY.ID = "bad-ty"
	badTY.FontFamily = ""
	if _, err := SaveTypography(root, badTY); !errors.Is(err, domain.ErrSchemaValidation) {
		t.Fatalf("expected ErrSchemaValidation for empty fontFamily, got %v", err)
	}

	// Schema-invalid file on disk is skipped with a warning during List*WithWarnings.
	corruptTSPath := filepath.Join(root, ".gforge", "tilesets", "broken.json")
	if err := os.WriteFile(corruptTSPath, []byte(`{"schemaVersion":1,"id":"broken","name":"Broken","autotileMode":"bogus","tileWidth":0,"tileHeight":16,"atlasWidth":16,"atlasHeight":16,"tiles":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	tsList, warnings, err := ListTilesetsWithWarnings(root)
	if err != nil || len(tsList) != 1 || len(warnings) != 1 {
		t.Fatalf("expected 1 valid tileset + 1 warning, got list=%d warnings=%v err=%v", len(tsList), warnings, err)
	}
}

func TestUpdateProvenanceConcurrentFileLockSerialization(t *testing.T) {
	root := t.TempDir()
	if _, err := InitWorkspace(root, "lock-ws", "Lock WS", "godot4"); err != nil {
		t.Fatal(err)
	}

	const workers = 12
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			section := fmt.Sprintf("tileset-exports:pack-%02d", idx)
			_, err := UpdateProvenanceEntries(root, section, "Tileset", []ProvenanceEntry{
				{
					Target:  "godot",
					Scope:   fmt.Sprintf("pack-%02d", idx),
					RelPath: fmt.Sprintf("exports/gforge/tilesets/pack-%02d/out.tres", idx),
					SHA256:  strings.Repeat("a", 64),
					Bytes:   100 + idx,
				},
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent UpdateProvenanceEntries failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, "SOURCE.md"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for i := range workers {
		wantMarker := fmt.Sprintf("<!-- gforge:provenance:tileset-exports:pack-%02d:start -->", i)
		if !strings.Contains(body, wantMarker) {
			t.Fatalf("lost provenance section %q under concurrent updates", wantMarker)
		}
	}
}
