// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// PortraitSummary summarizes one layered live portrait rig discovered in a workspace.
type PortraitSummary struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	LayerCount     int    `json:"layerCount"`
	CanvasWidth    int    `json:"canvasWidth"`
	CanvasHeight   int    `json:"canvasHeight"`
	AuditPassed    bool   `json:"auditPassed"`
	FailCount      int    `json:"failCount"`
	FeedbackStatus string `json:"feedbackStatus"`
	FilePath       string `json:"filePath"`
	StudioURL      string `json:"studioUrl"`
}

// PortraitDetail bundles a portrait rig specification, live QA gate report, and review feedback.
type PortraitDetail struct {
	Spec             portrait.RigSpec        `json:"spec"`
	Audit            portrait.RigAuditReport `json:"audit"`
	Feedback         AssetFeedback           `json:"feedback"`
	FilePath         string                  `json:"filePath"`
	StudioURL        string                  `json:"studioUrl"`
	LayerPreviewURLs map[string]string       `json:"layerPreviewUrls,omitempty"`
}

// ListPortraits lists all portrait rig specifications inside a workspace.
func (a *App) ListPortraits(ctx context.Context, slugOrPath string) ([]PortraitSummary, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	files, err := workspace.ListPortraits(ws.Path)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]PortraitSummary, 0, len(files))
	for _, f := range files {
		sha := jsonSHA256(f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainPortrait, f.ID, sha, func() (bool, int, int) {
			rep, aErr := portrait.AuditRig(f.Spec, portrait.DefaultPhases, portrait.DefaultGrid)
			if aErr != nil {
				return false, 0, 1
			}
			pc, fc := countPortraitAuditStats(rep)
			return rep.Passed, pc, fc
		})
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainPortrait, f.ID)
		out = append(out, PortraitSummary{
			ID:             f.ID,
			Name:           f.Name,
			LayerCount:     f.LayerCount,
			CanvasWidth:    f.CanvasWidth,
			CanvasHeight:   f.CanvasHeight,
			AuditPassed:    passed,
			FailCount:      failCount,
			FeedbackStatus: fb.Status,
			FilePath:       f.FilePath,
			StudioURL:      portraitStudioURL(base, ws.Slug, f.ID, ""),
		})
	}
	return out, nil
}

// GetPortrait loads a portrait rig spec, runs Gates A/B/C/F/U/S6/G, and attaches stored feedback.
func (a *App) GetPortrait(ctx context.Context, slugOrPath, id string) (PortraitDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return PortraitDetail{}, err
	}
	spec, filePath, err := workspace.LoadPortrait(ws.Path, id)
	if err != nil {
		return PortraitDetail{}, err
	}
	return a.buildPortraitDetail(ctx, ws, spec, filePath)
}

// SavePortrait validates and atomically persists a portrait rig spec, records its audit run,
// and publishes realtime SSE invalidations.
func (a *App) SavePortrait(ctx context.Context, slugOrPath, id string, spec portrait.RigSpec) (PortraitDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return PortraitDetail{}, err
	}
	if strings.TrimSpace(id) != "" {
		spec.ID = strings.TrimSpace(id)
	}
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	filePath, err := workspace.SavePortrait(ws.Path, spec)
	if err != nil {
		return PortraitDetail{}, err
	}
	detail, err := a.buildPortraitDetail(ctx, ws, spec, filePath)
	if err != nil {
		return PortraitDetail{}, err
	}
	a.recordPortraitAudit(ctx, ws.Slug, spec.ID, detail.Audit)
	a.PublishTopics(ctx, realtime.TopicPortrait, realtime.TopicWorkspace)
	return detail, nil
}

// CreateSamplePortrait creates and saves a starter 5-layer live portrait rig passing all QA gates.
func (a *App) CreateSamplePortrait(ctx context.Context, slugOrPath, id, name string) (PortraitDetail, error) {
	spec := portrait.SamplePortraitRig(id, name)
	return a.SavePortrait(ctx, slugOrPath, spec.ID, spec)
}

