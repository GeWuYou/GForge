// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func TestWave2TilesetTypographyReviewsCountsAndApprovalGates(t *testing.T) {
	application, _, slug, wsDir := newWave0App(t)
	ctx := context.Background()

	// Enable fail-closed approval policy.
	cfg, err := workspace.LoadConfig(wsDir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	cfg.SchemaVersion = 2
	cfg.Review = &workspace.ReviewStoreConfig{BlockApproveOnGateFail: true}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	// Create 1 passing tileset + 1 failing tileset, and 1 passing typography + 1 failing typography.
	if _, err := application.CreateSampleTileset(ctx, slug, "ts-good", "Good Tileset"); err != nil {
		t.Fatalf("CreateSampleTileset: %v", err)
	}
	badTS := tileset.SampleTilesetSpec("ts-bad", "Bad Tileset")
	badTS.Tiles = badTS.Tiles[:5] // Fails TIL001 completeness.
	if _, err := application.SaveTileset(ctx, slug, badTS.ID, badTS); err != nil {
		t.Fatalf("SaveTileset bad: %v", err)
	}

	if _, err := application.CreateSampleTypography(ctx, slug, "ty-good", "Good Type"); err != nil {
		t.Fatalf("CreateSampleTypography: %v", err)
	}
	badTY := typography.SampleTypographySpec("ty-bad", "Bad Type")
	badTY.AvailableGlyphs = "abc" // Fails TYP001 glyph coverage.
	if _, err := application.SaveTypography(ctx, slug, badTY.ID, badTY); err != nil {
		t.Fatalf("SaveTypography bad: %v", err)
	}

	// Verify reviews include both domains (unfiltered + domain-filtered).
	allReviews, err := application.ListWorkspaceReviews(ctx, slug, "", "")
	if err != nil {
		t.Fatalf("ListWorkspaceReviews: %v", err)
	}
	tsReviews, err := application.ListWorkspaceReviews(ctx, slug, DomainTileset, "")
	if err != nil || len(tsReviews) != 2 {
		t.Fatalf("expected 2 tileset reviews, got len=%d err=%v", len(tsReviews), err)
	}
	tyReviews, err := application.ListWorkspaceReviews(ctx, slug, DomainTypography, "")
	if err != nil || len(tyReviews) != 2 {
		t.Fatalf("expected 2 typography reviews, got len=%d err=%v", len(tyReviews), err)
	}
	if len(allReviews) != 4 {
		t.Fatalf("expected 4 total reviews, got %d", len(allReviews))
	}

	summary, err := application.GetWorkspaceReviewSummary(ctx, slug, "")
	if err != nil || summary.Total != 4 || summary.FailedGates != 2 {
		t.Fatalf("unexpected review summary: %+v err=%v", summary, err)
	}

	// Verify GetWorkspaceContext does NOT double-count tileset/typography.
	wctx, err := application.GetWorkspaceContext(ctx, slug, "", "")
	if err != nil {
		t.Fatalf("GetWorkspaceContext: %v", err)
	}
	if wctx.CountsByDomain[DomainTileset] != 2 || wctx.CountsByDomain[DomainTypography] != 2 {
		t.Fatalf("double-counted or wrong countsByDomain: %+v", wctx.CountsByDomain)
	}

	// Fail-closed approval policy blocks failing tileset & typography unless force=true.
	if _, err := application.SaveAssetFeedback(ctx, slug, DomainTileset, "ts-bad", palette.FeedbackApproved, "ship", ""); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict approving failing tileset, got %v", err)
	}
	if _, err := application.SaveAssetFeedback(ctx, slug, DomainTypography, "ty-bad", palette.FeedbackApproved, "ship", ""); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict approving failing typography, got %v", err)
	}
	if _, err := application.SaveAssetFeedback(ctx, slug, DomainTileset, "ts-good", palette.FeedbackApproved, "ok", ""); err != nil {
		t.Fatalf("expected passing tileset approval to succeed, got %v", err)
	}
	if _, err := application.SaveAssetFeedbackWithOptions(ctx, slug, DomainTypography, "ty-bad", palette.FeedbackApproved, "forced", "", SaveFeedbackOptions{ForceApprove: true}); err != nil {
		t.Fatalf("expected forced typography approval to succeed, got %v", err)
	}
}

