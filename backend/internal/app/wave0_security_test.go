// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/jobs"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func newWave0App(t *testing.T) (*App, *sqlite.Store, string, string) {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	tmp := t.TempDir()
	application := New(Config{
		Build: BuildInfo{Version: "0.12.0-test"},
		Paths: daemon.ResolvePaths(tmp, tmp),
		Store: st,
	})
	t.Cleanup(application.Close)

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "w0-sec",
		Name:          "Wave 0 Security",
		InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}
	return application, st, ws.Slug, wsDir
}

func waitForJobTerminal(t *testing.T, application *App, id string) jobs.Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		j, err := application.GetJob(context.Background(), id)
		if err != nil {
			t.Fatalf("GetJob(%s): %v", id, err)
		}
		if jobs.IsTerminalStatus(j.Status) {
			return j
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for job %s", id)
	return jobs.Job{}
}

func TestWave0ToolJobsJailScriptGateAndExtraArgs(t *testing.T) {
	application, _, slug, wsDir := newWave0App(t)
	strictCtx := WithStrictSlugLookup(context.Background())

	if err := os.WriteFile(filepath.Join(wsDir, "ok.gd"), []byte("extends SceneTree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "ok.py"), []byte("print('ok')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "scene.blend"), []byte("BLEND"), 0o600); err != nil {
		t.Fatal(err)
	}

	restore := adapters.SetToolExecHookForTest(adapters.ToolExecHook{
		LookPath: func(cands []string) string { return "/fake/" + cands[0] },
		CommandFunc: func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
			return exec.CommandContext(ctx, "go", "version")
		},
	})
	defer restore()

	rejectCases := []struct {
		name   string
		kind   string
		params map[string]any
		want   string
	}{
		{"godot script disabled by default", jobs.KindGodotHeadless, map[string]any{"mode": "script", "scriptPath": "ok.gd"}, "disabled"},
		{"godot scene traversal", jobs.KindGodotHeadless, map[string]any{"mode": "movie", "movieOut": "out.avi", "scenePath": "../outside.tscn"}, "escapes"},
		{"godot leading dash", jobs.KindGodotHeadless, map[string]any{"mode": "movie", "movieOut": "-evil.avi"}, "must not start with '-'"},
		{"godot unallowed extraArgs", jobs.KindGodotHeadless, map[string]any{"mode": "import", "extraArgs": []any{"--script", "ok.gd"}}, "disallowed"},
		{"blender pythonScript disabled by default", jobs.KindBlenderRender, map[string]any{"blendFile": "scene.blend", "pythonScript": "ok.py"}, "disabled"},
		{"blender blendFile traversal", jobs.KindBlenderRender, map[string]any{"blendFile": "../../etc/passwd"}, "escapes"},
		{"blender unallowed extraArgs", jobs.KindBlenderRender, map[string]any{"blendFile": "scene.blend", "extraArgs": []any{"--python-expr", "import os"}}, "disallowed"},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			j, err := application.SubmitJob(strictCtx, slug, jobs.SubmitRequest{
				Kind:   tc.kind,
				Params: tc.params,
			})
			if err != nil {
				t.Fatalf("SubmitJob: %v", err)
			}
			done := waitForJobTerminal(t, application, j.ID)
			if done.Status != jobs.StatusFailed || !strings.Contains(strings.ToLower(done.Error), strings.ToLower(tc.want)) {
				t.Fatalf("case %q: got status=%s err=%q, want failed containing %q", tc.name, done.Status, done.Error, tc.want)
			}
		})
	}

	// Explicit opt-in via GFORGE_ALLOW_TOOL_SCRIPTS=true allows jailed workspace scripts.
	t.Setenv("GFORGE_ALLOW_TOOL_SCRIPTS", "true")
	jOK, err := application.SubmitJob(strictCtx, slug, jobs.SubmitRequest{
		Kind:   jobs.KindBlenderRender,
		Params: map[string]any{"blendFile": "scene.blend", "pythonScript": "ok.py"},
	})
	if err != nil {
		t.Fatalf("SubmitJob opted-in blender: %v", err)
	}
	doneOK := waitForJobTerminal(t, application, jOK.ID)
	if doneOK.Status != jobs.StatusSucceeded {
		t.Fatalf("expected opted-in blender script to succeed, got %+v", doneOK)
	}
}

