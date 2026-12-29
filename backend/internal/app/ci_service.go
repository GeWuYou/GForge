// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/graph"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// CIOptions configures a unified workspace asset CI validation run.
type CIOptions struct {
	Domains            []string
	FailOnWarnings     bool
	CheckProvenance    *bool
	CheckCrossDomain   *bool
	BaselinePath       string
	WriteBaselinePath  string
	IncludePRComment   bool
	VramRegressionPct  float64
	AudioRegressionPct float64
}

// CIFinding represents one machine-readable validation failure or warning.
type CIFinding struct {
	RuleID   string `json:"ruleId"`
	Severity string `json:"severity"` // error | warning
	Domain   string `json:"domain"`
	TargetID string `json:"targetId,omitempty"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
}

// CIReport aggregates all managed, observed, cross-domain, and provenance checks for a workspace.
type CIReport struct {
	WorkspaceSlug       string          `json:"workspaceSlug"`
	Passed              bool            `json:"passed"`
	ErrorCount          int             `json:"errorCount"`
	WarningCount        int             `json:"warningCount"`
	AssetsChecked       int             `json:"assetsChecked"`
	Findings            []CIFinding     `json:"findings"`
	DurationMs          int64           `json:"durationMs"`
	CheckedAt           time.Time       `json:"checkedAt"`
	BaselineDiff        *CIBaselineDiff `json:"baselineDiff,omitempty"`
	PRCommentMarkdown   string          `json:"prCommentMarkdown,omitempty"`
	BaselineWrittenPath string          `json:"baselineWrittenPath,omitempty"`
}

// RunWorkspaceCI validates all managed assets, observed assets, cross-domain references,
// style_bible/provenance integrity, and asepriteStale drift in one unified pass.
func (a *App) RunWorkspaceCI(ctx context.Context, slugOrPath string, opts CIOptions) (CIReport, error) {
	start := time.Now()
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return CIReport{}, err
	}

	domSet, err := parseCIDomainFilter(opts.Domains)
	if err != nil {
		return CIReport{}, err
	}
	wantDomain := func(d string) bool {
		return len(domSet) == 0 || domSet[d]
	}

	wfs := workspace.NewLocalFS(ws.Path)
	relOf := func(p string) string {
		if r, rErr := wfs.Rel(p); rErr == nil {
			return filepath.ToSlash(r)
		}
		return filepath.ToSlash(p)
	}

	assetsChecked, findings := a.runManagedDomainCIChecks(ctx, ws, relOf, wantDomain)

	obsCatalog, _ := a.observeWorkspaceCached(ctx, ws.Path, "", true)
	obsCount, obsFindings := ciCheckObserved(obsCatalog, wantDomain)
	assetsChecked += obsCount
	findings = append(findings, obsFindings...)

	checkProv := opts.CheckProvenance == nil || *opts.CheckProvenance
	if checkProv {
		findings = append(findings, ciCheckWorkspaceIntegrity(ws.Path)...)
	}

	checkCross := opts.CheckCrossDomain == nil || *opts.CheckCrossDomain
	if checkCross {
		if gRep, gErr := graph.Build(ws.Slug, ws.Path, obsCatalog.Assets); gErr == nil {
			findings = append(findings, ciFindingsFromGraph(gRep, wantDomain)...)
		}
	}

	findings = append(findings, ciCheckLicensePolicy(ws.Path, wantDomain)...)
	findings = append(findings, a.ciCheckBudgets(ctx, ws.Slug, ws.Path, wantDomain)...)

	errCount, warnCount := 0, 0
	for _, f := range findings {
		if f.Severity == "error" {
			errCount++
		} else {
			warnCount++
		}
	}
	passed := errCount == 0 && (!opts.FailOnWarnings || warnCount == 0)

	report := CIReport{
		WorkspaceSlug: ws.Slug,
		Passed:        passed,
		ErrorCount:    errCount,
		WarningCount:  warnCount,
		AssetsChecked: assetsChecked,
		Findings:      findings,
		DurationMs:    time.Since(start).Milliseconds(),
		CheckedAt:     time.Now().UTC(),
	}
	if err := a.applyCIBaselineAndComment(ctx, ws.Slug, ws.Path, opts, &report); err != nil {
		return CIReport{}, err
	}
	report.DurationMs = time.Since(start).Milliseconds()
	return report, nil
}

func parseCIDomainFilter(domains []string) (map[string]bool, error) {
	if len(domains) == 0 {
		return nil, nil
	}
	set := make(map[string]bool, len(domains))
	for _, d := range domains {
		clean := strings.ToLower(strings.TrimSpace(d))
		if clean == "" {
			continue
		}
		if !isValidAssetDomain(clean) {
			return nil, domain.InvalidInputError("unsupported ci domain filter: "+clean, nil)
		}
		set[clean] = true
	}
	return set, nil
}

func (a *App) ciCheckPalettes(wsPath string, relOf func(string) string) (int, []CIFinding) {
	files, warnings, err := workspace.ListPalettesWithWarnings(wsPath)
	if err != nil {
		return 0, []CIFinding{{RuleID: "CI_PALETTE_SCAN", Severity: "error", Domain: DomainPalette, Message: err.Error()}}
	}
	var out []CIFinding
	for _, w := range warnings {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainPalette, Message: w})
	}
	for _, f := range files {
		rep := palette.AuditTheme(f.Spec)
		for _, g := range rep.Findings {
			if !g.Passed {
				out = append(out, CIFinding{
					RuleID: g.Code, Severity: "error", Domain: DomainPalette,
					TargetID: f.ID, Path: relOf(f.FilePath), Message: g.Message,
				})
			}
		}
	}
	return len(files), out
}

func (a *App) ciCheckUIChromes(wsPath string, relOf func(string) string) (int, []CIFinding) {
	files, warnings, err := workspace.ListUIChromesWithWarnings(wsPath)
	if err != nil {
		return 0, []CIFinding{{RuleID: "CI_UICHROME_SCAN", Severity: "error", Domain: DomainUIChrome, Message: err.Error()}}
	}
	var out []CIFinding
	for _, w := range warnings {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainUIChrome, Message: w})
	}
	for _, f := range files {
		rep := uichrome.AuditChromeSpec(f.Spec, resolveChromeRamp(wsPath, f.Spec))
		for _, g := range rep.Findings {
			if !g.Passed {
				out = append(out, CIFinding{
					RuleID: g.Gate, Severity: "error", Domain: DomainUIChrome,
					TargetID: f.ID, Path: relOf(f.FilePath), Message: g.Message,
				})
			}
		}
	}
	return len(files), out
}

func (a *App) ciCheckSprites(wsPath string, relOf func(string) string) (int, []CIFinding) {
	files, warnings, err := workspace.ListSpritesWithWarnings(wsPath)
	if err != nil {
		return 0, []CIFinding{{RuleID: "CI_SPRITE_SCAN", Severity: "error", Domain: DomainSprite, Message: err.Error()}}
	}
	var out []CIFinding
	for _, w := range warnings {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainSprite, Message: w})
	}
	for _, f := range files {
		pngBytes, meta, _, lErr := workspace.LoadSprite(wsPath, f.ID)
		if lErr != nil {
			out = append(out, CIFinding{RuleID: "CI_SPRITE_LOAD", Severity: "error", Domain: DomainSprite, TargetID: f.ID, Path: relOf(f.FilePath), Message: lErr.Error()})
			continue
		}
		img, dErr := sprite.DecodePNG(pngBytes)
		if dErr != nil {
			out = append(out, CIFinding{RuleID: "CI_SPRITE_DECODE", Severity: "error", Domain: DomainSprite, TargetID: f.ID, Path: relOf(f.FilePath), Message: dErr.Error()})
			continue
		}
		layerRep, aErr := sprite.AuditLayerIntegrity(img, nil, sprite.DefaultLayerAuditOptions())
		if aErr != nil {
			out = append(out, CIFinding{RuleID: "CI_SPRITE_AUDIT", Severity: "error", Domain: DomainSprite, TargetID: f.ID, Path: relOf(f.FilePath), Message: aErr.Error()})
			continue
		}
		for _, fail := range layerRep.Failures {
			out = append(out, CIFinding{RuleID: "SPRITE_LAYER", Severity: "error", Domain: DomainSprite, TargetID: f.ID, Path: relOf(f.FilePath), Message: fail})
		}
		if rowIdx, ok := resolveWalkRow(meta, nil); ok {
			walkOpts := sprite.DefaultWalkGaitOptions()
			walkOpts.RowIndex = rowIdx
			wr := sprite.AuditWalkGait(img, meta, walkOpts)
			for _, fail := range wr.Failures {
				out = append(out, CIFinding{RuleID: "SPRITE_WALK", Severity: "error", Domain: DomainSprite, TargetID: f.ID, Path: relOf(f.FilePath), Message: fail})
			}
		}
	}
	return len(files), out
}

func (a *App) ciCheckAudio(ctx context.Context, wsPath string, relOf func(string) string) (int, []CIFinding) {
	files, warnings, err := workspace.ListAudioPacksWithWarnings(wsPath)
	if err != nil {
		return 0, []CIFinding{{RuleID: "CI_AUDIO_SCAN", Severity: "error", Domain: DomainAudio, Message: err.Error()}}
	}
	var out []CIFinding
	for _, w := range warnings {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainAudio, Message: w})
	}
	loader := a.workspaceAudioLoader(ctx, wsPath)
	for _, f := range files {
		variants, _, rErr := audio.RenderPack(f.Spec, loader)
		if rErr != nil {
			out = append(out, CIFinding{RuleID: "CI_AUDIO_RENDER", Severity: "error", Domain: DomainAudio, TargetID: f.ID, Path: relOf(f.FilePath), Message: rErr.Error()})
			continue
		}
		rep := audio.AuditRenderedPack(f.Spec, variants, nil)
		for _, res := range rep.Results {
			for _, fail := range res.Issues {
				out = append(out, CIFinding{
					RuleID: "AUD_GATE", Severity: "error", Domain: DomainAudio,
					TargetID: f.ID + "/" + res.CueID, Path: relOf(f.FilePath), Message: fail,
				})
			}
		}
	}
	return len(files), out
}

func (a *App) ciCheckPortraits(wsPath string, relOf func(string) string) (int, []CIFinding) {
	files, warnings, err := workspace.ListPortraitsWithWarnings(wsPath)
	if err != nil {
		return 0, []CIFinding{{RuleID: "CI_PORTRAIT_SCAN", Severity: "error", Domain: DomainPortrait, Message: err.Error()}}
	}
	var out []CIFinding
	for _, w := range warnings {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainPortrait, Message: w})
	}
	for _, f := range files {
		rep, aErr := portrait.AuditRig(f.Spec, portrait.DefaultPhases, portrait.DefaultGrid)
		if aErr != nil {
			out = append(out, CIFinding{RuleID: "CI_PORTRAIT_AUDIT", Severity: "error", Domain: DomainPortrait, TargetID: f.ID, Path: relOf(f.FilePath), Message: aErr.Error()})
			continue
		}
		keys := make([]string, 0, len(rep.Gates))
		for k := range rep.Gates {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			g := rep.Gates[k]
			if !g.Passed && k != portrait.GateG {
				out = append(out, CIFinding{
					RuleID: "PORTRAIT_" + k, Severity: "error", Domain: DomainPortrait,
					TargetID: f.ID, Path: relOf(f.FilePath), Message: strings.Join(g.Failures, "; "),
				})
			}
		}
	}
	return len(files), out
}

func (a *App) ciCheckMediaQA(ctx context.Context, slug, wsPath string, relOf func(string) string) (int, []CIFinding) {
	vfxCount, vfxFindings := ciCheckVfxManifests(wsPath, relOf)
	trlCount, trlFindings := a.ciCheckTrailerManifests(ctx, slug, wsPath, relOf)
	return vfxCount + trlCount, append(vfxFindings, trlFindings...)
}

func ciCheckVfxManifests(wsPath string, relOf func(string) string) (int, []CIFinding) {
	vfxFiles, warns, err := workspace.ListVfxManifestsWithWarnings(wsPath)
	if err != nil {
		return 0, nil
	}
	var out []CIFinding
	for _, w := range warns {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainMediaQA, Message: w})
	}
	for _, f := range vfxFiles {
		out = append(out, ciCheckOneVfxManifest(wsPath, f, relOf)...)
	}
	return len(vfxFiles), out
}

func ciCheckOneVfxManifest(wsPath string, f workspace.VfxManifestFileInfo, relOf func(string) string) []CIFinding {
	manifest, imgs, _, lErr := workspace.LoadVfxManifest(wsPath, f.ID)
	if lErr != nil {
		return []CIFinding{{RuleID: "CI_VFX_LOAD", Severity: "error", Domain: DomainMediaQA, TargetID: f.ID, Path: relOf(f.FilePath), Message: lErr.Error()}}
	}
	rep, aErr := auditVfxManifestInWorkspace(wsPath, manifest, imgs)
	if aErr != nil {
		return []CIFinding{{RuleID: "CI_VFX_AUDIT", Severity: "error", Domain: DomainMediaQA, TargetID: f.ID, Path: relOf(f.FilePath), Message: aErr.Error()}}
	}
	var out []CIFinding
	for _, sp := range rep.Specimens {
		for _, fail := range sp.Failures {
			out = append(out, CIFinding{
				RuleID: fail.Gate, Severity: "error", Domain: DomainMediaQA,
				TargetID: f.ID + "/" + sp.Key, Path: relOf(f.FilePath), Message: fail.Message,
			})
		}
	}
	return out
}

func (a *App) ciCheckTrailerManifests(ctx context.Context, slug, wsPath string, relOf func(string) string) (int, []CIFinding) {
	trlFiles, warns, err := workspace.ListTrailerManifestsWithWarnings(wsPath)
	if err != nil {
		return 0, nil
	}
	var out []CIFinding
	for _, w := range warns {
		out = append(out, CIFinding{RuleID: "CI_SCHEMA_INVALID", Severity: "error", Domain: DomainMediaQA, Message: w})
	}
	for _, f := range trlFiles {
		live, aErr := a.AuditTrailerManifest(ctx, slug, f.ID, AuditTrailerInput{})
		if aErr != nil {
			out = append(out, CIFinding{
				RuleID: "CI_TRAILER_AUDIT", Severity: "error", Domain: DomainMediaQA,
				TargetID: f.ID, Path: relOf(f.FilePath), Message: aErr.Error(),
			})
			continue
		}
		if live.Passed {
			continue
		}
		for _, tf := range live.Findings {
			if tf.Status == mediaqa.StatusFail {
				out = append(out, CIFinding{
					RuleID: tf.Gate, Severity: "error", Domain: DomainMediaQA,
					TargetID: f.ID + "/" + tf.Target, Path: relOf(f.FilePath), Message: tf.Message,
				})
			}
		}
	}
	return len(trlFiles), out
}

func ciCheckObserved(cat workspace.ObservedCatalog, wantDomain func(string) bool) (int, []CIFinding) {
	count := 0
	var out []CIFinding
	for _, warn := range cat.Warnings {
		out = append(out, CIFinding{RuleID: "CI_OBSERVE_WARNING", Severity: "warning", Domain: "workspace", Message: warn})
	}
	for _, asset := range cat.Assets {
		if !wantDomain(asset.Domain) {
			continue
		}
		count++
		if asset.AuditPassed != nil && !*asset.AuditPassed {
			out = append(out, CIFinding{
				RuleID:   "CI_OBSERVED_GATE_FAIL",
				Severity: "error",
				Domain:   asset.Domain,
				TargetID: asset.CanonicalID,
				Path:     asset.RelPath,
				Message:  fmt.Sprintf("observed %s asset %s failed audit (%d issue(s))", asset.Domain, asset.Name, max(1, asset.FailCount)),
			})
		}
		if stale, ok := asset.Metadata["asepriteStale"].(bool); ok && stale {
			aseSrc, _ := asset.Metadata["asepriteSource"].(string)
			out = append(out, CIFinding{
				RuleID:   "CI_ASEPRITE_STALE",
				Severity: "error",
				Domain:   asset.Domain,
				TargetID: asset.CanonicalID,
				Path:     asset.RelPath,
				Message:  fmt.Sprintf("aseprite source %s is newer than exported sprite %s", aseSrc, asset.RelPath),
			})
		}
	}
	return count, out
}

func ciCheckWorkspaceIntegrity(wsPath string) []CIFinding {
	var out []CIFinding
	cfg, err := workspace.LoadConfig(wsPath)
	if err != nil {
		return out
	}
	if sb := strings.TrimSpace(cfg.Project.StyleBible); sb != "" {
		resolved, pErr := workspace.ResolveSafePath(wsPath, sb)
		if pErr != nil {
			out = append(out, CIFinding{RuleID: "CI_STYLE_BIBLE_INVALID", Severity: "error", Domain: "workspace", Path: sb, Message: pErr.Error()})
		} else if info, sErr := os.Stat(resolved); sErr != nil || info.IsDir() {
			out = append(out, CIFinding{RuleID: "CI_STYLE_BIBLE_MISSING", Severity: "error", Domain: "workspace", Path: sb, Message: fmt.Sprintf("configured style_bible %q not found", sb)})
		}
	}
	if prov := strings.TrimSpace(cfg.Project.Provenance); prov != "" {
		resolved, pErr := workspace.ResolveSafePath(wsPath, prov)
		if pErr != nil {
			out = append(out, CIFinding{RuleID: "CI_PROVENANCE_INVALID", Severity: "error", Domain: "workspace", Path: prov, Message: pErr.Error()})
		} else if info, sErr := os.Stat(resolved); sErr != nil || info.IsDir() {
			out = append(out, CIFinding{RuleID: "CI_PROVENANCE_MISSING", Severity: "error", Domain: "workspace", Path: prov, Message: fmt.Sprintf("configured provenance ledger %q not found", prov)})
		}
	}
	return out
}

func ciFindingsFromGraph(gRep graph.Report, wantDomain func(string) bool) []CIFinding {
	var out []CIFinding
	for _, br := range gRep.BrokenRefs {
		if br.Domain != "workspace" && !wantDomain(br.Domain) {
			continue
		}
		out = append(out, CIFinding{
			RuleID:   br.Code,
			Severity: "error",
			Domain:   br.Domain,
			TargetID: firstNonEmpty(br.TargetID, br.SourceID),
			Path:     br.Path,
			Message:  br.Message,
		})
	}
	for _, st := range gRep.StaleExports {
		if st.Code == "GRAPH_STALE_ASEPRITE_EXPORT" {
			// Already emitted as CI_ASEPRITE_STALE during observed checks.
			continue
		}
		if st.Domain != "workspace" && !wantDomain(st.Domain) {
			continue
		}
		sev := "warning"
		if st.Code == "GRAPH_PROVENANCE_DRIFT" {
			sev = "error"
		}
		out = append(out, CIFinding{
			RuleID:   st.Code,
			Severity: sev,
			Domain:   st.Domain,
			TargetID: firstNonEmpty(st.TargetID, st.SourceID),
			Path:     st.Path,
			Message:  st.Message,
		})
	}
	return out
}
