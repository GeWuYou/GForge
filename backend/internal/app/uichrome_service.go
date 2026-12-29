// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// UIChromeSummary summarizes one UI chrome 9-slice spec discovered in a workspace.
type UIChromeSummary struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	PlateCount     int                  `json:"plateCount"`
	PaletteRef     *uichrome.PaletteRef `json:"paletteRef,omitempty"`
	AuditPassed    bool                 `json:"auditPassed"`
	FailCount      int                  `json:"failCount"`
	FeedbackStatus string               `json:"feedbackStatus"`
	FilePath       string               `json:"filePath"`
	StudioURL      string               `json:"studioUrl"`
}

// BakedPlatePreview carries one baked 9-slice plate/state preview descriptor backed by BlobStore.
type BakedPlatePreview struct {
	PlateID    string `json:"plateId"`
	State      string `json:"state"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	PreviewURL string `json:"previewUrl"`
	DataURL    string `json:"dataUrl,omitempty"`
	SHA256     string `json:"sha256"`
	ByteSize   int64  `json:"byteSize,omitempty"`
	MIMEType   string `json:"mimeType,omitempty"`
}

// UIChromeDetail bundles a UI chrome spec, resolved 7-stop ramp, baked previews, audit report, and feedback.
type UIChromeDetail struct {
	Spec         uichrome.ChromeSpec        `json:"spec"`
	ResolvedRamp [7]string                  `json:"resolvedRamp"`
	BakedPlates  []BakedPlatePreview        `json:"bakedPlates"`
	Audit        uichrome.ChromeAuditReport `json:"audit"`
	Feedback     AssetFeedback              `json:"feedback"`
	FilePath     string                     `json:"filePath"`
	StudioURL    string                     `json:"studioUrl"`
}

// ExportUIChromeInput configures deterministic UI chrome export compilation.
type ExportUIChromeInput struct {
	Targets        []string
	OutDir         string
	CreateDelivery bool
}

// ExportUIChromeResult summarizes written UI chrome export artifacts and optional delivery link.
type ExportUIChromeResult struct {
	ChromeID       string                      `json:"chromeId"`
	OutDir         string                      `json:"outDir"`
	ProvenancePath string                      `json:"provenancePath"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
	Artifacts      []workspace.WrittenArtifact `json:"artifacts"`
}

// ListUIChromes lists all UI chrome 9-slice specifications in a workspace.
func (a *App) ListUIChromes(ctx context.Context, slugOrPath string) ([]UIChromeSummary, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	files, err := workspace.ListUIChromes(ws.Path)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]UIChromeSummary, 0, len(files))
	for _, f := range files {
		sha := uiChromeCompositeSHA(ws.Path, f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainUIChrome, f.ID, sha, func() (bool, int, int) {
			ramp := resolveChromeRamp(ws.Path, f.Spec)
			audit := uichrome.AuditChromeSpec(f.Spec, ramp)
			return audit.Passed, audit.PassCount, audit.FailCount
		})
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainUIChrome, f.ID)
		out = append(out, UIChromeSummary{
			ID:             f.ID,
			Name:           f.Name,
			PlateCount:     f.PlateCount,
			PaletteRef:     f.PaletteRef,
			AuditPassed:    passed,
			FailCount:      failCount,
			FeedbackStatus: fb.Status,
			FilePath:       f.FilePath,
			StudioURL:      uiChromeStudioURL(base, ws.Slug, f.ID, ""),
		})
	}
	return out, nil
}

// GetUIChrome loads a UI chrome spec, resolves its linked palette ramp, bakes previews,
// runs UIB001-UIB005 audits, and attaches stored human review feedback.
func (a *App) GetUIChrome(ctx context.Context, slugOrPath, id string) (UIChromeDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return UIChromeDetail{}, err
	}
	spec, filePath, err := workspace.LoadUIChrome(ws.Path, id)
	if err != nil {
		return UIChromeDetail{}, err
	}
	return a.buildUIChromeDetail(ctx, ws, spec, filePath)
}

