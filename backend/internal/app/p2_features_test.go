// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"os"
	"testing"

	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestP2SnapshotsPacksExportersAndNewLabs(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	tmp := t.TempDir()
	application := New(Config{
		Build: BuildInfo{Version: "0.12.0"},
		Paths: daemon.Paths{DataDir: tmp, StateDir: tmp},
		Store: st,
	})
	defer application.Close()

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "p2-test",
		Name:          "P2 Test",
		InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}

	// 1. Multi-engine Palette & UI Chrome exports (unity, unreal, css)
	palSpec := DefaultSamplePalette("starter-pal", "Starter")
	if _, err := application.SavePalette(ctx, ws.Slug, palSpec.ID, palSpec); err != nil {
		t.Fatalf("SavePalette: %v", err)
	}
	palExp, err := application.ExportPalette(ctx, ws.Slug, palSpec.ID, ExportPaletteInput{
		Targets: []string{palette.TargetUnity, palette.TargetUnreal, palette.TargetCSS},
	})
	if err != nil || len(palExp.Artifacts) < 4 {
		t.Fatalf("ExportPalette multi-engine failed: res=%+v err=%v", palExp, err)
	}

	chromeSpec := uichrome.SampleChromeSpec("starter-ui", "Starter UI", "", "")
	if _, err := application.SaveUIChrome(ctx, ws.Slug, chromeSpec.ID, chromeSpec); err != nil {
		t.Fatalf("SaveUIChrome: %v", err)
	}
	uiExp, err := application.ExportUIChrome(ctx, ws.Slug, chromeSpec.ID, ExportUIChromeInput{
		Targets: []string{uichrome.TargetUnity, uichrome.TargetUnreal, uichrome.TargetCSS},
	})
	if err != nil || len(uiExp.Artifacts) < 3 {
		t.Fatalf("ExportUIChrome multi-engine failed: res=%+v err=%v", uiExp, err)
	}

	// 2. Sprite & Portrait & Audio multi-engine exports
	if _, err := application.CreateSampleSprite(ctx, ws.Slug, "hero-spr"); err != nil {
		t.Fatalf("CreateSampleSprite: %v", err)
	}
	sprExp, err := application.ExportSprite(ctx, ws.Slug, "hero-spr", ExportSpriteInput{
		Targets: []string{sprite.TargetGodot, sprite.TargetUnity, sprite.TargetTexturePacker},
	})
	if err != nil || len(sprExp.Artifacts) != 4 {
		t.Fatalf("ExportSprite failed: res=%+v err=%v", sprExp, err)
	}

	if _, err := application.CreateSamplePortrait(ctx, ws.Slug, "hero-port", "Hero"); err != nil {
		t.Fatalf("CreateSamplePortrait: %v", err)
	}
	portExp, err := application.ExportPortrait(ctx, ws.Slug, "hero-port", ExportPortraitInput{
		Targets:     []string{portrait.TargetGodot, portrait.TargetUnity, portrait.TargetUnreal},
		LayerFormat: "webp",
	})
	if err != nil || len(portExp.Artifacts) != 4 {
		t.Fatalf("ExportPortrait failed: res=%+v err=%v", portExp, err)
	}

	if _, err := application.CreateSampleAudioPack(ctx, ws.Slug, "sfx-pack", "SFX"); err != nil {
		t.Fatalf("CreateSampleAudioPack: %v", err)
	}
	audExp, err := application.ExportAudioPack(ctx, ws.Slug, "sfx-pack", ExportAudioPackInput{Target: "unity"})
	if err != nil || audExp.Loudness == nil || audExp.Target != "unity" {
		t.Fatalf("ExportAudioPack(unity) failed: res=%+v err=%v", audExp, err)
	}

	// 3. Tileset & Typography labs + CI integration
	tsDetail, err := application.CreateSampleTileset(ctx, ws.Slug, "meadow-ts", "Meadow")
	if err != nil || !tsDetail.Audit.Passed {
		t.Fatalf("CreateSampleTileset: detail=%+v err=%v", tsDetail, err)
	}
	tsExp, err := application.ExportTileset(ctx, ws.Slug, "meadow-ts", ExportTilesetInput{
		Targets: []string{tileset.TargetGodot, tileset.TargetUnity},
	})
	if err != nil || len(tsExp.Artifacts) != 2 {
		t.Fatalf("ExportTileset: res=%+v err=%v", tsExp, err)
	}

	tyDetail, err := application.CreateSampleTypography(ctx, ws.Slug, "hud-type", "HUD")
	if err != nil || !tyDetail.Audit.Passed {
		t.Fatalf("CreateSampleTypography: detail=%+v err=%v", tyDetail, err)
	}
	tyExp, err := application.ExportTypography(ctx, ws.Slug, "hud-type", ExportTypographyInput{
		Targets: []string{typography.TargetBMFont, typography.TargetGodot, typography.TargetUnity, typography.TargetCSS},
	})
	if err != nil || len(tyExp.Artifacts) != 5 {
		t.Fatalf("ExportTypography: res=%+v err=%v", tyExp, err)
	}

	// 4. Snapshots create, diff, rollback
	snap1, err := application.CreateSpecSnapshot(ctx, ws.Slug, DomainTileset, "meadow-ts", "v1 baseline", "tester")
	if err != nil || snap1.Version != 1 {
		t.Fatalf("CreateSpecSnapshot v1: %+v err=%v", snap1, err)
	}
	tsDetail.Spec.Name = "Meadow Modified"
	if _, err := application.SaveTileset(ctx, ws.Slug, "meadow-ts", tsDetail.Spec); err != nil {
		t.Fatalf("SaveTileset modified: %v", err)
	}
	diff, err := application.DiffSpecSnapshot(ctx, ws.Slug, snap1.ID, "")
	if err != nil || diff.Identical || diff.ChangeCount == 0 {
		t.Fatalf("DiffSpecSnapshot expected diff: %+v err=%v", diff, err)
	}
	rb, err := application.RollbackSpecSnapshot(ctx, ws.Slug, snap1.ID, "tester")
	if err != nil || rb.SafetySnapshot == nil {
		t.Fatalf("RollbackSpecSnapshot failed: %+v err=%v", rb, err)
	}
	reloaded, err := application.GetTileset(ctx, ws.Slug, "meadow-ts")
	if err != nil || reloaded.Spec.Name != "Meadow" {
		t.Fatalf("expected rolled-back name 'Meadow', got %q (err=%v)", reloaded.Spec.Name, err)
	}

	// 5. Offline Review Pack export + real 3-way divergence merge (strictest & incoming)
	if _, err := application.SaveAssetFeedback(ctx, ws.Slug, DomainPalette, palSpec.ID, palette.FeedbackRevise, "pack revise note", ""); err != nil {
		t.Fatalf("SaveAssetFeedback initial: %v", err)
	}
	packExp, err := application.ExportReviewPack(ctx, ws.Slug, ExportPackInput{IncludeBlobs: true})
	if err != nil {
		t.Fatalf("ExportReviewPack: %v", err)
	}
	if _, statErr := os.Stat(packExp.OutPath); statErr != nil {
		t.Fatalf("exported pack missing: %v", statErr)
	}
	// Identical local vs pack -> unchanged.
	sameRes, err := application.MergeReviewPack(ctx, ws.Slug, packExp.OutPath, "strictest")
	if err != nil {
		t.Fatalf("MergeReviewPack identical: %v", err)
	}
	if sameRes.ReviewsUnchanged == 0 || len(sameRes.Conflicts) != 0 {
		t.Fatalf("expected unchanged review when identical: %+v", sameRes)
	}
	// Mutate local to approved while pack has revise; under strictest, revise beats approved.
	if _, err := application.SaveAssetFeedback(ctx, ws.Slug, DomainPalette, palSpec.ID, palette.FeedbackApproved, "local approved", ""); err != nil {
		t.Fatalf("SaveAssetFeedback local: %v", err)
	}
	mergeRes, err := application.MergeReviewPack(ctx, ws.Slug, packExp.OutPath, "strictest")
	if err != nil {
		t.Fatalf("MergeReviewPack strictest: %v", err)
	}
	if mergeRes.ReviewsImported != 1 || len(mergeRes.Conflicts) != 1 || mergeRes.Conflicts[0].ResolvedStatus != palette.FeedbackRevise {
		t.Fatalf("expected strictest conflict resolving approved vs revise -> revise, got %+v", mergeRes)
	}
	// ImportReviewPack uses incoming strategy: mutate local to dropped, incoming revise wins.
	if _, err := application.SaveAssetFeedback(ctx, ws.Slug, DomainPalette, palSpec.ID, palette.FeedbackDropped, "local dropped", ""); err != nil {
		t.Fatalf("SaveAssetFeedback dropped: %v", err)
	}
	impRes, err := application.ImportReviewPack(ctx, ws.Slug, packExp.OutPath)
	if err != nil {
		t.Fatalf("ImportReviewPack: %v", err)
	}
	if impRes.ReviewsImported != 1 || len(impRes.Conflicts) != 1 || impRes.Conflicts[0].ResolvedStatus != palette.FeedbackRevise {
		t.Fatalf("expected incoming strategy to apply pack verdict revise, got %+v", impRes)
	}
}