func TestWave0StrictContextPropagatesToAudioRenderJob(t *testing.T) {
	application, _, slug, _ := newWave0App(t)
	ctx := context.Background()
	if _, err := application.CreateSampleAudioPack(ctx, slug, "sfx-jail", "SFX Jail"); err != nil {
		t.Fatalf("CreateSampleAudioPack: %v", err)
	}

	outsideDir := t.TempDir()
	strictCtx := WithStrictSlugLookup(ctx)
	for _, badSource := range []string{outsideDir, "../outside", "/etc"} {
		for _, exportFlag := range []bool{false, true} {
			j, err := application.SubmitJob(strictCtx, slug, jobs.SubmitRequest{
				Kind:     jobs.KindAudioRender,
				TargetID: "sfx-jail",
				Params: map[string]any{
					"sourcesDir": badSource,
					"export":     exportFlag,
				},
			})
			if err != nil {
				t.Fatalf("SubmitJob(source=%q export=%v): %v", badSource, exportFlag, err)
			}
			done := waitForJobTerminal(t, application, j.ID)
			if done.Status != jobs.StatusFailed || !strings.Contains(done.Error, "escapes workspace root") {
				t.Fatalf("audio_render export=%v with sourcesDir=%q: got status=%s err=%q, want path escape error", exportFlag, badSource, done.Status, done.Error)
			}
		}
	}
}

func makeOversizedPNGHeader(width, height uint32) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], width)
	binary.BigEndian.PutUint32(ihdr[4:8], height)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // RGBA
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(ihdr)))
	buf.Write(lenBuf[:])
	buf.WriteString("IHDR")
	buf.Write(ihdr[:])
	crc := crc32.ChecksumIEEE(append([]byte("IHDR"), ihdr[:]...))
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], crc)
	buf.Write(crcBuf[:])
	return buf.Bytes()
}

