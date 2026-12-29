// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestRunRecipeInRootRejectsPathEscape(t *testing.T) {
	wsDir := t.TempDir()
	outsideDir := t.TempDir()
	outsidePNG := filepath.Join(outsideDir, "outside.png")
	if err := os.WriteFile(outsidePNG, []byte("not-a-real-png"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	recipePath := filepath.Join(wsDir, "recipe.json")
	recipeJSON := `{"name":"escape","input":"../outside.png","output":"../escaped.png","steps":[]}`
	if err := os.WriteFile(recipePath, []byte(recipeJSON), 0o600); err != nil {
		t.Fatalf("write recipe: %v", err)
	}

	if _, err := RunRecipeInRoot(wsDir, recipePath, "", ""); err == nil {
		t.Fatalf("expected RunRecipeInRoot to reject ../ escape outside workspace root")
	}
	if _, err := RunRecipeInRoot(wsDir, recipePath, outsidePNG, ""); err == nil {
		t.Fatalf("expected RunRecipeInRoot to reject inputOverride outside workspace root")
	}
}

func TestAuditLayerIntegrityFailsS4OnEmptyImage(t *testing.T) {
	empty := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	report, err := AuditLayerIntegrity(empty, nil, LayerAuditOptions{})
	if err != nil {
		t.Fatalf("AuditLayerIntegrity: %v", err)
	}
	if report.Passed {
		t.Fatalf("expected empty transparent image to fail S4")
	}
	if report.S4OpaquePx != 0 {
		t.Fatalf("S4OpaquePx = %d, want 0", report.S4OpaquePx)
	}
	foundS4 := false
	for _, f := range report.Failures {
		if len(f) >= 2 && f[:2] == "S4" {
			foundS4 = true
			break
		}
	}
	if !foundS4 {
		t.Fatalf("expected S4 failure entry in report.Failures, got %v", report.Failures)
	}
}
