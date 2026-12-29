// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func TestMediaQATrailerAndVfxPreviewAndHeadURLs(t *testing.T) {
	application, engine, wsDir := newTestRouter(t, nil)

	// Create a real working-tree trailer video file in a nested path with spaces.
	relVideo := "exports/trailers/promo 1/master.mp4"
	absVideo := filepath.Join(wsDir, filepath.FromSlash(relVideo))
	if err := os.MkdirAll(filepath.Dir(absVideo), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absVideo, []byte("fake-mp4-stream-payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.SaveTrailerManifest(wsDir, mediaqa.TrailerManifest{
		SchemaVersion: 1,
		ID:            "launch-trailer",
		Name:          "Launch Trailer",
		Deliverables: map[string]mediaqa.TrailerDeliverableSpec{
			"master": {Path: relVideo},
		},
	}); err != nil {
		t.Fatalf("SaveTrailerManifest: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/workspaces/demo-ws/media-qa/trailers/launch-trailer", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET trailer manifest: got %d (%s)", rec.Code, rec.Body.String())
	}
	var trlResp struct {
		Manifest struct {
			Deliverables map[string]struct {
				Path           string `json:"path"`
				PreviewURL     string `json:"previewUrl"`
				HeadPreviewURL string `json:"headPreviewUrl"`
			} `json:"deliverables"`
		} `json:"manifest"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &trlResp); err != nil {
		t.Fatalf("decode trailer response: %v", err)
	}
	master := trlResp.Manifest.Deliverables["master"]
	wantRel := "/api/v1/workspaces/demo-ws/blobs/" + workspace.EncodeRelBlobRef(relVideo)
	wantHead := "/api/v1/workspaces/demo-ws/blobs/head/exports/trailers/promo%201/master.mp4"
	if master.PreviewURL != wantRel {
		t.Fatalf("trailer previewUrl = %q, want %q", master.PreviewURL, wantRel)
	}
	if master.HeadPreviewURL != wantHead || strings.Contains(master.HeadPreviewURL, "%2F") {
		t.Fatalf("trailer headPreviewUrl = %q, want %q (no %%2F)", master.HeadPreviewURL, wantHead)
	}

	// Streaming the returned working-tree previewUrl MUST serve the file with 200 OK.
	recStream := httptest.NewRecorder()
	reqStream := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173"+master.PreviewURL, nil)
	reqStream.Header.Set("Sec-Fetch-Site", "same-origin")
	engine.ServeHTTP(recStream, reqStream)
	if recStream.Code != http.StatusOK || recStream.Body.String() != "fake-mp4-stream-payload" {
		t.Fatalf("stream trailer previewUrl: code=%d body=%q", recStream.Code, recStream.Body.String())
	}

	// Verify VFX manifest specimen detail includes both previewUrl and per-segment headPreviewUrl.
	if _, err := application.CreateSampleVfxManifest(req.Context(), "demo-ws", "vfx-urls", "VFX URLs"); err != nil {
		t.Fatalf("CreateSampleVfxManifest: %v", err)
	}
	recVfx := httptest.NewRecorder()
	reqVfx := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/workspaces/demo-ws/media-qa/vfx/vfx-urls", nil)
	engine.ServeHTTP(recVfx, reqVfx)
	if recVfx.Code != http.StatusOK {
		t.Fatalf("GET vfx manifest: got %d (%s)", recVfx.Code, recVfx.Body.String())
	}
	var vfxResp struct {
		Specimens []struct {
			PreviewURL     string `json:"previewUrl"`
			HeadPreviewURL string `json:"headPreviewUrl"`
		} `json:"specimens"`
	}
	if err := json.Unmarshal(recVfx.Body.Bytes(), &vfxResp); err != nil {
		t.Fatalf("decode vfx response: %v", err)
	}
	if len(vfxResp.Specimens) == 0 {
		t.Fatal("expected at least one VFX specimen")
	}
	for _, sp := range vfxResp.Specimens {
		if sp.PreviewURL == "" || sp.HeadPreviewURL == "" {
			t.Fatalf("expected non-empty previewUrl & headPreviewUrl, got %+v", sp)
		}
		if !strings.HasPrefix(sp.HeadPreviewURL, "/api/v1/workspaces/demo-ws/blobs/head/") || strings.Contains(sp.HeadPreviewURL, "%2F") {
			t.Fatalf("invalid VFX headPreviewUrl (must be per-segment encoded, no %%2F): %q", sp.HeadPreviewURL)
		}
	}
}
