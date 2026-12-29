// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png" // Decode PNG tileset textures.
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/webp" // Decode WebP tileset textures.

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// TilesetSummary summarizes one managed tileset & autotile spec inside a workspace.
type TilesetSummary struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	AutotileMode   string  `json:"autotileMode"`
	TileWidth      int     `json:"tileWidth"`
	TileHeight     int     `json:"tileHeight"`
	CoveragePct    float64 `json:"coveragePct"`
	AuditPassed    bool    `json:"auditPassed"`
	FailCount      int     `json:"failCount"`
	FeedbackStatus string  `json:"feedbackStatus"`
	FilePath       string  `json:"filePath"`
	StudioURL      string  `json:"studioUrl"`
}

// TilesetDetail bundles a tileset spec, live TIL001-TIL004 audit report, and review feedback.
type TilesetDetail struct {
	Spec              tileset.TilesetSpec `json:"spec"`
	Audit             tileset.AuditReport `json:"audit"`
	Feedback          AssetFeedback       `json:"feedback"`
	FilePath          string              `json:"filePath"`
	StudioURL         string              `json:"studioUrl"`
	TexturePreviewURL string              `json:"texturePreviewUrl,omitempty"`
}

// ExportTilesetInput configures Godot TileSet / Unity RuleTile export.
type ExportTilesetInput struct {
	Targets        []string
	OutDir         string
	CreateDelivery bool
}