func TestWave2ReviewThreadAndSnapshotCrossWorkspaceIDOR(t *testing.T) {
	application, _, slugA, _ := newWave0App(t)
	ctx := context.Background()

	wsBDir := t.TempDir()
	wsB, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
		Path: wsBDir, Slug: "ws-b", Name: "Workspace B", InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("register wsB: %v", err)
	}

	ann, err := application.AddReviewAnnotation(ctx, slugA, DomainPalette, "pal-a", AddAnnotationInput{
		Author: "lead", Kind: "pin", Body: "Check contrast",
	})
	if err != nil {
		t.Fatalf("AddReviewAnnotation: %v", err)
	}

	// Cross-workspace, cross-domain, and cross-target Reply & Resolve MUST fail with ErrNotFound.
	idorCases := []struct {
		name string
		ws   string
		dom  string
		tid  string
	}{
		{"cross-workspace", wsB.Slug, DomainPalette, "pal-a"},
		{"cross-domain", slugA, DomainUIChrome, "pal-a"},
		{"cross-target", slugA, DomainPalette, "pal-other"},
	}
	for _, tc := range idorCases {
		if _, err := application.ReplyReviewAnnotation(ctx, tc.ws, tc.dom, tc.tid, ann.ID, ReplyAnnotationInput{
			Author: "attacker", Body: "injected",
		}); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("ReplyReviewAnnotation %s: expected ErrNotFound, got %v", tc.name, err)
		}
		if _, err := application.ResolveReviewAnnotation(ctx, tc.ws, tc.dom, tc.tid, ann.ID, true, ""); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("ResolveReviewAnnotation %s: expected ErrNotFound, got %v", tc.name, err)
		}
	}

	// Snapshot diff cross-workspace and cross-target IDOR checks.
	if _, err := application.SavePalette(ctx, slugA, "pal-a", DefaultSamplePalette("pal-a", "Pal A")); err != nil {
		t.Fatal(err)
	}
	if _, err := application.SavePalette(ctx, slugA, "pal-b", DefaultSamplePalette("pal-b", "Pal B")); err != nil {
		t.Fatal(err)
	}
	if _, err := application.SavePalette(ctx, wsB.Slug, "pal-a", DefaultSamplePalette("pal-a", "Pal A Other WS")); err != nil {
		t.Fatal(err)
	}
	snapA, err := application.CreateSpecSnapshot(ctx, slugA, DomainPalette, "pal-a", "v1", "tester")
	if err != nil {
		t.Fatal(err)
	}
	snapAOtherTarget, err := application.CreateSpecSnapshot(ctx, slugA, DomainPalette, "pal-b", "v1", "tester")
	if err != nil {
		t.Fatal(err)
	}
	snapOtherWS, err := application.CreateSpecSnapshot(ctx, wsB.Slug, DomainPalette, "pal-a", "v1", "tester")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := application.DiffSpecSnapshot(ctx, slugA, snapA.ID, snapOtherWS.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound diffing against other workspace snapshot, got %v", err)
	}
	if _, err := application.DiffSpecSnapshot(ctx, slugA, snapA.ID, snapAOtherTarget.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound diffing against different target snapshot, got %v", err)
	}
}

