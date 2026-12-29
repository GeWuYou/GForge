// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package portrait

import (
	"strings"
	"testing"
)

func TestCompilePortraitExports(t *testing.T) {
	spec := SamplePortraitRig("hero-portrait", "Hero Portrait")
	arts, err := CompileExports(spec, []string{TargetGodot, TargetUnity, TargetUnreal}, ExportOptions{
		GodotResPrefix: "res://assets/portraits",
		LayerFormat:    "webp",
	})
	if err != nil {
		t.Fatalf("CompileExports: %v", err)
	}
	if len(arts) != 4 { // bundle manifest + godot + unity + unreal
		t.Fatalf("expected 4 artifacts, got %d", len(arts))
	}
	var hasGodot, hasBundle bool
	for _, a := range arts {
		if a.Target == TargetGodot && strings.Contains(string(a.Data), "[gd_resource type=\"Resource\"") {
			hasGodot = true
		}
		if a.Target == "bundle" && strings.Contains(string(a.Data), `"layerFormat": "webp"`) {
			hasBundle = true
		}
	}
	if !hasGodot || !hasBundle {
		t.Fatalf("missing expected portrait exports: godot=%v bundle=%v", hasGodot, hasBundle)
	}
}