func TestWave0ResolvedConfigStoreURIValidationAndImageDecompressionCap(t *testing.T) {
	application, _, slug, wsDir := newWave0App(t)
	strictCtx := WithStrictSlugLookup(context.Background())

	// 1. Disallowed preview/review store URIs inside gforge.toml MUST be rejected under strict context.
	cfg, err := workspace.LoadConfig(wsDir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	cfg.SchemaVersion = 2
	cfg.Preview = &workspace.PreviewStoreConfig{Store: "http://169.254.169.254/latest"}
	cfg.Review = &workspace.ReviewStoreConfig{Store: "file:///etc/passwd"}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if _, _, err := application.OpenBlobStore(strictCtx, wsDir, ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected OpenBlobStore to reject gforge.toml http:// URI under strict ctx, got %v", err)
	}
	if _, _, err := application.OpenReviewStore(strictCtx, slug, wsDir, ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected OpenReviewStore to reject gforge.toml file:// URI under strict ctx, got %v", err)
	}

	// 2. Oversized 20000x20000 PNG IHDR bomb rejected across all 4 decoders without OOM.
	bomb := makeOversizedPNGHeader(20000, 20000)
	if _, _, err := palette.ExtractFromImageBytes("b1", "B1", "bomb.png", bomb, 8); err == nil {
		t.Fatal("palette.ExtractFromImageBytes must reject 20000x20000 image")
	}
	if _, err := sprite.DecodePNG(bomb); err == nil {
		t.Fatal("sprite.DecodePNG must reject 20000x20000 PNG")
	}
	vfxRep, err := mediaqa.AuditVfxManifest(mediaqa.VfxPreviewManifest{
		SchemaVersion: 1,
		ID:            "vfx-bomb",
		Name:          "Bomb",
		Specimens:     []mediaqa.VfxSpecimenSpec{{Key: "s1", Name: "S1", Category: "vfx", Path: "s1.png"}},
	}, map[string][]byte{"s1": bomb})
	if err != nil {
		t.Fatalf("AuditVfxManifest unexpected top-level err: %v", err)
	}
	if vfxRep.Passed || vfxRep.FailCount == 0 {
		t.Fatalf("AuditVfxManifest must fail oversized PNG specimen, got %+v", vfxRep)
	}
	if _, err := application.ImportSprite(context.Background(), slug, ImportSpriteInput{
		ID:         "bomb-spr",
		Mode:       SpriteImportRaw,
		DataBase64: base64.StdEncoding.EncodeToString(bomb),
	}); err == nil {
		t.Fatal("ImportSprite must reject 20000x20000 image")
	}
}

func TestWave0ReviewPackTamperedManifestAndThreadOwnership(t *testing.T) {
	application, st, slug, wsDir := newWave0App(t)
	ctx := context.Background()

	// Seed a second workspace with an annotation to ensure cross-workspace reply injection is blocked.
	ws2Dir := t.TempDir()
	ws2, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
		Path: ws2Dir, Slug: "other-ws", Name: "Other WS", InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("register ws2: %v", err)
	}
	otherAnn, err := st.CreateReviewAnnotation(ctx, store.ReviewAnnotationRecord{
		ID:            "ann-owned-by-other",
		WorkspaceSlug: ws2.Slug,
		Domain:        DomainPalette,
		TargetID:      "p1",
		Author:        "other",
		Kind:          "pin",
		Body:          "private",
	})
	if err != nil {
		t.Fatalf("seed other annotation: %v", err)
	}

	if _, err := application.SaveAssetFeedback(ctx, slug, DomainPalette, "p1", palette.FeedbackRevise, "check", ""); err != nil {
		t.Fatalf("SaveAssetFeedback: %v", err)
	}
	exp, err := application.ExportReviewPack(ctx, slug, ExportPackInput{})
	if err != nil {
		t.Fatalf("ExportReviewPack: %v", err)
	}

	// Tamper reviews_bundle.json inside the zip without updating pack_manifest.json.
	tamperedPath := filepath.Join(wsDir, "exports", "gforge", "tampered.gforge-pack.zip")
	rawOrig, err := os.ReadFile(exp.OutPath)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(rawOrig), int64(len(rawOrig)))
	if err != nil {
		t.Fatal(err)
	}
	var outBuf bytes.Buffer
	zw := zip.NewWriter(&outBuf)
	for _, f := range zr.File {
		rc, _ := f.Open()
		var data bytes.Buffer
		_, _ = data.ReadFrom(rc)
		_ = rc.Close()
		w, _ := zw.Create(f.Name)
		if f.Name == "reviews_bundle.json" {
			_, _ = w.Write(bytes.ReplaceAll(data.Bytes(), []byte("check"), []byte("tampered")))
		} else {
			_, _ = w.Write(data.Bytes())
		}
	}
	_ = zw.Close()
	if err := os.WriteFile(tamperedPath, outBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := application.MergeReviewPack(ctx, slug, tamperedPath, "incoming"); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected tampered review pack to fail checksum verification, got err=%v", err)
	}

	// Cross-workspace thread ownership check in mergePackThreads.
	annAdded, repAdded := application.mergePackThreads(ctx, slug, nil, []store.ReviewReplyRecord{
		{ID: "rep-inject", AnnotationID: otherAnn.ID, Author: "attacker", Body: "injected"},
	})
	if annAdded != 0 || repAdded != 0 {
		t.Fatalf("expected cross-workspace reply injection to be blocked, got ann=%d rep=%d", annAdded, repAdded)
	}
}

