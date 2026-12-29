// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"strings"
	"testing"
)

func TestCompileAudioEngineArtifactsAndLUFS(t *testing.T) {
	pack := SampleAudioPack("starter-sfx", "Starter SFX")
	variants, manifest, err := RenderPack(pack, nil)
	if err != nil {
		t.Fatalf("RenderPack: %v", err)
	}
	for _, target := range []string{TargetGodot, TargetUnity, TargetUnreal} {
		arts, report, err := CompileEngineArtifacts(pack, manifest, variants, target, 0)
		if err != nil {
			t.Fatalf("CompileEngineArtifacts(%s): %v", target, err)
		}
		if len(arts) < 2 {
			t.Fatalf("expected at least 2 artifacts for %s, got %d", target, len(arts))
		}
		if len(report.Loudness) != len(variants) || len(report.Containers) != len(variants) {
			t.Fatalf("unexpected loudness report counts: %+v", report)
		}
		if !strings.EqualFold(report.TargetEngine, target) {
			t.Fatalf("target mismatch: %s vs %s", report.TargetEngine, target)
		}
	}
}

func TestGodotWAVImportLoopMode(t *testing.T) {
	loopImport := string(renderGodotWAVImport("res://assets/audio", "amb_wind.wav", true))
	if !strings.Contains(loopImport, "edit/loop_mode=2\n") {
		t.Fatalf("expected Godot 4 forward loop edit/loop_mode=2, got:\n%s", loopImport)
	}
	oneShotImport := string(renderGodotWAVImport("res://assets/audio", "hit.wav", false))
	if !strings.Contains(oneShotImport, "edit/loop_mode=1\n") {
		t.Fatalf("expected Godot 4 disabled loop edit/loop_mode=1, got:\n%s", oneShotImport)
	}
}
