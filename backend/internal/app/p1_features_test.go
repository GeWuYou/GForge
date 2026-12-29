// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func newP1TestApp(t *testing.T) (*app.App, string) {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	broker := realtime.NewBroker(realtime.WithCoalesceWindow(10 * time.Millisecond))
	t.Cleanup(broker.Close)
	application := app.New(app.Config{
		Build:  app.BuildInfo{Version: "v0.11.0-test"},
		Paths:  daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store:  st,
		Broker: broker,
	})
	t.Cleanup(application.Close)

	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "p1-ws", Name: "P1 Test WS", Engine: "godot4", InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}
	return application, wsDir
}

func TestGraphBrokenRefsStaleExportsGCAndCISARIFJUnit(t *testing.T) {
	ctx := context.Background()
	application, wsDir := newP1TestApp(t)

	// Create valid palette + UI chrome with broken palette ref + exported palette + orphan export file.
	if _, err := application.SavePalette(ctx, "p1-ws", "world", app.DefaultSamplePalette("world", "World")); err != nil {
		t.Fatalf("save palette: %v", err)
	}
	if _, err := application.ExportPalette(ctx, "p1-ws", "world", app.ExportPaletteInput{Targets: []string{"ramp"}}); err != nil {
		t.Fatalf("export palette: %v", err)
	}
	if _, err := application.CreateSampleUIChrome(ctx, "p1-ws", "hud", "HUD", "missing-palette", "meadow"); err != nil {
		t.Fatalf("create ui chrome: %v", err)
	}

	// Write an orphan file into exports/gforge.
	orphanPath := filepath.Join(wsDir, "exports", "gforge", "orphan.txt")
	if err := os.MkdirAll(filepath.Dir(orphanPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(orphanPath, []byte("orphan"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Build dependency graph and verify broken ref + orphan file detection.
	gRep, err := application.GetWorkspaceGraph(ctx, "p1-ws")
	if err != nil {
		t.Fatalf("get graph: %v", err)
	}
	if gRep.Stats.BrokenCount == 0 {
		t.Fatalf("expected broken ref for missing-palette, got %+v", gRep)
	}
	if len(gRep.OrphanFiles) == 0 {
		t.Fatalf("expected orphan file detection, got %+v", gRep.OrphanFiles)
	}
	if dot := gRep.ToDOT(); !strings.Contains(dot, "digraph gforge_assets") {
		t.Fatalf("unexpected DOT output: %s", dot)
	}

	// Unified CI must detect broken ref and emit valid SARIF 2.1, JUnit XML, and GitHub annotations.
	ciRep, err := application.RunWorkspaceCI(ctx, "p1-ws", app.CIOptions{})
	if err != nil {
		t.Fatalf("run ci: %v", err)
	}
	if ciRep.Passed || ciRep.ErrorCount == 0 {
		t.Fatalf("expected CI failure on broken palette ref, got %+v", ciRep)
	}

	sarifBytes, err := app.FormatCISARIF(ciRep, "v0.11.0-test")
	if err != nil {
		t.Fatalf("format sarif: %v", err)
	}
	var sarifDoc struct {
		Version string `json:"version"`
		Runs    []struct {
			Results []map[string]any `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(sarifBytes, &sarifDoc); err != nil {
		t.Fatalf("invalid sarif json: %v", err)
	}
	if sarifDoc.Version != "2.1.0" || len(sarifDoc.Runs) != 1 || len(sarifDoc.Runs[0].Results) == 0 {
		t.Fatalf("unexpected sarif doc: %s", string(sarifBytes))
	}

	junitBytes, err := app.FormatCIJUnit(ciRep)
	if err != nil {
		t.Fatalf("format junit: %v", err)
	}
	var junitCheck struct {
		Tests    int `xml:"tests,attr"`
		Failures int `xml:"failures,attr"`
	}
	if err := xml.Unmarshal(junitBytes, &junitCheck); err != nil {
		t.Fatalf("invalid junit xml: %v\n%s", err, string(junitBytes))
	}
	if junitCheck.Failures == 0 {
		t.Fatalf("expected junit failures > 0, got %+v", junitCheck)
	}

	gh := app.FormatCIGitHub(ciRep)
	if !strings.Contains(gh, "::error ") {
		t.Fatalf("expected ::error GitHub annotation, got: %s", gh)
	}

	// Test CAS GC: store one unreferenced blob and one staged blob.
	_, orphanBlob := application.PutWorkspaceBlob(ctx, "p1-ws", wsDir, []byte("unreferenced-preview-bytes"), "old.png", "image/png")
	if orphanBlob.SHA256 == "" {
		t.Fatal("expected orphan blob to be stored")
	}
	stageFile := filepath.Join(wsDir, "candidate.png")
	var pbuf bytes.Buffer
	_ = png.Encode(&pbuf, image.NewNRGBA(image.Rect(0, 0, 8, 8)))
	if err := os.WriteFile(stageFile, pbuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := application.StageAssets(ctx, "p1-ws", app.StageAssetsInput{
		Domain: app.DomainSprite, Files: []string{stageFile},
	}); err != nil {
		t.Fatalf("stage asset: %v", err)
	}

	zeroGrace := time.Duration(0)
	dryGC, err := application.RunWorkspaceGC(ctx, "p1-ws", app.GCOptions{DryRun: true, GraceWindow: &zeroGrace})
	if err != nil {
		t.Fatalf("gc dry-run: %v", err)
	}
	if !dryGC.DryRun || dryGC.OrphanBlobs < 1 || dryGC.ReferencedBlobs < 1 {
		t.Fatalf("unexpected dry-run gc result: %+v", dryGC)
	}
	execGC, err := application.RunWorkspaceGC(ctx, "p1-ws", app.GCOptions{DryRun: false, GraceWindow: &zeroGrace})
	if err != nil {
		t.Fatalf("gc execute: %v", err)
	}
	if execGC.DryRun || len(execGC.DeletedBlobs) < 1 {
		t.Fatalf("expected orphan blobs deleted, got %+v", execGC)
	}
	afterGC, err := application.RunWorkspaceGC(ctx, "p1-ws", app.GCOptions{DryRun: true, GraceWindow: &zeroGrace})
	if err != nil {
		t.Fatalf("gc recheck: %v", err)
	}
	if afterGC.OrphanBlobs != 0 {
		t.Fatalf("expected 0 orphan blobs after gc execute, got %+v", afterGC)
	}
}

func TestThreadedReviewsPolicyGateAndSixLabCRUD(t *testing.T) {
	ctx := context.Background()
	application, wsDir := newP1TestApp(t)

	// Enable blockApproveOnGateFail in gforge.toml v2.
	cfg := workspace.Config{
		SchemaVersion: 2,
		Project:       workspace.ProjectConfig{ID: "p1-ws", Name: "P1 Test WS", Engine: "godot4"},
		Review:        &workspace.ReviewStoreConfig{BlockApproveOnGateFail: true},
		Paths:         workspace.PathsConfig{Palettes: ".gforge/palettes", Exports: "exports/gforge", References: ".gforge/references"},
	}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatalf("save v2 config: %v", err)
	}

	// Create a deliberately failing palette (low contrast text vs panel) to trigger policy gate.
	badPal := app.DefaultSamplePalette("bad-pal", "Bad Contrast")
	badPal.Biomes[0].Anchors.UISurface.L = 0.30
	badPal.Biomes[0].Anchors.UIText.L = 0.31
	if _, err := application.SavePalette(ctx, "p1-ws", "bad-pal", badPal); err != nil {
		t.Fatalf("save bad palette: %v", err)
	}

	// Approval without force MUST be blocked with domain.ErrConflict.
	if _, err := application.SaveAssetFeedback(ctx, "p1-ws", app.DomainPalette, "bad-pal", palette.FeedbackApproved, "ship it", ""); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict when approving gate-failing asset, got %v", err)
	}

	// Explicit force override succeeds.
	saved, err := application.SaveAssetFeedbackWithOptions(ctx, "p1-ws", app.DomainPalette, "bad-pal", palette.FeedbackApproved, "forced", "", app.SaveFeedbackOptions{
		ForceApprove: true,
	})
	if err != nil || saved.Status != palette.FeedbackApproved {
		t.Fatalf("expected forced approval to succeed, got saved=%+v err=%v", saved, err)
	}

	// Add typed pin annotation, reply, and resolve.
	ann, err := application.AddReviewAnnotation(ctx, "p1-ws", app.DomainPalette, "bad-pal", app.AddAnnotationInput{
		Author: "lead",
		Kind:   "pin",
		Coords: &reviewstore.AnnotationCoords{X: 0.4, Y: 0.6},
		Body:   "Contrast fails WCAG AA",
	})
	if err != nil || ann.ID == "" {
		t.Fatalf("add annotation: %v", err)
	}
	reply, err := application.ReplyReviewAnnotation(ctx, "p1-ws", app.DomainPalette, "bad-pal", ann.ID, app.ReplyAnnotationInput{
		Author: "artist",
		Body:   "Lightened UI text to ivory",
	})
	if err != nil || reply.ID == "" {
		t.Fatalf("reply annotation: %v", err)
	}
	resolved, err := application.ResolveReviewAnnotation(ctx, "p1-ws", app.DomainPalette, "bad-pal", ann.ID, true, "")
	if err != nil || !resolved.Resolved || len(resolved.Replies) != 1 {
		t.Fatalf("resolve annotation: got %+v err=%v", resolved, err)
	}

	// 6-Lab CRUD: duplicate, rename, tag, and delete across labs.
	if _, err := application.CreateSampleUIChrome(ctx, "p1-ws", "ui-orig", "UI Orig", "", ""); err != nil {
		t.Fatalf("create sample ui: %v", err)
	}
	if _, err := application.DuplicateAsset(ctx, "p1-ws", app.DomainUIChrome, "ui-orig", "ui-copy", "UI Copy"); err != nil {
		t.Fatalf("duplicate ui: %v", err)
	}
	if _, err := application.RenameAsset(ctx, "p1-ws", app.DomainUIChrome, "ui-copy", "ui-renamed", "UI Renamed"); err != nil {
		t.Fatalf("rename ui: %v", err)
	}
	tagged, err := application.SetAssetTags(ctx, "p1-ws", app.DomainUIChrome, "ui-renamed", []string{"hud", "gold"}, "combat")
	if err != nil || len(tagged.Tags) != 2 || tagged.Collection != "combat" {
		t.Fatalf("set tags: %+v err=%v", tagged, err)
	}
	tagList, err := application.ListAssetTags(ctx, "p1-ws", app.DomainUIChrome, "gold", "combat")
	if err != nil || len(tagList) != 1 {
		t.Fatalf("list tags: %+v err=%v", tagList, err)
	}
	if err := application.DeleteUIChrome(ctx, "p1-ws", "ui-renamed"); err != nil {
		t.Fatalf("delete ui: %v", err)
	}
	// Verify Sprite/Audio/Portrait/VFX/Trailer CRUD delete smoke.
	if _, err := application.CreateSampleSprite(ctx, "p1-ws", "hero-crud"); err != nil {
		t.Fatalf("sample sprite: %v", err)
	}
	if err := application.DeleteSprite(ctx, "p1-ws", "hero-crud"); err != nil {
		t.Fatalf("delete sprite: %v", err)
	}
	if _, err := application.CreateSampleAudioPack(ctx, "p1-ws", "sfx-crud", "SFX"); err != nil {
		t.Fatalf("sample audio: %v", err)
	}
	if err := application.DeleteAudioPack(ctx, "p1-ws", "sfx-crud"); err != nil {
		t.Fatalf("delete audio: %v", err)
	}
	if _, err := application.CreateSamplePortrait(ctx, "p1-ws", "port-crud", "Port"); err != nil {
		t.Fatalf("sample portrait: %v", err)
	}
	if err := application.DeletePortrait(ctx, "p1-ws", "port-crud"); err != nil {
		t.Fatalf("delete portrait: %v", err)
	}
	if _, err := application.CreateSampleVfxManifest(ctx, "p1-ws", "vfx-crud", "VFX"); err != nil {
		t.Fatalf("sample vfx: %v", err)
	}
	if err := application.DeleteVfxManifest(ctx, "p1-ws", "vfx-crud"); err != nil {
		t.Fatalf("delete vfx: %v", err)
	}
	if _, err := application.CreateSampleTrailerManifest(ctx, "p1-ws", "trl-crud", "Trailer"); err != nil {
		t.Fatalf("sample trailer: %v", err)
	}
	if err := application.DeleteTrailerManifest(ctx, "p1-ws", "trl-crud"); err != nil {
		t.Fatalf("delete trailer: %v", err)
	}

	// Verify read-only GetUIChrome reuses existing blobs without error and ListUIChromes uses audit_cache.
	if _, err := application.GetUIChrome(ctx, "p1-ws", "ui-orig"); err != nil {
		t.Fatalf("get ui-orig 1: %v", err)
	}
	if _, err := application.GetUIChrome(ctx, "p1-ws", "ui-orig"); err != nil {
		t.Fatalf("get ui-orig 2: %v", err)
	}
	if list, err := application.ListUIChromes(ctx, "p1-ws"); err != nil || len(list) != 1 {
		t.Fatalf("list ui chromes: %+v err=%v", list, err)
	}

	_ = uichrome.TargetAll
	_ = color.NRGBA{}
}
