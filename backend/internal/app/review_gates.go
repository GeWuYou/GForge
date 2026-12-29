// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (a *App) enforceApprovalPolicyGate(ctx context.Context, ws store.WorkspaceRecord, dom, tid, status string, force bool, explicitPolicy *bool) error {
	if status != palette.FeedbackApproved || force {
		return nil
	}
	policyEnabled := false
	if explicitPolicy != nil {
		policyEnabled = *explicitPolicy
	} else if cfg, err := workspace.LoadConfig(ws.Path); err == nil && cfg.Review != nil {
		policyEnabled = cfg.Review.BlockApproveOnGateFail
	}
	if !policyEnabled {
		return nil
	}
	passed, reason := a.evaluateAssetGateForApproval(ctx, ws, dom, tid)
	if !passed {
		return domain.ConflictError(
			fmt.Sprintf("approval blocked by blockApproveOnGateFail policy for %s/%s: %s (pass force=true to override)", dom, tid, reason),
			map[string]string{"domain": dom, "targetId": tid},
		)
	}
	return nil
}

func (a *App) evaluateAssetGateForApproval(ctx context.Context, ws store.WorkspaceRecord, dom, tid string) (bool, string) {
	if handled, passed, reason := a.evaluateManagedGateForApproval(ctx, ws, dom, tid); handled {
		return passed, reason
	}
	if cat, err := a.observeWorkspaceCached(ctx, ws.Path, dom, false); err == nil {
		for _, asset := range cat.Assets {
			if asset.CanonicalID == tid && asset.AuditPassed != nil && !*asset.AuditPassed {
				return false, fmt.Sprintf("observed asset failed audit (%d issue(s))", max(1, asset.FailCount))
			}
		}
	}
	return true, ""
}

func (a *App) evaluateManagedGateForApproval(ctx context.Context, ws store.WorkspaceRecord, dom, tid string) (bool, bool, string) {
	switch dom {
	case DomainPalette:
		return evalPaletteApprovalGate(ws.Path, tid)
	case DomainUIChrome:
		return evalUIChromeApprovalGate(ws.Path, tid)
	case DomainSprite:
		return evalSpriteApprovalGate(ws.Path, tid)
	case DomainAudio:
		return a.evalAudioApprovalGate(ctx, ws.Path, tid)
	case DomainPortrait:
		return evalPortraitApprovalGate(ws.Path, tid)
	case DomainMediaQA:
		return a.evalMediaQAApprovalGate(ctx, ws.Slug, ws.Path, tid)
	case DomainTileset:
		return evalTilesetApprovalGate(ws.Path, tid)
	case DomainTypography:
		return evalTypographyApprovalGate(ws.Path, tid)
	default:
		return false, true, ""
	}
}

func evalPaletteApprovalGate(wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadPalette(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	rep := palette.AuditTheme(spec)
	if !rep.Passed {
		return true, false, fmt.Sprintf("%d palette gate failure(s)", rep.FailCount)
	}
	return true, true, ""
}

func evalUIChromeApprovalGate(wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadUIChrome(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	rep := uichrome.AuditChromeSpec(spec, resolveChromeRamp(wsPath, spec))
	if !rep.Passed {
		return true, false, fmt.Sprintf("%d ui-chrome gate failure(s)", rep.FailCount)
	}
	return true, true, ""
}

func evalSpriteApprovalGate(wsPath, tid string) (bool, bool, string) {
	if _, _, _, err := workspace.LoadSprite(wsPath, tid); err != nil {
		return false, true, ""
	}
	p, fc := spriteReviewAuditCounts(wsPath, tid)
	if !p {
		return true, false, fmt.Sprintf("%d sprite gate failure(s)", max(1, fc))
	}
	return true, true, ""
}

func (a *App) evalAudioApprovalGate(ctx context.Context, wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadAudioPack(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	variants, _, rErr := audio.RenderPack(spec, a.workspaceAudioLoader(ctx, wsPath))
	if rErr != nil {
		return true, false, rErr.Error()
	}
	rep := audio.AuditRenderedPack(spec, variants, nil)
	if !rep.Passed {
		return true, false, fmt.Sprintf("%d audio gate failure(s)", rep.FailCount)
	}
	return true, true, ""
}

func evalPortraitApprovalGate(wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadPortrait(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	rep, aErr := portrait.AuditRig(spec, portrait.DefaultPhases, portrait.DefaultGrid)
	if aErr != nil {
		return true, false, aErr.Error()
	}
	if !rep.Passed {
		_, fc := countPortraitAuditStats(rep)
		return true, false, fmt.Sprintf("%d portrait gate failure(s)", max(1, fc))
	}
	return true, true, ""
}

func (a *App) evalMediaQAApprovalGate(ctx context.Context, slug, wsPath, tid string) (bool, bool, string) {
	if manifest, imgs, _, err := workspace.LoadVfxManifest(wsPath, tid); err == nil {
		rep, aErr := mediaqa.AuditVfxManifest(manifest, imgs)
		if aErr != nil {
			return true, false, aErr.Error()
		}
		if !rep.Passed {
			return true, false, fmt.Sprintf("%d vfx gate failure(s)", rep.FailCount)
		}
		return true, true, ""
	}
	if latest := a.loadLatestTrailerAudit(ctx, slug, tid); latest != nil && !latest.Passed {
		return true, false, fmt.Sprintf("%d trailer gate failure(s)", latest.FailureCount)
	}
	return false, true, ""
}

func evalTilesetApprovalGate(wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadTileset(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	rep := tileset.AuditTileset(spec)
	if !rep.Passed {
		return true, false, fmt.Sprintf("%d tileset gate failure(s)", max(1, rep.FailCount))
	}
	return true, true, ""
}

func evalTypographyApprovalGate(wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadTypography(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	rep := typography.AuditTypography(spec)
	if !rep.Passed {
		return true, false, fmt.Sprintf("%d typography gate failure(s)", max(1, rep.FailCount))
	}
	return true, true, ""
}
