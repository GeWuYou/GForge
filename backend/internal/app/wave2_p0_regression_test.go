// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/budgets"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/jobs"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func TestWave2P0SecurityAndIntegrityRegressions(t *testing.T) {
	ctx := context.Background()
	application, _, slug, wsDir := newWave0App(t)

	// 1. P0 #4: Registration symlink escape with non-existent leaf directory must be rejected.
	allowedParent := t.TempDir()
	outsideTarget := t.TempDir()
	symlinkOutside := filepath.Join(allowedParent, "link-outside")
	if err := os.Symlink(outsideTarget, symlinkOutside); err == nil {
		t.Setenv("GFORGE_ALLOWED_WORKSPACE_ROOTS", allowedParent)
		if _, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
			Path:          filepath.Join(symlinkOutside, "new-nested-dir"),
			InitIfMissing: true,
		}); !errors.Is(err, domain.ErrPathEscape) {
			t.Fatalf("expected symlinked non-existent leaf outside allowed root to be rejected with ErrPathEscape, got %v", err)
		}
		// Also reject dangling symlinks pointing outside the allowed root.
		danglingOutside := filepath.Join(allowedParent, "link-dangling")
		if dErr := os.Symlink(filepath.Join(outsideTarget, "missing-dir"), danglingOutside); dErr == nil {
			if _, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
				Path:          filepath.Join(danglingOutside, "leaf"),
				InitIfMissing: true,
			}); !errors.Is(err, domain.ErrPathEscape) {
				t.Fatalf("expected dangling symlink outside allowed root to be rejected with ErrPathEscape, got %v", err)
			}
		}
		t.Setenv("GFORGE_ALLOWED_WORKSPACE_ROOTS", "")
	}

	// 2. P0 #5: BatchSaveAssetFeedback preserves existing annotations in FileStore.
	rs, _, err := application.OpenReviewStore(ctx, slug, wsDir, "")
	if err != nil {
		t.Fatalf("OpenReviewStore: %v", err)
	}
	if _, err := rs.Upsert(ctx, reviewstore.ReviewRecord{
		ProjectID:  slug,
		Domain:     DomainPalette,
		RelAssetID: "p-ann",
		Status:     "pending",
		Annotations: []reviewstore.ReviewAnnotation{{
			ID:        "ann-1",
			Body:      "Keep this annotation!",
			CreatedAt: time.Now().UTC(),
		}},
	}); err != nil {
		t.Fatalf("seed review with annotation: %v", err)
	}
	saved, err := application.BatchSaveAssetFeedback(ctx, slug, []BatchFeedbackItem{{
		Domain:   DomainPalette,
		TargetID: "p-ann",
		Status:   "revise",
		Notes:    "Batch update",
	}}, "")
	if err != nil || len(saved) != 1 || len(saved[0].Annotations) != 1 || saved[0].Annotations[0].ID != "ann-1" {
		t.Fatalf("expected BatchSaveAssetFeedback to preserve existing annotations, got err=%v saved=%+v", err, saved)
	}

	// 3. P0 #6: PackSpriteAtlas rejects path-traversal atlasID.
	if _, err := application.PackSpriteAtlas(ctx, slug, PackSpriteAtlasInput{
		AtlasID:   "../../../.gforge/palettes/evil",
		SpriteIDs: []string{"x"},
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected invalid atlasID to fail with ErrInvalidInput, got %v", err)
	}

	// 4. P1 #12: Typography with missing FontPath returns explicit error (no silent fallback).
	typoDetail, err := application.CreateSampleTypography(ctx, slug, "typo-missing-font", "Missing Font")
	if err != nil {
		t.Fatalf("CreateSampleTypography: %v", err)
	}
	typoDetail.Spec.FontPath = "fonts/does-not-exist.ttf"
	if _, err := application.SaveTypography(ctx, slug, typoDetail.Spec.ID, typoDetail.Spec); err != nil {
		t.Fatalf("SaveTypography: %v", err)
	}
	if _, err := application.ExportTypography(ctx, slug, typoDetail.Spec.ID, ExportTypographyInput{
		Targets: []string{"bmfont"},
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected missing fontPath to fail ExportTypography with ErrInvalidInput, got %v", err)
	}

	// 5. P1 #13: Declared missing goldenPath fails VFX_PERCEPTUAL in CI.
	vfxDetail, err := application.CreateSampleVfxManifest(ctx, slug, "vfx-missing-golden", "Missing Golden")
	if err != nil {
		t.Fatalf("CreateSampleVfxManifest: %v", err)
	}
	vfxManifest, vfxImgs, _, err := workspace.LoadVfxManifest(wsDir, vfxDetail.Manifest.ID)
	if err != nil {
		t.Fatalf("LoadVfxManifest: %v", err)
	}
	vfxManifest.Specimens[0].GoldenPath = "goldens/nonexistent.png"
	if _, err := workspace.SaveVfxManifest(wsDir, vfxManifest, vfxImgs); err != nil {
		t.Fatalf("SaveVfxManifest: %v", err)
	}
	ciRep, err := application.RunWorkspaceCI(ctx, slug, CIOptions{Domains: []string{DomainMediaQA}})
	if err != nil {
		t.Fatalf("RunWorkspaceCI: %v", err)
	}
	foundPerceptualFail := false
	for _, f := range ciRep.Findings {
		if f.RuleID == mediaqa.GateVFXPerceptual {
			foundPerceptualFail = true
			break
		}
	}
	if !foundPerceptualFail {
		t.Fatalf("expected CI to emit VFX_PERCEPTUAL failure for missing goldenPath, got findings=%+v", ciRep.Findings)
	}

	// 6. P2 Budgets: etc2_rgba is 8 BPP and BUD003/BUD004 carry Domain="workspace".
	if bpp := budgets.BitsPerPixel("etc2_rgba"); bpp != 8.0 {
		t.Fatalf("expected etc2_rgba=8.0 BPP, got %.1f", bpp)
	}
	bRep := budgets.Evaluate(slug, budgets.DefaultConfig(), nil, nil)
	for _, f := range bRep.Findings {
		if (f.Gate == budgets.GateBUD003 || f.Gate == budgets.GateBUD004) && f.Domain != "workspace" {
			t.Fatalf("expected %s to have Domain=workspace, got %q", f.Gate, f.Domain)
		}
	}

	// 7. P1 #8: Job Runner recovers panics and marks job failed without crashing daemon.
	application.jobRunner.Register(jobs.KindAudioRender, func(_ context.Context, _ jobs.SubmitRequest, _ *jobs.Handle) (any, error) {
		panic("simulated worker panic")
	})
	submitted, err := application.jobRunner.Submit(ctx, jobs.SubmitRequest{
		WorkspaceSlug: slug,
		Kind:          jobs.KindAudioRender,
		TargetID:      "panic-test",
	})
	if err != nil {
		t.Fatalf("Submit panic job: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		j, gErr := application.jobRunner.Get(ctx, submitted.ID)
		if gErr == nil && j.Status == jobs.StatusFailed && strings.Contains(j.Error, "panicked") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	finalJob, err := application.jobRunner.Get(ctx, submitted.ID)
	if err != nil || finalJob.Status != jobs.StatusFailed || !strings.Contains(finalJob.Error, "panicked") {
		t.Fatalf("expected panicked job to end failed, got err=%v job=%+v", err, finalJob)
	}

	// 8. Decision 4A: Export pack and re-import via ImportReviewPackBytes / MergeReviewPackBytes.
	expPack, err := application.ExportReviewPack(ctx, slug, ExportPackInput{})
	if err != nil {
		t.Fatalf("ExportReviewPack: %v", err)
	}
	packBytes, err := os.ReadFile(expPack.OutPath)
	if err != nil {
		t.Fatalf("read exported pack: %v", err)
	}
	impRes, err := application.ImportReviewPackBytes(ctx, slug, "uploaded.gforge-pack.zip", packBytes)
	if err != nil || impRes.Strategy != "incoming" {
		t.Fatalf("ImportReviewPackBytes failed: err=%v res=%+v", err, impRes)
	}
	mergeRes, err := application.MergeReviewPackBytes(ctx, slug, "uploaded.gforge-pack.zip", packBytes, "strictest")
	if err != nil || mergeRes.Strategy != "strictest" {
		t.Fatalf("MergeReviewPackBytes failed: err=%v res=%+v", err, mergeRes)
	}
	// Ensure multipart helper compiles cleanly (smoke check).
	var mbuf bytes.Buffer
	mw := multipart.NewWriter(&mbuf)
	w, _ := mw.CreateFormFile("file", "test.gforge-pack.zip")
	_, _ = w.Write(packBytes)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+slug+"/packs/import/upload", &mbuf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if req.ContentLength <= 0 {
		t.Fatal("expected non-empty multipart upload request")
	}
}
