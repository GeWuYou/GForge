// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
)

func TestWave4PruneBuildCacheDefaultsDryRunTrue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	srv, application, slug, _ := newTestHandlerServer(t)
	ctx := context.Background()

	// Populate build cache with at least one real entry and blob.
	pal := app.DefaultSamplePalette("prune-pal", "Prune Palette")
	if _, err := application.SavePalette(ctx, slug, pal.ID, pal); err != nil {
		t.Fatalf("SavePalette: %v", err)
	}
	buildRes, err := application.RunWorkspaceBuild(ctx, slug, app.RunBuildInput{})
	if err != nil {
		t.Fatalf("RunWorkspaceBuild: %v", err)
	}
	if !buildRes.Passed || buildRes.Executed == 0 {
		t.Fatalf("expected executed build step, got %+v", buildRes)
	}
	beforeStatus, err := application.GetBuildCacheStatus(ctx, slug)
	if err != nil {
		t.Fatalf("GetBuildCacheStatus before: %v", err)
	}
	if beforeStatus.Stats.EntryCount == 0 || beforeStatus.Stats.BlobCount == 0 {
		t.Fatalf("expected populated build cache before prune, got %+v", beforeStatus.Stats)
	}

	router := gin.New()
	generated.RegisterHandlers(router, generated.NewStrictHandler(srv, nil))

	postPrune := func(rawBody string) generated.BuildCachePruneResponse {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+slug+"/cache/prune", bytes.NewBufferString(rawBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /cache/prune body=%s: status=%d body=%s", rawBody, rec.Code, rec.Body.String())
		}
		var out generated.BuildCachePruneResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode BuildCachePruneResponse: %v", err)
		}
		return out
	}

	// 1. Empty JSON object {} must default dryRun=true and delete 0 blobs/entries.
	emptyResp := postPrune(`{}`)
	if !emptyResp.Report.DryRun {
		t.Fatalf("expected omitted dryRun ({}) to default to dryRun=true, got %+v", emptyResp.Report)
	}
	if emptyResp.Report.BlobsRemoved != 0 || emptyResp.Report.EntriesRemoved != 0 {
		t.Fatalf("expected {} prune to report 0 removals, got %+v", emptyResp.Report)
	}

	// 2. Over-budget request with omitted dryRun must still default dryRun=true and preserve disk cache.
	budgetDryResp := postPrune(`{"maxBytes":1}`)
	if !budgetDryResp.Report.DryRun {
		t.Fatalf("expected {\"maxBytes\":1} to default dryRun=true, got %+v", budgetDryResp.Report)
	}
	afterDryStatus, err := application.GetBuildCacheStatus(ctx, slug)
	if err != nil {
		t.Fatalf("GetBuildCacheStatus after dry-run: %v", err)
	}
	if afterDryStatus.Stats.EntryCount != beforeStatus.Stats.EntryCount || afterDryStatus.Stats.BlobCount != beforeStatus.Stats.BlobCount {
		t.Fatalf("expected dry-run prune to preserve all entries/blobs: before=%+v after=%+v", beforeStatus.Stats, afterDryStatus.Stats)
	}

	// 3. Explicit dryRun=false actually evicts entries and sweeps blobs.
	execResp := postPrune(`{"maxBytes":1,"dryRun":false}`)
	if execResp.Report.DryRun {
		t.Fatalf("expected explicit dryRun=false to execute prune, got %+v", execResp.Report)
	}
	if execResp.Report.EntriesRemoved == 0 {
		t.Fatalf("expected explicit dryRun=false to remove entries, got %+v", execResp.Report)
	}
	afterExecStatus, err := application.GetBuildCacheStatus(ctx, slug)
	if err != nil {
		t.Fatalf("GetBuildCacheStatus after execute: %v", err)
	}
	if afterExecStatus.Stats.EntryCount >= beforeStatus.Stats.EntryCount {
		t.Fatalf("expected cache entry count to decrease after dryRun=false: before=%d after=%d",
			beforeStatus.Stats.EntryCount, afterExecStatus.Stats.EntryCount)
	}
}
