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
