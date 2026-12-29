// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
)

func TestAudioPackPersistenceAndExports(t *testing.T) {
	root := t.TempDir()
	if _, err := InitWorkspace(root, "audio-ws", "Audio WS", "godot4"); err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}

	pack := audio.SampleAudioPack("combat-sfx", "Combat SFX")
	savedPath, err := SaveAudioPack(root, pack)
	if err != nil {
		t.Fatalf("SaveAudioPack failed: %v", err)
	}
	if _, err := os.Stat(savedPath); err != nil {
		t.Fatalf("expected audio pack at %s: %v", savedPath, err)
	}

	list, err := ListAudioPacks(root)
	if err != nil {
		t.Fatalf("ListAudioPacks failed: %v", err)
	}
	if len(list) != 1 || list[0].ID != "combat-sfx" || list[0].CueCount != len(pack.Cues) {
		t.Fatalf("unexpected audio pack list: %+v", list)
	}

	got, gotPath, err := LoadAudioPack(root, "combat-sfx")
	if err != nil {
		t.Fatalf("LoadAudioPack failed: %v", err)
	}
	if gotPath != savedPath || got.Name != pack.Name {
		t.Fatalf("loaded audio pack mismatch: path=%s spec=%+v", gotPath, got)
	}

	// Reject schema-invalid pack.
	bad := pack
	bad.Cues = nil
	if _, err := SaveAudioPack(root, bad); !errors.Is(err, domain.ErrSchemaValidation) {
		t.Fatalf("expected ErrSchemaValidation for empty cues, got %v", err)
	}

	variants, manifest, err := audio.RenderPack(pack, nil)
	if err != nil {
		t.Fatalf("RenderPack failed: %v", err)
	}
	written, manifestPath, provPath, err := WriteAudioExports(root, "", pack.ID, variants, manifest)
	if err != nil {
		t.Fatalf("WriteAudioExports failed: %v", err)
	}
	if len(written) != len(variants)+1 {
		t.Fatalf("written count = %d, want %d", len(written), len(variants)+1)
	}
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("expected audio_manifest.json at %s: %v", manifestPath, err)
	}
	provRaw, err := os.ReadFile(provPath)
	if err != nil {
		t.Fatalf("read SOURCE.md: %v", err)
	}
	if !strings.Contains(string(provRaw), "gforge:provenance:audio-exports:"+pack.ID+":start") {
		t.Fatalf("SOURCE.md missing per-pack audio-exports provenance marker: %s", string(provRaw))
	}
}

func TestPortraitAndMediaQAPersistence(t *testing.T) {
	root := t.TempDir()
	if _, err := InitWorkspace(root, "media-ws", "Media WS", "godot4"); err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}

	rig := portrait.SamplePortraitRig("hero-bust", "Hero Bust")
	rigPath, err := SavePortrait(root, rig)
	if err != nil {
		t.Fatalf("SavePortrait failed: %v", err)
	}
	if _, err := os.Stat(rigPath); err != nil {
		t.Fatalf("expected portrait at %s: %v", rigPath, err)
	}
	portraits, err := ListPortraits(root)
	if err != nil || len(portraits) != 1 || portraits[0].LayerCount != len(rig.Layers) {
		t.Fatalf("unexpected ListPortraits result: %+v err=%v", portraits, err)
	}
	gotRig, _, err := LoadPortrait(root, "hero-bust")
	if err != nil || gotRig.Name != rig.Name {
		t.Fatalf("LoadPortrait mismatch: %+v err=%v", gotRig, err)
	}

	vfxManifest, vfxImages := mediaqa.SampleVfxManifest("combat-vfx", "Combat VFX")
	vfxPath, err := SaveVfxManifest(root, vfxManifest, vfxImages)
	if err != nil {
		t.Fatalf("SaveVfxManifest failed: %v", err)
	}
	if _, err := os.Stat(vfxPath); err != nil {
		t.Fatalf("expected vfx manifest at %s: %v", vfxPath, err)
	}
	vfxList, err := ListVfxManifests(root)
	if err != nil || len(vfxList) != 1 || vfxList[0].SpecimenCount != 2 {
		t.Fatalf("unexpected ListVfxManifests: %+v err=%v", vfxList, err)
	}
	gotVfx, gotImgs, _, err := LoadVfxManifest(root, "combat-vfx")
	if err != nil || gotVfx.ID != "combat-vfx" || len(gotImgs) != 2 {
		t.Fatalf("LoadVfxManifest mismatch: id=%s imgs=%d err=%v", gotVfx.ID, len(gotImgs), err)
	}

	trl := mediaqa.SampleTrailerManifest("launch-trailer", "Launch Trailer")
	trlPath, err := SaveTrailerManifest(root, trl)
	if err != nil {
		t.Fatalf("SaveTrailerManifest failed: %v", err)
	}
	if _, err := os.Stat(trlPath); err != nil {
		t.Fatalf("expected trailer manifest at %s: %v", trlPath, err)
	}
	trlList, err := ListTrailerManifests(root)
	if err != nil || len(trlList) != 1 || trlList[0].DeliverableCount != 2 {
		t.Fatalf("unexpected ListTrailerManifests: %+v err=%v", trlList, err)
	}
	gotTrl, _, err := LoadTrailerManifest(root, "launch-trailer")
	if err != nil || gotTrl.Name != trl.Name {
		t.Fatalf("LoadTrailerManifest mismatch: %+v err=%v", gotTrl, err)
	}
}
