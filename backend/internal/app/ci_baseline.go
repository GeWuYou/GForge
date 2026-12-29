// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// CI regression baseline lockfile schema version and rule codes.
const (
	CIBaselineSchemaVersion = 1

	RuleCIBaselineVRAM      = "CI_BASELINE_VRAM_REGRESSION"
	RuleCIBaselineAudio     = "CI_BASELINE_AUDIO_REGRESSION"
	RuleCIBaselineNewFail   = "CI_BASELINE_NEW_FAILURE"
	RuleCIBaselineRemoved   = "CI_BASELINE_GOLDEN_REMOVED"
	RuleCIBaselineDrift     = "CI_BASELINE_GOLDEN_DRIFT"
	RuleCIBaselineAudioLUFS = "CI_BASELINE_AUDIO_LUFS_DRIFT"
)

// CIBaselineBudgets captures deterministic total and per-domain budget metrics in gforge.baseline.json.
type CIBaselineBudgets struct {
	VRAMFormat    string             `json:"vramFormat"`
	TotalVramMB   float64            `json:"totalVramMb"`
	TotalAudioMB  float64            `json:"totalAudioMb"`
	DomainVramMB  map[string]float64 `json:"domainVramMb"`
	DomainAudioMB map[string]float64 `json:"domainAudioMb"`
}

// CIBaselineAsset captures deterministic fingerprints for one managed or observed asset.
type CIBaselineAsset struct {
	Key          string   `json:"key"`
	Domain       string   `json:"domain"`
	ID           string   `json:"id"`
	Path         string   `json:"path,omitempty"`
	SHA256       string   `json:"sha256,omitempty"`
	GoldenSHA256 string   `json:"goldenSha256,omitempty"`
	Width        int      `json:"width,omitempty"`
	Height       int      `json:"height,omitempty"`
	VRAMBytes    int64    `json:"vramBytes,omitempty"`
	AudioBytes   int64    `json:"audioBytes,omitempty"`
	LUFS         *float64 `json:"lufs,omitempty"`
	TruePeakDBTP *float64 `json:"truePeakDbtp,omitempty"`
	Passed       bool     `json:"passed"`
}

// CIBaseline is the deterministic workspace asset regression lockfile (gforge.baseline.json).
type CIBaseline struct {
	SchemaVersion int               `json:"schemaVersion"`
	WorkspaceSlug string            `json:"workspaceSlug"`
	GeneratedAt   time.Time         `json:"generatedAt"`
	Budgets       CIBaselineBudgets `json:"budgets"`
	AssetCounts   map[string]int    `json:"assetCounts"`
	Assets        []CIBaselineAsset `json:"assets"`
}

// CIBaselineCompareOptions configures regression thresholds when comparing against a baseline lockfile.
type CIBaselineCompareOptions struct {
	MaxVramIncreasePct  float64
	MaxAudioIncreasePct float64
	MaxLufsDelta        float64
	MaxTruePeakDelta    float64
}

// DefaultCIBaselineCompareOptions returns standard regression alert thresholds.
func DefaultCIBaselineCompareOptions() CIBaselineCompareOptions {
	return CIBaselineCompareOptions{
		MaxVramIncreasePct:  10.0,
		MaxAudioIncreasePct: 10.0,
		MaxLufsDelta:        1.5,
		MaxTruePeakDelta:    1.0,
	}
}

// CIBaselineDomainDelta records per-domain budget change between baseline and current runs.
type CIBaselineDomainDelta struct {
	Domain          string  `json:"domain"`
	BaselineVramMB  float64 `json:"baselineVramMb"`
	CurrentVramMB   float64 `json:"currentVramMb"`
	VramDeltaMB     float64 `json:"vramDeltaMb"`
	BaselineAudioMB float64 `json:"baselineAudioMb"`
	CurrentAudioMB  float64 `json:"currentAudioMb"`
	AudioDeltaMB    float64 `json:"audioDeltaMb"`
}