// ExportTilesetResult summarizes written tileset artifacts and provenance.
type ExportTilesetResult struct {
	TilesetID      string                      `json:"tilesetId"`
	Targets        []string                    `json:"targets"`
	ProvenancePath string                      `json:"provenancePath"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
	Artifacts      []workspace.WrittenArtifact `json:"artifacts"`
}

// ListTilesets lists all tileset specs in a workspace.
func (a *App) ListTilesets(ctx context.Context, slugOrPath string) ([]TilesetSummary, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	files, err := workspace.ListTilesets(ws.Path)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]TilesetSummary, 0, len(files))
	for _, f := range files {
		rep := auditTilesetInWorkspace(ws.Path, f.Spec)
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainTileset, f.ID)
		out = append(out, TilesetSummary{
			ID:             f.ID,
			Name:           f.Name,
			AutotileMode:   rep.AutotileMode,
			TileWidth:      f.TileWidth,
			TileHeight:     f.TileHeight,
			CoveragePct:    rep.CoveragePct,
			AuditPassed:    rep.Passed,
			FailCount:      rep.FailCount,
			FeedbackStatus: fb.Status,
			FilePath:       f.FilePath,
			StudioURL:      assetStudioURL(base, ws.Slug, DomainTileset, f.ID, ""),
		})
	}
	return out, nil
}

// GetTileset loads a tileset spec, evaluates TIL001-TIL004 gates, and attaches feedback.
func (a *App) GetTileset(ctx context.Context, slugOrPath, id string) (TilesetDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return TilesetDetail{}, err
	}
	spec, filePath, err := workspace.LoadTileset(ws.Path, id)
	if err != nil {
		return TilesetDetail{}, err
	}
	return a.buildTilesetDetail(ctx, ws, spec, filePath), nil
}

// SaveTileset persists a tileset spec, records its audit run, and publishes SSE invalidations.
func (a *App) SaveTileset(ctx context.Context, slugOrPath, id string, spec tileset.TilesetSpec) (TilesetDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return TilesetDetail{}, err
	}
	if strings.TrimSpace(id) != "" {
		spec.ID = strings.TrimSpace(id)
	}
	filePath, err := workspace.SaveTileset(ws.Path, spec)
	if err != nil {
		return TilesetDetail{}, err
	}
	detail := a.buildTilesetDetail(ctx, ws, spec, filePath)
	a.recordTilesetAudit(ctx, ws.Slug, detail.Audit)
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainTileset, TargetID: spec.ID,
	}, realtime.TopicTileset, realtime.TopicWorkspace)
	return detail, nil
}

// DeleteTileset removes a tileset spec and cleans up indexed review/tag state.
func (a *App) DeleteTileset(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeleteTileset(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainTileset, id)
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainTileset, TargetID: id,
	}, realtime.TopicTileset, realtime.TopicWorkspace)
	return nil
}

// CreateSampleTileset generates and saves a complete 47-tile blob starter tileset.
func (a *App) CreateSampleTileset(ctx context.Context, slugOrPath, id, name string) (TilesetDetail, error) {
	spec := tileset.SampleTilesetSpec(id, name)
	return a.SaveTileset(ctx, slugOrPath, spec.ID, spec)
}

// AuditTileset runs TIL001-TIL004 checks on a tileset spec and records the run.
func (a *App) AuditTileset(ctx context.Context, slugOrPath, id string) (tileset.AuditReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return tileset.AuditReport{}, err
	}
	spec, _, err := workspace.LoadTileset(ws.Path, id)
	if err != nil {
		return tileset.AuditReport{}, err
	}
	rep := auditTilesetInWorkspace(ws.Path, spec)
	a.recordTilesetAudit(ctx, ws.Slug, rep)
	return rep, nil
}

// ExportTileset compiles Godot TileSet (.tres) and/or Unity RuleTile JSON exports.
func (a *App) ExportTileset(ctx context.Context, slugOrPath, id string, in ExportTilesetInput) (ExportTilesetResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportTilesetResult{}, err
	}
	spec, _, err := workspace.LoadTileset(ws.Path, id)
	if err != nil {
		return ExportTilesetResult{}, err
	}
	targets := in.Targets
	if len(targets) == 0 {
		targets = []string{tileset.TargetGodot}
	}
	arts, err := tileset.CompileExports(spec, targets)
	if err != nil {
		return ExportTilesetResult{}, err
	}
	written, provPath, err := workspace.WriteTilesetExports(ws.Path, in.OutDir, spec.ID, arts)
	if err != nil {
		return ExportTilesetResult{}, err
	}
	res := ExportTilesetResult{
		TilesetID:      spec.ID,
		Targets:        targets,
		ProvenancePath: provPath,
		Artifacts:      written,
	}
	paths := make([]string, 0, len(written))
	for _, w := range written {
		paths = append(paths, w.Path)
	}
	if in.CreateDelivery {
		if deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
			WorkspaceSlug: ws.Slug,
			Domain:        DomainTileset,
			TargetID:      spec.ID,
			Title:         fmt.Sprintf("Tileset Export: %s", spec.Name),
			Summary:       fmt.Sprintf("Exported %d tileset artifact(s) for %s", len(written), strings.Join(targets, ", ")),
			ArtifactPaths: paths,
		}); dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:tileset", paths)
	a.PublishTopics(ctx, realtime.TopicTileset, realtime.TopicDelivery)
	return res, nil
}

func (a *App) buildTilesetDetail(ctx context.Context, ws store.WorkspaceRecord, spec tileset.TilesetSpec, filePath string) TilesetDetail {
	audit := auditTilesetInWorkspace(ws.Path, spec)
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainTileset, spec.ID)
	return TilesetDetail{
		Spec:              spec,
		Audit:             audit,
		Feedback:          fb,
		FilePath:          filePath,
		StudioURL:         assetStudioURL(a.StudioBaseURL(ctx), ws.Slug, DomainTileset, spec.ID, ""),
		TexturePreviewURL: resolveTilesetTexturePreviewURL(ws.Slug, ws.Path, spec),
	}
}

func auditTilesetInWorkspace(wsRoot string, spec tileset.TilesetSpec) tileset.AuditReport {
	img := loadTilesetTextureImage(wsRoot, spec)
	return tileset.AuditTilesetWithImage(spec, img)
}

func loadTilesetTextureImage(wsRoot string, spec tileset.TilesetSpec) image.Image {
	rawPath := strings.TrimSpace(spec.TexturePath)
	if rawPath == "" {
		return nil
	}
	const maxTilesetTexBytes = 32 << 20
	for _, cand := range tilesetTextureCandidates(wsRoot, spec, rawPath) {
		safe, err := workspace.ResolveSafePath(cand.jailRoot, cand.rel)
		if err != nil {
			continue
		}
		if _, err := workspace.ResolveSafePath(wsRoot, safe); err != nil {
			continue
		}
		info, sErr := os.Stat(safe)
		if sErr != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxTilesetTexBytes {
			continue
		}
		// #nosec G304 -- safe is strictly jailed inside wsRoot.
		raw, rErr := os.ReadFile(safe)
		if rErr != nil {
			continue
		}
		if _, _, cfgErr := domain.ValidateImageConfigBytes(raw); cfgErr != nil {
			continue
		}
		img, _, decErr := image.Decode(bytes.NewReader(raw))
		if decErr == nil {
			return img
		}
	}
	return nil
}

type tilesetTextureCandidate struct {
	jailRoot string
	rel      string
}

func tilesetTextureCandidates(wsRoot string, spec tileset.TilesetSpec, raw string) []tilesetTextureCandidate {
	if strings.HasPrefix(raw, "res://") {
		cfg, err := workspace.LoadConfig(wsRoot)
		if err != nil {
			return nil
		}
		mapped := workspace.ResolveResourcePath(cfg, raw)
		if mapped == "" {
			return nil
		}
		return []tilesetTextureCandidate{{wsRoot, mapped}}
	}
	candidates := []tilesetTextureCandidate{{wsRoot, raw}}
	if tilesetsDir, err := workspace.ResolveTilesetsDir(wsRoot); err == nil {
		candidates = append(candidates,
			tilesetTextureCandidate{tilesetsDir, raw},
			tilesetTextureCandidate{filepath.Join(tilesetsDir, spec.ID), raw},
		)
	}
	return candidates
}

func resolveTilesetTexturePreviewURL(slug, wsRoot string, spec tileset.TilesetSpec) string {
	raw := strings.TrimSpace(spec.TexturePath)
	if raw == "" {
		return ""
	}
	candidates := tilesetTextureCandidates(wsRoot, spec, raw)
	wfs := workspace.NewLocalFS(wsRoot)
	for _, cand := range candidates {
		safe, err := workspace.ResolveSafePath(cand.jailRoot, cand.rel)
		if err != nil {
			continue
		}
		if _, err := workspace.ResolveSafePath(wsRoot, safe); err != nil {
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
	return ""
}

func (a *App) recordTilesetAudit(ctx context.Context, slug string, report tileset.AuditReport) {
	if a.store == nil {
		return
	}
	raw, _ := json.Marshal(report)
	_, _ = a.store.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: slug,
		Domain:        DomainTileset,
		TargetID:      report.TilesetID,
		Passed:        report.Passed,
		PassCount:     report.PassCount,
		FailCount:     report.FailCount,
		ReportJSON:    string(raw),
	})
}