// SaveUIChrome validates and atomically persists a UI chrome spec, records its audit run,
// and publishes realtime SSE invalidations.
func (a *App) SaveUIChrome(ctx context.Context, slugOrPath, id string, spec uichrome.ChromeSpec) (UIChromeDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return UIChromeDetail{}, err
	}
	if strings.TrimSpace(id) != "" {
		spec.ID = strings.TrimSpace(id)
	}
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	filePath, err := workspace.SaveUIChrome(ws.Path, spec)
	if err != nil {
		return UIChromeDetail{}, err
	}
	detail, err := a.buildUIChromeDetail(ctx, ws, spec, filePath)
	if err != nil {
		return UIChromeDetail{}, err
	}
	a.recordUIChromeAudit(ctx, ws.Slug, detail.Audit)
	a.PublishTopics(ctx, realtime.TopicUIChrome, realtime.TopicWorkspace)
	return detail, nil
}

// CreateSampleUIChrome creates and saves a starter 3-plate 9-slice UI chrome spec.
func (a *App) CreateSampleUIChrome(ctx context.Context, slugOrPath, id, name, paletteID, biomeID string) (UIChromeDetail, error) {
	spec := uichrome.SampleChromeSpec(id, name, paletteID, biomeID)
	return a.SaveUIChrome(ctx, slugOrPath, spec.ID, spec)
}

// AuditUIChrome runs UIB001-UIB005 gates against a saved UI chrome spec and records the run.
func (a *App) AuditUIChrome(ctx context.Context, slugOrPath, id string) (uichrome.ChromeAuditReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return uichrome.ChromeAuditReport{}, err
	}
	spec, _, err := workspace.LoadUIChrome(ws.Path, id)
	if err != nil {
		return uichrome.ChromeAuditReport{}, err
	}
	ramp := resolveChromeRamp(ws.Path, spec)
	report := uichrome.AuditChromeSpec(spec, ramp)
	a.recordUIChromeAudit(ctx, ws.Slug, report)
	return report, nil
}

// ExportUIChrome compiles PNG/.import and/or Godot .tres assets, updates SOURCE.md provenance,
// and optionally creates a clickable Studio delivery link.
func (a *App) ExportUIChrome(ctx context.Context, slugOrPath, id string, in ExportUIChromeInput) (ExportUIChromeResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportUIChromeResult{}, err
	}
	spec, _, err := workspace.LoadUIChrome(ws.Path, id)
	if err != nil {
		return ExportUIChromeResult{}, err
	}
	targets := in.Targets
	if len(targets) == 0 {
		targets = []string{uichrome.TargetAll}
	}
	cfg, cfgErr := workspace.LoadConfig(ws.Path)
	outDir := strings.TrimSpace(in.OutDir)
	if outDir == "" {
		if cfgErr == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
			outDir = filepath.Join(cfg.Paths.Exports, "ui-chrome")
		} else {
			outDir = filepath.Join("exports", "ui-chrome")
		}
	}
	godotResRoot := ""
	if cfgErr == nil {
		godotResRoot = cfg.Project.GodotResRoot
	}
	ramp := resolveChromeRamp(ws.Path, spec)
	compiled, err := uichrome.CompileExportsWithOptions(spec, ramp, targets, uichrome.ExportOptions{
		GodotResPrefix: computeGodotResPrefix(ws.Path, godotResRoot, outDir),
	})
	if err != nil {
		return ExportUIChromeResult{}, err
	}
	written, provPath, err := workspace.WriteUIChromeExports(ws.Path, outDir, compiled)
	if err != nil {
		return ExportUIChromeResult{}, err
	}
	res := ExportUIChromeResult{
		ChromeID:       spec.ID,
		OutDir:         outDir,
		ProvenancePath: provPath,
		Artifacts:      written,
	}
	paths := make([]string, 0, len(written))
	for _, w := range written {
		paths = append(paths, w.Path)
	}
	if in.CreateDelivery {
		deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
			WorkspaceSlug: ws.Slug,
			Domain:        DomainUIChrome,
			TargetID:      spec.ID,
			Title:         fmt.Sprintf("UI Chrome Export: %s", spec.Name),
			Summary:       fmt.Sprintf("Exported %d artifact(s) to %s", len(written), outDir),
			ArtifactPaths: paths,
		})
		if dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:uichrome", paths)
	a.PublishTopics(ctx, realtime.TopicUIChrome, realtime.TopicDelivery)
	return res, nil
}

