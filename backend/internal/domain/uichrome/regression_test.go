// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"strings"
	"testing"
)

func TestAuditSpecFailsUIB004OnUnsafeContentMargins(t *testing.T) {
	spec := SampleChromeSpec("uib004-test", "UIB004 Test", "sample", "biome-1")
	ramp := [7]string{"#0b0e14", "#1b2230", "#2f3b52", "#4e6285", "#7a94bd", "#b3c7e6", "#e8f1ff"}

	// Set content margins smaller than bevelWidth (bevelWidth=2 -> contentMargins=0 fails UIB004).
	spec.Plates[0].BevelWidth = 3
	spec.Plates[0].ContentMargins = Margins{Left: 1, Top: 1, Right: 1, Bottom: 1}
	report := AuditChromeSpec(spec, ramp)
	if report.Passed {
		t.Fatalf("expected UIB004 failure when contentMargins < bevelWidth")
	}
	found := false
	for _, f := range report.Findings {
		if f.Gate == GateUIB004 && !f.Passed {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected %s failure finding, got %+v", GateUIB004, report.Findings)
	}
}

func TestUIChromeCompileExportsHonorsGodotResPrefix(t *testing.T) {
	spec := SampleChromeSpec("hud-frame", "HUD Frame", "sample", "biome-1")
	ramp := [7]string{"#0b0e14", "#1b2230", "#2f3b52", "#4e6285", "#7a94bd", "#b3c7e6", "#e8f1ff"}

	artifacts, err := CompileExportsWithOptions(spec, ramp, []string{"png", "godot"}, ExportOptions{
		GodotResPrefix: "res://assets/ui/hud-frame",
	})
	if err != nil {
		t.Fatalf("CompileExportsWithOptions: %v", err)
	}
	checkedImport := false
	checkedTres := false
	for _, a := range artifacts {
		body := string(a.Data)
		if strings.HasSuffix(a.RelPath, ".png.import") {
			checkedImport = true
			if !strings.Contains(body, `source_file="res://assets/ui/hud-frame/`) {
				t.Fatalf(".png.import missing GodotResPrefix:\n%s", body)
			}
		}
		if strings.HasSuffix(a.RelPath, ".tres") {
			checkedTres = true
			if strings.Contains(body, `path="./`) {
				t.Fatalf(".tres contains dangling ./ path:\n%s", body)
			}
			if !strings.Contains(body, `path="res://assets/ui/hud-frame/`) {
				t.Fatalf(".tres missing GodotResPrefix:\n%s", body)
			}
		}
	}
	if !checkedImport || !checkedTres {
		t.Fatalf("expected both .png.import and .tres artifacts (import=%v tres=%v)", checkedImport, checkedTres)
	}
}
