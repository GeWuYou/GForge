// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (a *App) runManagedDomainCIChecks(
	ctx context.Context,
	ws store.WorkspaceRecord,
	relOf func(string) string,
	wantDomain func(string) bool,
) (int, []CIFinding) {
	findings := make([]CIFinding, 0)
	assetsChecked := 0
	checks := []struct {
		domain string
		run    func() (int, []CIFinding)
	}{
		{DomainPalette, func() (int, []CIFinding) { return a.ciCheckPalettes(ws.Path, relOf) }},
		{DomainUIChrome, func() (int, []CIFinding) { return a.ciCheckUIChromes(ws.Path, relOf) }},
		{DomainSprite, func() (int, []CIFinding) { return a.ciCheckSprites(ws.Path, relOf) }},
		{DomainAudio, func() (int, []CIFinding) { return a.ciCheckAudio(ctx, ws.Path, relOf) }},
		{DomainPortrait, func() (int, []CIFinding) { return a.ciCheckPortraits(ws.Path, relOf) }},
		{DomainMediaQA, func() (int, []CIFinding) { return a.ciCheckMediaQA(ctx, ws.Slug, ws.Path, relOf) }},
		{DomainTileset, func() (int, []CIFinding) { return a.ciCheckTilesets(ws.Path, relOf) }},
		{DomainTypography, func() (int, []CIFinding) { return a.ciCheckTypography(ws.Path, relOf) }},
	}
	for _, c := range checks {
		if wantDomain(c.domain) {
			n, f := c.run()
			assetsChecked += n
			findings = append(findings, f...)
		}
	}
	return assetsChecked, findings
}

func copyTilesetAsset(wsPath, oldID, newID, newName string, removeOrig bool) (string, string, error) {
	spec, _, err := workspace.LoadTileset(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, checkErr := workspace.LoadTileset(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "tileset", newID); err != nil {
		return "", "", err
	}
	spec.ID = newID
	if strings.TrimSpace(newName) != "" {
		spec.Name = strings.TrimSpace(newName)
	}
	p, err := workspace.SaveTileset(wsPath, spec)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeleteTileset(wsPath, oldID)
	}
	return p, spec.Name, nil
}

func copyTypographyAsset(wsPath, oldID, newID, newName string, removeOrig bool) (string, string, error) {
	spec, _, err := workspace.LoadTypography(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, checkErr := workspace.LoadTypography(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "typography", newID); err != nil {
		return "", "", err
	}
	spec.ID = newID
	if strings.TrimSpace(newName) != "" {
		spec.Name = strings.TrimSpace(newName)
	}
	p, err := workspace.SaveTypography(wsPath, spec)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeleteTypography(wsPath, oldID)
	}
	return p, spec.Name, nil
}

func (a *App) ciCheckTilesets(wsPath string, relOf func(string) string) (int, []CIFinding) {
	files, warnings, err := workspace.ListTilesetsWithWarnings(wsPath)
	if err != nil {
		return 0, []CIFinding{{RuleID: "CI_TILESET_SCAN", Severity: "error", Domain: DomainTileset, Message: err.Error()}}
	}
	var out []CIFinding
	for _, w := range warnings {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainTileset, Message: w})
	}
	for _, f := range files {
		rep := tileset.AuditTileset(f.Spec)
		for _, g := range rep.Findings {
			if !g.Passed {
				out = append(out, CIFinding{
					RuleID: g.Gate, Severity: "error", Domain: DomainTileset,
					TargetID: f.ID, Path: relOf(f.FilePath), Message: g.Message,
				})
			}
		}
	}
	return len(files), out
}

func (a *App) ciCheckTypography(wsPath string, relOf func(string) string) (int, []CIFinding) {
	files, warnings, err := workspace.ListTypographyWithWarnings(wsPath)
	if err != nil {
		return 0, []CIFinding{{RuleID: "CI_TYPOGRAPHY_SCAN", Severity: "error", Domain: DomainTypography, Message: err.Error()}}
	}
	var out []CIFinding
	for _, w := range warnings {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainTypography, Message: w})
	}
	for _, f := range files {
		rep := typography.AuditTypography(f.Spec)
		for _, g := range rep.Findings {
			if !g.Passed {
				out = append(out, CIFinding{
					RuleID: g.Gate, Severity: "error", Domain: DomainTypography,
					TargetID: f.ID, Path: relOf(f.FilePath), Message: g.Message,
				})
			}
		}
	}
	return len(files), out
}