func TestWave2SnapshotIntegrityForceRollbackAndSpriteVfxSnapshots(t *testing.T) {
	application, st, slug, wsDir := newWave0App(t)
	ctx := context.Background()

	// 1. Corrupt JSON snapshot MUST error in DiffSpecSnapshot (never report Identical: true).
	corruptRec, err := st.CreateSpecSnapshot(ctx, store.SpecSnapshotRecord{
		WorkspaceSlug: slug,
		Domain:        DomainTileset,
		TargetID:      "corrupt-ts",
		Label:         "bad-json",
		Author:        "tester",
		ContentSHA256: strings.Repeat("a", 64),
		PayloadJSON:   "{not-json",
	})
	if err != nil {
		t.Fatalf("seed corrupt snapshot: %v", err)
	}
	if _, err := application.DiffSpecSnapshot(ctx, slug, corruptRec.ID, corruptRec.ID); err == nil {
		t.Fatal("expected DiffSpecSnapshot to reject corrupt JSON payload")
	}

	// 2. SHA-256 tampered snapshot MUST be rejected on rollback even with force=true.
	if _, err := application.RollbackSpecSnapshotWithOptions(ctx, slug, corruptRec.ID, RollbackSnapshotOptions{
		Author: "tester",
		Force:  true,
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on snapshot sha256 mismatch, got %v", err)
	}

	// 3. Rollback aborts when pre-rollback safety snapshot fails unless force=true.
	tsDetail, err := application.CreateSampleTileset(ctx, slug, "rb-ts", "Rollback TS")
	if err != nil {
		t.Fatal(err)
	}
	snap1, err := application.CreateSpecSnapshot(ctx, slug, DomainTileset, "rb-ts", "baseline", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(tsDetail.FilePath); err != nil {
		t.Fatal(err)
	}
	if _, err := application.RollbackSpecSnapshot(ctx, slug, snap1.ID, "tester"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict when pre-rollback safety snapshot fails without force, got %v", err)
	}
	rbRes, err := application.RollbackSpecSnapshotWithOptions(ctx, slug, snap1.ID, RollbackSnapshotOptions{
		Author: "tester",
		Force:  true,
	})
	if err != nil || rbRes.SafetySnapshot != nil {
		t.Fatalf("expected forced rollback to succeed with nil SafetySnapshot, got res=%+v err=%v", rbRes, err)
	}
	if _, err := os.Stat(tsDetail.FilePath); err != nil {
		t.Fatalf("expected rolled-back tileset file restored: %v", err)
	}

	// 4. Sprite and VFX snapshots round-trip (preserving sprite PNG).
	if _, err := application.CreateSampleSprite(ctx, slug, "snap-spr"); err != nil {
		t.Fatalf("CreateSampleSprite: %v", err)
	}
	origPNG, origMeta, _, err := workspace.LoadSprite(wsDir, "snap-spr")
	if err != nil {
		t.Fatal(err)
	}
	sprSnap, err := application.CreateSpecSnapshot(ctx, slug, DomainSprite, "snap-spr", "v1", "tester")
	if err != nil {
		t.Fatalf("CreateSpecSnapshot sprite: %v", err)
	}
	mutMeta := origMeta
	mutMeta.FPS = origMeta.FPS + 10
	if _, _, err := workspace.SaveSprite(wsDir, "snap-spr", origPNG, mutMeta); err != nil {
		t.Fatal(err)
	}
	sprDiff, err := application.DiffSpecSnapshot(ctx, slug, sprSnap.ID, "")
	if err != nil || sprDiff.Identical || sprDiff.ChangeCount == 0 {
		t.Fatalf("expected sprite snapshot diff, got %+v err=%v", sprDiff, err)
	}
	if _, err := application.RollbackSpecSnapshot(ctx, slug, sprSnap.ID, "tester"); err != nil {
		t.Fatalf("RollbackSpecSnapshot sprite: %v", err)
	}
	afterPNG, afterMeta, _, err := workspace.LoadSprite(wsDir, "snap-spr")
	if err != nil || afterMeta.FPS != origMeta.FPS || len(afterPNG) != len(origPNG) {
		t.Fatalf("sprite rollback mismatch: fps=%v/%v pngLen=%d/%d err=%v", afterMeta.FPS, origMeta.FPS, len(afterPNG), len(origPNG), err)
	}

	vfxDetail, err := application.CreateSampleVfxManifest(ctx, slug, "snap-vfx", "Snap VFX")
	if err != nil {
		t.Fatalf("CreateSampleVfxManifest: %v", err)
	}
	vfxSnap, err := application.CreateSpecSnapshot(ctx, slug, "vfx", "snap-vfx", "v1", "tester")
	if err != nil {
		t.Fatalf("CreateSpecSnapshot vfx: %v", err)
	}
	vfxDetail.Manifest.Name = "Renamed VFX"
	if _, err := workspace.SaveVfxManifest(wsDir, vfxDetail.Manifest, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := application.RollbackSpecSnapshot(ctx, slug, vfxSnap.ID, "tester"); err != nil {
		t.Fatalf("RollbackSpecSnapshot vfx: %v", err)
	}
	reloadedVfx, _, _, err := workspace.LoadVfxManifest(wsDir, "snap-vfx")
	if err != nil || reloadedVfx.Name != "Snap VFX" {
		t.Fatalf("vfx rollback mismatch: name=%q err=%v", reloadedVfx.Name, err)
	}
}

func TestWave2RenameAndDeleteCascadeAnnotationsAndSnapshots(t *testing.T) {
	application, st, slug, _ := newWave0App(t)
	ctx := context.Background()

	if _, err := application.CreateSampleTileset(ctx, slug, "ts-orig", "Orig TS"); err != nil {
		t.Fatal(err)
	}
	ann, err := application.AddReviewAnnotation(ctx, slug, DomainTileset, "ts-orig", AddAnnotationInput{
		Author: "lead", Kind: "pin", Body: "Fix edge bleed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := application.ReplyReviewAnnotation(ctx, slug, DomainTileset, "ts-orig", ann.ID, ReplyAnnotationInput{
		Author: "artist", Body: "Working on it",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSpecSnapshot(ctx, slug, DomainTileset, "ts-orig", "v1", "lead"); err != nil {
		t.Fatal(err)
	}

	// Rename cascades annotations + snapshots to new targetId.
	if _, err := application.RenameAsset(ctx, slug, DomainTileset, "ts-orig", "ts-renamed", "Renamed TS"); err != nil {
		t.Fatalf("RenameAsset tileset: %v", err)
	}
	oldAnns, _ := st.ListReviewAnnotations(ctx, slug, DomainTileset, "ts-orig")
	newAnns, _ := st.ListReviewAnnotations(ctx, slug, DomainTileset, "ts-renamed")
	if len(oldAnns) != 0 || len(newAnns) != 1 {
		t.Fatalf("expected annotations cascaded on rename: old=%d new=%d", len(oldAnns), len(newAnns))
	}
	oldSnaps, _ := st.ListSpecSnapshots(ctx, slug, DomainTileset, "ts-orig", 10)
	newSnaps, _ := st.ListSpecSnapshots(ctx, slug, DomainTileset, "ts-renamed", 10)
	if len(oldSnaps) != 0 || len(newSnaps) != 1 {
		t.Fatalf("expected snapshots cascaded on rename: old=%d new=%d", len(oldSnaps), len(newSnaps))
	}

	// Delete cascades annotations (and replies) + snapshots.
	if err := application.DeleteTileset(ctx, slug, "ts-renamed"); err != nil {
		t.Fatalf("DeleteTileset: %v", err)
	}
	afterAnns, _ := st.ListReviewAnnotations(ctx, slug, DomainTileset, "ts-renamed")
	afterReplies, _ := st.ListWorkspaceReviewReplies(ctx, slug, DomainTileset)
	afterSnaps, _ := st.ListSpecSnapshots(ctx, slug, DomainTileset, "ts-renamed", 10)
	if len(afterAnns) != 0 || len(afterReplies) != 0 || len(afterSnaps) != 0 {
		t.Fatalf("expected delete cascade cleanup: anns=%d replies=%d snaps=%d", len(afterAnns), len(afterReplies), len(afterSnaps))
	}

	// Typography delete also cascades annotations + snapshots.
	if _, err := application.CreateSampleTypography(ctx, slug, "ty-del", "Del Type"); err != nil {
		t.Fatal(err)
	}
	if _, err := application.AddReviewAnnotation(ctx, slug, DomainTypography, "ty-del", AddAnnotationInput{
		Author: "lead", Kind: "pin", Body: "Line height",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSpecSnapshot(ctx, slug, DomainTypography, "ty-del", "v1", "lead"); err != nil {
		t.Fatal(err)
	}
	if err := application.DeleteTypography(ctx, slug, "ty-del"); err != nil {
		t.Fatalf("DeleteTypography: %v", err)
	}
	tyAnns, _ := st.ListReviewAnnotations(ctx, slug, DomainTypography, "ty-del")
	tySnaps, _ := st.ListSpecSnapshots(ctx, slug, DomainTypography, "ty-del", 10)
	if len(tyAnns) != 0 || len(tySnaps) != 0 {
		t.Fatalf("expected typography delete cascade: anns=%d snaps=%d", len(tyAnns), len(tySnaps))
	}
}

func TestWave2PortraitLayerPreviewsTilesetTextureAndContextDocs(t *testing.T) {
	application, _, slug, wsDir := newWave0App(t)
	ctx := context.Background()

	// 1. Portrait layer previews across all 3 lookup paths.
	portDetail, err := application.CreateSamplePortrait(ctx, slug, "hero-port", "Hero")
	if err != nil || len(portDetail.Spec.Layers) < 3 {
		t.Fatalf("CreateSamplePortrait: %+v err=%v", portDetail, err)
	}
	l0 := portDetail.Spec.Layers[0].ID
	l1 := portDetail.Spec.Layers[1].ID
	l2 := portDetail.Spec.Layers[2].ID
	layerFiles := []string{
		filepath.Join(wsDir, ".gforge", "portraits", "hero-port", "layers", l0+".png"),
		filepath.Join(wsDir, ".gforge", "portraits", "hero-port", l1+".webp"),
		filepath.Join(wsDir, ".gforge", "portraits", l2+".png"),
	}
	for _, f := range layerFiles {
		if err := os.MkdirAll(filepath.Dir(f), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("fake-img"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reloadedPort, err := application.GetPortrait(ctx, slug, "hero-port")
	if err != nil {
		t.Fatalf("GetPortrait: %v", err)
	}
	for _, lid := range []string{l0, l1, l2} {
		u := reloadedPort.LayerPreviewURLs[lid]
		if !strings.Contains(u, "/api/v1/workspaces/"+slug+"/blobs/rel:") {
			t.Fatalf("expected blob preview URL for layer %q, got %q", lid, u)
		}
	}

	// 2. Tileset texture preview URL (safe resolution + traversal rejection).
	tsTexPath := filepath.Join(wsDir, ".gforge", "tilesets", "meadow-tex.png")
	if err := os.MkdirAll(filepath.Dir(tsTexPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tsTexPath, []byte("png-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	tsSpec := tileset.SampleTilesetSpec("tex-ts", "Tex TS")
	tsSpec.TexturePath = "meadow-tex.png"
	tsSaved, err := application.SaveTileset(ctx, slug, tsSpec.ID, tsSpec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tsSaved.TexturePreviewURL, "/api/v1/workspaces/"+slug+"/blobs/rel:") {
		t.Fatalf("expected tileset TexturePreviewURL, got %q", tsSaved.TexturePreviewURL)
	}
	tsSpec.TexturePath = "../../etc/passwd"
	tsEscape, err := application.SaveTileset(ctx, slug, tsSpec.ID, tsSpec)
	if err != nil {
		t.Fatal(err)
	}
	if tsEscape.TexturePreviewURL != "" {
		t.Fatalf("expected traversal TexturePath to resolve empty, got %q", tsEscape.TexturePreviewURL)
	}

	// 3. Context StyleBibleURL, ProvenanceURL, and bounded UTF-8 doc reader.
	stylePath := filepath.Join(wsDir, "docs", "style.md")
	provPath := filepath.Join(wsDir, "SOURCE.md")
	if err := os.MkdirAll(filepath.Dir(stylePath), 0o750); err != nil {
		t.Fatal(err)
	}
	// Multi-byte UTF-8 doc larger than 64 KiB to test rune-boundary truncation.
	longUTF8 := strings.Repeat("美术风格指南-Style-", 5000)
	if err := os.WriteFile(stylePath, []byte(longUTF8), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(provPath, []byte("# Provenance\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := workspace.LoadConfig(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.SchemaVersion = 2
	cfg.Project.StyleBible = "docs/style.md"
	cfg.Project.Provenance = "SOURCE.md"
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatal(err)
	}
	wctx, err := application.GetWorkspaceContext(ctx, slug, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(wctx.StyleBibleURL, "/blobs/rel:") || !strings.Contains(wctx.ProvenanceURL, "/blobs/rel:") {
		t.Fatalf("expected StyleBibleURL and ProvenanceURL, got %q / %q", wctx.StyleBibleURL, wctx.ProvenanceURL)
	}
	docContent, ok := application.ReadWorkspaceDocContent(ctx, slug, "docs/style.md", 64<<10)
	if !ok || len(docContent) == 0 || len(docContent) > 64<<10 || !utf8.ValidString(docContent) {
		t.Fatalf("expected bounded valid UTF-8 content, ok=%v len=%d valid=%v", ok, len(docContent), utf8.ValidString(docContent))
	}

	// 4. Single-JOIN reply loading across multiple annotations & review pack export.
	a1, _ := application.AddReviewAnnotation(ctx, slug, DomainTileset, tsSpec.ID, AddAnnotationInput{Author: "u1", Kind: "pin", Body: "A1"})
	a2, _ := application.AddReviewAnnotation(ctx, slug, DomainTileset, tsSpec.ID, AddAnnotationInput{Author: "u2", Kind: "pin", Body: "A2"})
	_, _ = application.ReplyReviewAnnotation(ctx, slug, DomainTileset, tsSpec.ID, a1.ID, ReplyAnnotationInput{Author: "r1", Body: "R1"})
	_, _ = application.ReplyReviewAnnotation(ctx, slug, DomainTileset, tsSpec.ID, a2.ID, ReplyAnnotationInput{Author: "r2", Body: "R2"})
	revs, err := application.ListWorkspaceReviews(ctx, slug, DomainTileset, "")
	if err != nil || len(revs) != 1 || len(revs[0].Annotations) != 2 {
		t.Fatalf("expected 2 annotations on tileset review, got %+v err=%v", revs, err)
	}
	if len(revs[0].Annotations[0].Replies) != 1 || len(revs[0].Annotations[1].Replies) != 1 {
		t.Fatalf("expected replies loaded via JOIN: %+v", revs[0].Annotations)
	}
	packRes, err := application.ExportReviewPack(ctx, slug, ExportPackInput{Domain: DomainTileset})
	if err != nil || packRes.Manifest.ThreadCount != 2 {
		t.Fatalf("ExportReviewPack failed: %+v err=%v", packRes, err)
	}
	_ = reviewstore.DefaultURI
}