// AuditPortrait evaluates Gates A/B/C/F/U/S6/G with optional custom phases/grid and records the run.
func (a *App) AuditPortrait(ctx context.Context, slugOrPath, id string, phases, grid int) (portrait.RigAuditReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return portrait.RigAuditReport{}, err
	}
	spec, _, err := workspace.LoadPortrait(ws.Path, id)
	if err != nil {
		return portrait.RigAuditReport{}, err
	}
	report, err := portrait.AuditRig(spec, phases, grid)
	if err != nil {
		return portrait.RigAuditReport{}, err
	}
	a.recordPortraitAudit(ctx, ws.Slug, spec.ID, report)
	return report, nil
}

func (a *App) buildPortraitDetail(ctx context.Context, ws store.WorkspaceRecord, spec portrait.RigSpec, filePath string) (PortraitDetail, error) {
	audit, err := portrait.AuditRig(spec, portrait.DefaultPhases, portrait.DefaultGrid)
	if err != nil {
		return PortraitDetail{}, err
	}
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainPortrait, spec.ID)
	return PortraitDetail{
		Spec:             spec,
		Audit:            audit,
		Feedback:         fb,
		FilePath:         filePath,
		StudioURL:        portraitStudioURL(a.StudioBaseURL(ctx), ws.Slug, spec.ID, ""),
		LayerPreviewURLs: resolvePortraitLayerPreviewURLs(ws.Slug, ws.Path, spec),
	}, nil
}

func resolvePortraitLayerPreviewURLs(slug, wsRoot string, spec portrait.RigSpec) map[string]string {
	portraitsDir, err := workspace.ResolvePortraitsDir(wsRoot)
	if err != nil {
		return nil
	}
	wfs := workspace.NewLocalFS(wsRoot)
	urls := make(map[string]string)
	for _, layer := range spec.Layers {
		layerID := strings.TrimSpace(layer.ID)
		if layerID == "" {
			continue
		}
		if u := resolvePortraitLayerFileURL(slug, wsRoot, portraitsDir, spec.ID, layerID, wfs); u != "" {
			urls[layer.ID] = u
		}
	}
	if len(urls) == 0 {
		return nil
	}
	return urls
}

func resolvePortraitLayerFileURL(slug, wsRoot, portraitsDir, rigID, layerID string, wfs *workspace.LocalFS) string {
	// Reject path separators in layerID to keep candidate lookup strictly within portrait layer dirs.
	if strings.ContainsAny(layerID, `/\`) || layerID == "." || layerID == ".." {
		return ""
	}
	bases := []string{
		filepath.Join(portraitsDir, rigID, "layers"),
		filepath.Join(portraitsDir, rigID),
		portraitsDir,
	}
	for _, baseDir := range bases {
		for _, ext := range []string{".png", ".webp"} {
			safe, err := workspace.ResolveSafePath(wsRoot, filepath.Join(baseDir, layerID+ext))
			if err != nil {
				continue
			}
			info, sErr := os.Stat(safe)
			if sErr != nil || info.IsDir() {
				continue
			}
			if rel, rErr := wfs.Rel(safe); rErr == nil && rel != "" {
				return blobPreviewURL(slug, workspace.EncodeRelBlobRef(rel), "")
			}
		}
	}
	return ""
}

func (a *App) recordPortraitAudit(ctx context.Context, slug, targetID string, report portrait.RigAuditReport) {
	if a.store == nil {
		return
	}
	passCount, failCount := countPortraitAuditStats(report)
	raw, _ := json.Marshal(report)
	_, _ = a.store.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: slug,
		Domain:        DomainPortrait,
		TargetID:      targetID,
		Passed:        report.Passed,
		PassCount:     passCount,
		FailCount:     failCount,
		ReportJSON:    string(raw),
	})
}

func countPortraitAuditStats(report portrait.RigAuditReport) (passCount, failCount int) {
	hardGates := []string{
		portrait.GateA, portrait.GateB, portrait.GateC,
		portrait.GateF, portrait.GateU, portrait.GateS6,
	}
	for _, g := range hardGates {
		res, ok := report.Gates[g]
		if !ok {
			continue
		}
		if res.Passed {
			passCount++
		} else {
			failCount++
		}
	}
	return passCount, failCount
}