func (a *App) buildUIChromeDetail(ctx context.Context, ws store.WorkspaceRecord, spec uichrome.ChromeSpec, filePath string) (UIChromeDetail, error) {
	ramp := resolveChromeRamp(ws.Path, spec)
	baked, err := uichrome.BakeAllPlates(spec, ramp)
	if err != nil {
		return UIChromeDetail{}, err
	}
	previews := make([]BakedPlatePreview, 0, len(baked))
	for _, b := range baked {
		prevURL, blobMeta := a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, b.PNGBytes, fmt.Sprintf("%s_%s.png", b.PlateID, b.State), "image/png")
		previews = append(previews, BakedPlatePreview{
			PlateID:    b.PlateID,
			State:      b.State,
			Width:      b.Width,
			Height:     b.Height,
			PreviewURL: prevURL,
			SHA256:     b.SHA256,
			ByteSize:   blobMeta.ByteSize,
			MIMEType:   "image/png",
		})
	}
	audit := uichrome.AuditChromeSpec(spec, ramp)
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainUIChrome, spec.ID)
	return UIChromeDetail{
		Spec:         spec,
		ResolvedRamp: ramp,
		BakedPlates:  previews,
		Audit:        audit,
		Feedback:     fb,
		FilePath:     filePath,
		StudioURL:    uiChromeStudioURL(a.StudioBaseURL(ctx), ws.Slug, spec.ID, ""),
	}, nil
}

func (a *App) recordUIChromeAudit(ctx context.Context, slug string, report uichrome.ChromeAuditReport) {
	if a.store == nil {
		return
	}
	raw, _ := json.Marshal(report)
	_, _ = a.store.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: slug,
		Domain:        DomainUIChrome,
		TargetID:      report.ChromeID,
		Passed:        report.Passed,
		PassCount:     report.PassCount,
		FailCount:     report.FailCount,
		ReportJSON:    string(raw),
	})
}

func resolveChromeRamp(wsPath string, spec uichrome.ChromeSpec) [7]string {
	if spec.PaletteRef != nil && strings.TrimSpace(spec.PaletteRef.PaletteID) != "" {
		if palSpec, _, err := workspace.LoadPalette(wsPath, strings.TrimSpace(spec.PaletteRef.PaletteID)); err == nil {
			if ramp, ok := uichrome.ResolveRampFromPalette(palSpec, strings.TrimSpace(spec.PaletteRef.BiomeID)); ok {
				return ramp
			}
		}
	}
	for _, hexStr := range spec.RampHex {
		if strings.TrimSpace(hexStr) == "" {
			return uichrome.DefaultRampHex()
		}
	}
	return spec.RampHex
}

// ValidateUIChromeTarget checks whether a target string is a supported export target.
func ValidateUIChromeTarget(target string) error {
	switch target {
	case uichrome.TargetPNG, uichrome.TargetGodot, uichrome.TargetAll:
		return nil
	default:
		return domain.InvalidInputError("unsupported ui-chrome export target: "+target, nil)
	}
}

func computeGodotResPrefix(wsRoot, godotResRoot, outDir string) string {
	relOut := strings.TrimSpace(outDir)
	if filepath.IsAbs(relOut) {
		if r, err := filepath.Rel(wsRoot, relOut); err == nil && !strings.HasPrefix(r, "..") {
			relOut = r
		}
	}
	relOut = strings.Trim(filepath.ToSlash(filepath.Clean(relOut)), "/")
	if relOut == "." {
		relOut = ""
	}
	resRoot := strings.Trim(filepath.ToSlash(strings.TrimSpace(godotResRoot)), "/")
	if resRoot != "" && resRoot != "." {
		if relOut == resRoot {
			return ""
		}
		if strings.HasPrefix(relOut, resRoot+"/") {
			return strings.TrimPrefix(relOut, resRoot+"/")
		}
	}
	return relOut
}