// CIBaselineRegression records one regressed asset or budget metric against the baseline.
type CIBaselineRegression struct {
	RuleID   string `json:"ruleId"`
	Domain   string `json:"domain"`
	TargetID string `json:"targetId,omitempty"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
}

// CIBaselineDiff summarizes budget deltas, new failures, removed goldens, and regressions.
type CIBaselineDiff struct {
	Regressed          bool                    `json:"regressed"`
	BaselineVramMB     float64                 `json:"baselineVramMb"`
	CurrentVramMB      float64                 `json:"currentVramMb"`
	VramDeltaMB        float64                 `json:"vramDeltaMb"`
	VramDeltaPct       float64                 `json:"vramDeltaPct"`
	BaselineAudioMB    float64                 `json:"baselineAudioMb"`
	CurrentAudioMB     float64                 `json:"currentAudioMb"`
	AudioDeltaMB       float64                 `json:"audioDeltaMb"`
	AudioDeltaPct      float64                 `json:"audioDeltaPct"`
	NewFailuresCount   int                     `json:"newFailuresCount"`
	RemovedGoldens     []string                `json:"removedGoldens,omitempty"`
	DomainDeltas       []CIBaselineDomainDelta `json:"domainDeltas,omitempty"`
	RegressedAssets    []CIBaselineRegression  `json:"regressedAssets,omitempty"`
	ContactSheetLinks  []string                `json:"contactSheetLinks,omitempty"`
	RegressionFindings []CIFinding             `json:"-"`
}

// BuildWorkspaceBaseline captures deterministic workspace asset fingerprints, budgets,
// golden hashes, and audio LUFS/TruePeak measurements for gforge.baseline.json.
func (a *App) BuildWorkspaceBaseline(ctx context.Context, slugOrPath string, ciRep CIReport) (CIBaseline, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return CIBaseline{}, err
	}
	bRep, err := a.EvaluateWorkspaceBudgets(ctx, ws.Slug)
	if err != nil {
		return CIBaseline{}, err
	}

	failedSet := make(map[string]bool)
	for _, f := range ciRep.Findings {
		if f.Severity == "error" && f.TargetID != "" {
			failedSet[f.Domain+":"+f.TargetID] = true
		}
	}

	domainVram := make(map[string]float64)
	domainAudio := make(map[string]float64)
	assetCounts := make(map[string]int)
	byKey := make(map[string]CIBaselineAsset)

	for _, est := range bRep.Assets {
		key := est.Domain + ":" + est.ID
		item := byKey[key]
		item.Key = key
		item.Domain = est.Domain
		item.ID = est.ID
		item.Path = est.Path
		item.Passed = !failedSet[key]
		if est.Kind == "texture" {
			item.Width = est.Width
			item.Height = est.Height
			item.VRAMBytes = est.EstimatedBytes
			domainVram[est.Domain] = round4Float(domainVram[est.Domain] + est.EstimatedMB)
		} else {
			item.AudioBytes = est.EstimatedBytes
			domainAudio[est.Domain] = round4Float(domainAudio[est.Domain] + est.EstimatedMB)
		}
		if est.Path != "" {
			if abs, pErr := workspace.ResolveSafePath(ws.Path, est.Path); pErr == nil {
				if sha, sErr := sha256File(abs); sErr == nil {
					item.SHA256 = sha
				}
			}
		}
		byKey[key] = item
	}

	a.collectBaselineVfxGoldens(ws.Path, failedSet, byKey)
	a.collectBaselineAudioLoudness(ctx, ws.Path, failedSet, byKey)

	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	assets := make([]CIBaselineAsset, 0, len(keys))
	for _, k := range keys {
		item := byKey[k]
		assetCounts[item.Domain]++
		assets = append(assets, item)
	}

	return CIBaseline{
		SchemaVersion: CIBaselineSchemaVersion,
		WorkspaceSlug: ws.Slug,
		GeneratedAt:   time.Now().UTC(),
		Budgets: CIBaselineBudgets{
			VRAMFormat:    bRep.VRAMFormat,
			TotalVramMB:   bRep.TotalVramMB,
			TotalAudioMB:  bRep.TotalAudioMB,
			DomainVramMB:  domainVram,
			DomainAudioMB: domainAudio,
		},
		AssetCounts: assetCounts,
		Assets:      assets,
	}, nil
}

func (a *App) collectBaselineVfxGoldens(wsPath string, failedSet map[string]bool, byKey map[string]CIBaselineAsset) {
	vfxFiles, err := workspace.ListVfxManifests(wsPath)
	if err != nil {
		return
	}
	for _, f := range vfxFiles {
		manifest, imgs, _, lErr := workspace.LoadVfxManifest(wsPath, f.ID)
		if lErr != nil {
			continue
		}
		for _, sp := range manifest.Specimens {
			key := DomainMediaQA + ":" + f.ID + "/" + sp.Key
			imgSHA, goldenSHA := resolveSpecimenBaselineHashes(wsPath, imgs, sp.Key, sp.Path, sp.GoldenPath, sp.GoldenSHA256)
			item := byKey[key]
			item.Key = key
			item.Domain = DomainMediaQA
			item.ID = f.ID + "/" + sp.Key
			item.Path = firstNonEmpty(sp.Path, sp.GoldenPath)
			item.SHA256 = imgSHA
			item.GoldenSHA256 = goldenSHA
			item.Passed = !failedSet[key]
			byKey[key] = item
		}
	}
}

func resolveSpecimenBaselineHashes(wsPath string, imgs map[string][]byte, key, relPath, goldenPath, explicitGoldenSHA string) (string, string) {
	raw := imgs[key]
	if len(raw) == 0 {
		raw = imgs[relPath]
	}
	var imgSHA string
	if len(raw) > 0 {
		sum := sha256.Sum256(raw)
		imgSHA = hex.EncodeToString(sum[:])
	}
	goldenSHA := strings.TrimSpace(explicitGoldenSHA)
	if goldenSHA == "" && goldenPath != "" {
		if abs, pErr := workspace.ResolveSafePath(wsPath, goldenPath); pErr == nil {
			if gsha, sErr := sha256File(abs); sErr == nil {
				goldenSHA = gsha
			}
		}
	}
	if goldenSHA == "" {
		goldenSHA = imgSHA
	}
	return imgSHA, goldenSHA
}

func (a *App) collectBaselineAudioLoudness(ctx context.Context, wsPath string, failedSet map[string]bool, byKey map[string]CIBaselineAsset) {
	packs, err := workspace.ListAudioPacks(wsPath)
	if err != nil {
		return
	}
	loader := a.workspaceAudioLoader(ctx, wsPath)
	for _, f := range packs {
		variants, _, rErr := audio.RenderPack(f.Spec, loader)
		if rErr != nil {
			continue
		}
		rep := audio.AuditRenderedPack(f.Spec, variants, nil)
		seenCue := make(map[string]bool)
		for _, res := range rep.Results {
			if seenCue[res.CueID] {
				continue
			}
			seenCue[res.CueID] = true
			lufsR := round2Float(res.IntegratedLUFS)
			tpR := round2Float(res.TruePeakDBTP)
			key := DomainAudio + ":" + f.ID + "/" + res.CueID
			item := byKey[key]
			item.Key = key
			item.Domain = DomainAudio
			item.ID = f.ID + "/" + res.CueID
			item.Path = filepath.ToSlash(f.ID + "/" + res.File)
			item.LUFS = &lufsR
			item.TruePeakDBTP = &tpR
			item.Passed = !failedSet[key]
			byKey[key] = item
		}
	}
}

func sha256File(absPath string) (string, error) {
	// #nosec G304 -- absPath is jailed within workspace root.
	raw, err := os.ReadFile(absPath)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func round2Float(v float64) float64 { return math.Round(v*100.0) / 100.0 }
func round4Float(v float64) float64 { return math.Round(v*10000.0) / 10000.0 }