func TestWave0FailClosedGCGraceWindowAndBatchPagination(t *testing.T) {
	application, st, slug, wsDir := newWave0App(t)
	ctx := context.Background()

	// Store an unreferenced orphan blob.
	_, orphan := application.PutWorkspaceBlob(ctx, slug, wsDir, []byte("orphan-bytes-w0"), "orphan.png", "image/png")
	if orphan.SHA256 == "" {
		t.Fatal("failed to put orphan blob")
	}

	// 1. Default 5m grace window protects freshly-put orphan blobs from deletion.
	graceRes, err := application.RunWorkspaceGC(ctx, slug, GCOptions{DryRun: false})
	if err != nil {
		t.Fatalf("RunWorkspaceGC with default grace window: %v", err)
	}
	if len(graceRes.DeletedBlobs) != 0 {
		t.Fatalf("expected fresh blob to be protected by 5m grace window, deleted=%v", graceRes.DeletedBlobs)
	}

	// 2. Pagination past 500 staged batches keeps batch #505's blob referenced.
	_, keptBlob := application.PutWorkspaceBlob(ctx, slug, wsDir, []byte("batch-505-blob"), "b505.png", "image/png")
	for i := range 505 {
		batch := blobstore.StagedBatch{
			ID:        fmt.Sprintf("batch-%04d", i),
			ProjectID: slug,
			Domain:    DomainMediaQA,
			Title:     "Batch",
			Origin:    "test",
			StoreURI:  blobstore.DefaultURI,
			CreatedAt: time.Now().UTC().Add(-time.Duration(i) * time.Second),
		}
		if i == 504 {
			batch.Items = []blobstore.StagedItem{{ID: "item-505", Name: "b505.png", SHA256: keptBlob.SHA256}}
		}
		raw, _ := json.Marshal(batch)
		if _, err := st.UpsertStagedBatch(ctx, store.StagedBatchRecord{
			ID:           batch.ID,
			ProjectID:    slug,
			Domain:       DomainMediaQA,
			Title:        batch.Title,
			Origin:       batch.Origin,
			StoreURI:     batch.StoreURI,
			ManifestJSON: string(raw),
			CreatedAt:    batch.CreatedAt,
		}); err != nil {
			t.Fatalf("seed staged batch %d: %v", i, err)
		}
	}

	zeroGrace := time.Duration(0)
	// 3. Corrupt staged batch manifest causes fail-closed GC abort with 0 deletions!
	if _, err := st.UpsertStagedBatch(ctx, store.StagedBatchRecord{
		ID:           "batch-corrupt",
		ProjectID:    slug,
		Domain:       DomainMediaQA,
		Title:        "Corrupt",
		Origin:       "test",
		StoreURI:     blobstore.DefaultURI,
		ManifestJSON: "{not-valid-json",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed corrupt batch: %v", err)
	}
	if _, err := application.RunWorkspaceGC(ctx, slug, GCOptions{DryRun: false, GraceWindow: &zeroGrace}); err == nil {
		t.Fatal("expected GC to fail closed on corrupt staged batch manifest")
	}
	// Verify orphan blob STILL exists (0 deletions occurred on error!).
	bs, _, err := application.OpenBlobStore(ctx, wsDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, exists, _ := bs.Stat(ctx, orphan.SHA256); !exists {
		t.Fatal("fail-closed GC must not delete any blobs when collection errors")
	}

	// Repair the corrupt batch -> GC deletes orphan while preserving batch #505's blob!
	if _, err := st.UpsertStagedBatch(ctx, store.StagedBatchRecord{
		ID:           "batch-corrupt",
		ProjectID:    slug,
		Domain:       DomainMediaQA,
		Title:        "Fixed",
		Origin:       "test",
		StoreURI:     blobstore.DefaultURI,
		ManifestJSON: `{"id":"batch-corrupt","items":[]}`,
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	gcRes, err := application.RunWorkspaceGC(ctx, slug, GCOptions{DryRun: false, GraceWindow: &zeroGrace})
	if err != nil {
		t.Fatalf("RunWorkspaceGC after repair: %v", err)
	}
	if len(gcRes.DeletedBlobs) != 1 || gcRes.DeletedBlobs[0] != orphan.SHA256 {
		t.Fatalf("expected only orphan blob %s deleted, got %v", orphan.SHA256, gcRes.DeletedBlobs)
	}
	if _, exists, _ := bs.Stat(ctx, keptBlob.SHA256); !exists {
		t.Fatalf("expected blob from staged batch #505 (%s) to survive GC", keptBlob.SHA256)
	}
}
