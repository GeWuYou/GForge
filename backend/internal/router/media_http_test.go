// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestPhaseCMediaHTTPEndpoints(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	broker := realtime.NewBroker()
	defer broker.Close()

	application := app.New(app.Config{
		Build:      app.BuildInfo{Version: "v0.4.0-test"},
		Paths:      daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		StudioBase: "http://127.0.0.1:4173",
		Store:      st,
		Broker:     broker,
		InDaemon:   true,
	})
	engine := router.New(router.Options{App: application, Broker: broker})

	wsDir := t.TempDir()
	regBody, _ := json.Marshal(map[string]any{
		"path":          wsDir,
		"slug":          "phasec-game",
		"name":          "Phase C Game",
		"engine":        "godot4",
		"initIfMissing": true,
	})
	doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces", regBody, http.StatusOK)

	// 1. Audio: save, list, get, audit, export with delivery.
	pack := audio.SampleAudioPack("combat-sfx", "Combat SFX")
	packRaw, _ := json.Marshal(pack)
	saveAu := doJSONReq(t, engine, http.MethodPut, "/api/v1/workspaces/phasec-game/audio/combat-sfx", packRaw, http.StatusOK)
	if !strings.Contains(saveAu, `data:audio/wav;base64,`) || !strings.Contains(saveAu, `"passed":true`) {
		t.Fatalf("saveAudioPack unexpected response: %s", saveAu)
	}
	listAu := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/audio", nil, http.StatusOK)
	if !strings.Contains(listAu, `"combat-sfx"`) {
		t.Fatalf("listAudioPacks missing combat-sfx: %s", listAu)
	}
	getAu := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/audio/combat-sfx", nil, http.StatusOK)
	if !strings.Contains(getAu, `"waveform"`) || !strings.Contains(getAu, `/w/phasec-game/audio/combat-sfx`) {
		t.Fatalf("getAudioPack unexpected response: %s", getAu)
	}
	audAu := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/phasec-game/audio/combat-sfx/audit", []byte(`{}`), http.StatusOK)
	if !strings.Contains(audAu, `"passed":true`) {
		t.Fatalf("auditAudioPack failed: %s", audAu)
	}
	expAu := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/phasec-game/audio/combat-sfx/export",
		[]byte(`{"createDelivery":true}`), http.StatusOK)
	if !strings.Contains(expAu, `audio_manifest.json`) || !strings.Contains(expAu, `/w/phasec-game/audio/combat-sfx`) {
		t.Fatalf("exportAudioPack unexpected response: %s", expAu)
	}

	// 2. Portrait: save, list, get, audit.
	rig := portrait.SamplePortraitRig("hero-bust", "Hero Bust")
	rigRaw, _ := json.Marshal(rig)
	savePo := doJSONReq(t, engine, http.MethodPut, "/api/v1/workspaces/phasec-game/portraits/hero-bust", rigRaw, http.StatusOK)
	if !strings.Contains(savePo, `"passed":true`) || !strings.Contains(savePo, `/w/phasec-game/portraits/hero-bust`) {
		t.Fatalf("savePortrait unexpected response: %s", savePo)
	}
	listPo := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/portraits", nil, http.StatusOK)
	if !strings.Contains(listPo, `"hero-bust"`) {
		t.Fatalf("listPortraits missing hero-bust: %s", listPo)
	}
	getPo := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/portraits/hero-bust", nil, http.StatusOK)
	if !strings.Contains(getPo, `"S6"`) {
		t.Fatalf("getPortrait missing Gate S6: %s", getPo)
	}
	audPo := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/phasec-game/portraits/hero-bust/audit",
		[]byte(`{"phases":8,"grid":8}`), http.StatusOK)
	if !strings.Contains(audPo, `"passed":true`) || !strings.Contains(audPo, `"phases":8`) {
		t.Fatalf("auditPortrait unexpected response: %s", audPo)
	}

	// 3. MediaQA: VFX sample, get, audit; Trailer sample (via app), list, get, audit (graceful missing MP4 -> TRL001).
	vfxSample := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/phasec-game/media-qa/vfx/sample",
		[]byte(`{"id":"combat-vfx","name":"Combat VFX"}`), http.StatusOK)
	if !strings.Contains(vfxSample, `data:image/png;base64,`) || !strings.Contains(vfxSample, `"passed":true`) {
		t.Fatalf("createSampleVfx unexpected response: %s", vfxSample)
	}
	getVfx := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/media-qa/vfx/combat-vfx", nil, http.StatusOK)
	if !strings.Contains(getVfx, `"unit_vanguard"`) || !strings.Contains(getVfx, `/w/phasec-game/media-qa/combat-vfx`) {
		t.Fatalf("getVfxManifest unexpected response: %s", getVfx)
	}
	audVfx := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/phasec-game/media-qa/vfx/combat-vfx/audit", nil, http.StatusOK)
	if !strings.Contains(audVfx, `"passed":true`) {
		t.Fatalf("auditVfxManifest failed: %s", audVfx)
	}

	if _, err := application.CreateSampleTrailerManifest(ctx, "phasec-game", "launch-trailer", "Launch Trailer"); err != nil {
		t.Fatalf("CreateSampleTrailerManifest failed: %v", err)
	}
	listMQ := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/media-qa", nil, http.StatusOK)
	if !strings.Contains(listMQ, `"combat-vfx"`) || !strings.Contains(listMQ, `"launch-trailer"`) {
		t.Fatalf("listMediaQa missing manifests: %s", listMQ)
	}
	getTrl := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/media-qa/trailers/launch-trailer", nil, http.StatusOK)
	if !strings.Contains(getTrl, `"master_16x9"`) {
		t.Fatalf("getTrailerManifest unexpected response: %s", getTrl)
	}
	audTrl := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/phasec-game/media-qa/trailers/launch-trailer/audit",
		[]byte(`{"checkVolume":false}`), http.StatusOK)
	if !strings.Contains(audTrl, `"TRL001"`) || !strings.Contains(audTrl, `"passed":false`) {
		t.Fatalf("auditTrailerManifest should gracefully report TRL001 for missing MP4s: %s", audTrl)
	}

	// 4. Unified 6-domain reviews, deliveries, and workspace summary counts.
	doJSONReq(t, engine, http.MethodPut, "/api/v1/workspaces/phasec-game/reviews/audio/combat-sfx",
		[]byte(`{"status":"approved","notes":"Punchy impacts"}`), http.StatusOK)
	doJSONReq(t, engine, http.MethodPut, "/api/v1/workspaces/phasec-game/reviews/portrait/hero-bust",
		[]byte(`{"status":"approved","notes":"Clean hair flow"}`), http.StatusOK)
	doJSONReq(t, engine, http.MethodPut, "/api/v1/workspaces/phasec-game/reviews/mediaqa/combat-vfx",
		[]byte(`{"status":"revise","notes":"Boost ring contrast"}`), http.StatusOK)

	revAudio := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/reviews?domain=audio&status=approved", nil, http.StatusOK)
	if !strings.Contains(revAudio, `"combat-sfx"`) || strings.Contains(revAudio, `"hero-bust"`) {
		t.Fatalf("review audio filter mismatch: %s", revAudio)
	}
	revPortrait := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/reviews?domain=portrait", nil, http.StatusOK)
	if !strings.Contains(revPortrait, `"hero-bust"`) {
		t.Fatalf("review portrait filter missing hero-bust: %s", revPortrait)
	}
	revMQ := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game/reviews?domain=mediaqa", nil, http.StatusOK)
	if !strings.Contains(revMQ, `"combat-vfx"`) || !strings.Contains(revMQ, `"launch-trailer"`) {
		t.Fatalf("review mediaqa filter missing manifests: %s", revMQ)
	}

	wsResp := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/phasec-game", nil, http.StatusOK)
	if !strings.Contains(wsResp, `"audioCount":1`) || !strings.Contains(wsResp, `"portraitCount":1`) || !strings.Contains(wsResp, `"mediaQaCount":2`) {
		t.Fatalf("workspace summary missing Phase C counts: %s", wsResp)
	}
}
