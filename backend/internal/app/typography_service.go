// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// TypographySummary summarizes one managed typography & localization QA spec in a workspace.
type TypographySummary struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	FontFamily       string  `json:"fontFamily"`
	LocaleCount      int     `json:"localeCount"`
	GlyphCoveragePct float64 `json:"glyphCoveragePct"`
	OverflowCount    int     `json:"overflowCount"`
	AuditPassed      bool    `json:"auditPassed"`
	FailCount        int     `json:"failCount"`
	FeedbackStatus   string  `json:"feedbackStatus"`
	FilePath         string  `json:"filePath"`
	StudioURL        string  `json:"studioUrl"`
}

// TypographyDetail bundles a typography spec, TYP001-TYP004 audit report, and review feedback.
type TypographyDetail struct {
	Spec      typography.TypographySpec `json:"spec"`
	Audit     typography.AuditReport    `json:"audit"`
	Feedback  AssetFeedback             `json:"feedback"`
	FilePath  string                    `json:"filePath"`
	StudioURL string                    `json:"studioUrl"`
}

// ExportTypographyInput configures BMFont / Godot / Unity / CSS typography metrics export.
type ExportTypographyInput struct {
	Targets        []string
	OutDir         string
	CreateDelivery bool
}

// ExportTypographyResult summarizes written typography artifacts and provenance.
type ExportTypographyResult struct {
	TypographyID   string                      `json:"typographyId"`
	Targets        []string                    `json:"targets"`
	ProvenancePath string                      `json:"provenancePath"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
	Artifacts      []workspace.WrittenArtifact `json:"artifacts"`
}

// ListTypography lists all typography & localization QA specs in a workspace.
func (a *App) ListTypography(ctx context.Context, slugOrPath string) ([]TypographySummary, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	files, err := workspace.ListTypography(ws.Path)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]TypographySummary, 0, len(files))
	for _, f := range files {
		rep := auditTypographyInWorkspace(ws.Path, f.Spec)
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainTypography, f.ID)
		out = append(out, TypographySummary{
			ID:               f.ID,
			Name:             f.Name,
			FontFamily:       f.FontFamily,
			LocaleCount:      f.LocaleCount,
			GlyphCoveragePct: rep.GlyphCoveragePct,
			OverflowCount:    rep.OverflowCount,
			AuditPassed:      rep.Passed,
			FailCount:        rep.FailCount,
			FeedbackStatus:   fb.Status,
			FilePath:         f.FilePath,
			StudioURL:        assetStudioURL(base, ws.Slug, DomainTypography, f.ID, ""),
		})
	}
	return out, nil
}

// GetTypography loads a typography spec, runs TYP001-TYP004 checks, and attaches feedback.
func (a *App) GetTypography(ctx context.Context, slugOrPath, id string) (TypographyDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return TypographyDetail{}, err
	}
	spec, filePath, err := workspace.LoadTypography(ws.Path, id)
	if err != nil {
		return TypographyDetail{}, err
	}
	return a.buildTypographyDetail(ctx, ws, spec, filePath), nil
}

// SaveTypography persists a typography spec, records its audit run, and publishes SSE invalidations.
func (a *App) SaveTypography(ctx context.Context, slugOrPath, id string, spec typography.TypographySpec) (TypographyDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return TypographyDetail{}, err
	}
	if strings.TrimSpace(id) != "" {
		spec.ID = strings.TrimSpace(id)
	}
	filePath, err := workspace.SaveTypography(ws.Path, spec)
	if err != nil {
		return TypographyDetail{}, err
	}
	detail := a.buildTypographyDetail(ctx, ws, spec, filePath)
	a.recordTypographyAudit(ctx, ws.Slug, detail.Audit)
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainTypography, TargetID: spec.ID,
	}, realtime.TopicTypography, realtime.TopicWorkspace)
	return detail, nil
}

// DeleteTypography removes a typography spec and cleans up indexed review/tag state.
func (a *App) DeleteTypography(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeleteTypography(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainTypography, id)
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainTypography, TargetID: id,
	}, realtime.TopicTypography, realtime.TopicWorkspace)
	return nil
}

// CreateSampleTypography generates and saves a multilingual starter typography spec.
func (a *App) CreateSampleTypography(ctx context.Context, slugOrPath, id, name string) (TypographyDetail, error) {
	spec := typography.SampleTypographySpec(id, name)
	return a.SaveTypography(ctx, slugOrPath, spec.ID, spec)
}

// AuditTypography runs TYP001-TYP004 checks and records the run.
func (a *App) AuditTypography(ctx context.Context, slugOrPath, id string) (typography.AuditReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return typography.AuditReport{}, err
	}
	spec, _, err := workspace.LoadTypography(ws.Path, id)
	if err != nil {
		return typography.AuditReport{}, err
	}
	fontBytes, fontErr := loadTypographyFontBytes(ws.Path, spec)
	if fontErr != nil {
		return typography.AuditReport{}, fontErr
	}
	rep := typography.AuditTypographyWithFont(spec, fontBytes)
	a.recordTypographyAudit(ctx, ws.Slug, rep)
	return rep, nil
}

// ExportTypography compiles BMFont / Godot / Unity / CSS typography metrics artifacts.
func (a *App) ExportTypography(ctx context.Context, slugOrPath, id string, in ExportTypographyInput) (ExportTypographyResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportTypographyResult{}, err
	}
	spec, _, err := workspace.LoadTypography(ws.Path, id)
	if err != nil {
		return ExportTypographyResult{}, err
	}
	targets := in.Targets
	if len(targets) == 0 {
		targets = []string{typography.TargetBMFont, typography.TargetGodot}
	}
	fontBytes, err := loadTypographyFontBytes(ws.Path, spec)
	if err != nil {
		return ExportTypographyResult{}, err
	}
	arts, err := typography.CompileExportsWithFont(spec, targets, fontBytes)
	if err != nil {
		return ExportTypographyResult{}, err
	}
	written, provPath, err := workspace.WriteTypographyExports(ws.Path, in.OutDir, spec.ID, arts)
	if err != nil {
		return ExportTypographyResult{}, err
	}
	res := ExportTypographyResult{
		TypographyID:   spec.ID,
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
			Domain:        DomainTypography,
			TargetID:      spec.ID,
			Title:         fmt.Sprintf("Typography Export: %s", spec.Name),
			Summary:       fmt.Sprintf("Exported %d font/typography artifact(s) for %s", len(written), strings.Join(targets, ", ")),
			ArtifactPaths: paths,
		}); dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:typography", paths)
	a.PublishTopics(ctx, realtime.TopicTypography, realtime.TopicDelivery)
	return res, nil
}

func loadTypographyFontBytes(wsRoot string, spec typography.TypographySpec) ([]byte, error) {
	rawPath := strings.TrimSpace(spec.FontPath)
	if rawPath == "" {
		return nil, nil
	}
	const maxFontBytes = 32 << 20
	candidates := []string{rawPath}
	if typoDir, err := workspace.ResolveTypographyDir(wsRoot); err == nil {
		candidates = append(candidates, filepath.Join(typoDir, rawPath), filepath.Join(typoDir, spec.ID, rawPath))
	}
	for _, cand := range candidates {
		safe, err := workspace.ResolveSafePath(wsRoot, cand)
		if err != nil {
			continue
		}
		info, sErr := os.Stat(safe)
		if sErr != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxFontBytes {
			continue
		}
		// #nosec G304 -- safe is strictly jailed inside wsRoot.
		if data, rErr := os.ReadFile(safe); rErr == nil && len(data) > 0 {
			return data, nil
		}
	}
	return nil, domain.InvalidInputError(fmt.Sprintf("typography fontPath %q could not be loaded", rawPath), nil)
}

func auditTypographyInWorkspace(wsRoot string, spec typography.TypographySpec) typography.AuditReport {
	fontBytes, err := loadTypographyFontBytes(wsRoot, spec)
	if err != nil {
		rep := typography.AuditTypography(spec)
		rep.Passed = false
		rep.FailCount++
		rep.Findings = append(rep.Findings, typography.GateFinding{
			Gate:      typography.GateTYP001,
			Passed:    false,
			Severity:  "error",
			Metric:    0,
			Threshold: 100.0,
			Message:   err.Error(),
		})
		return rep
	}
	return typography.AuditTypographyWithFont(spec, fontBytes)
}

func (a *App) buildTypographyDetail(ctx context.Context, ws store.WorkspaceRecord, spec typography.TypographySpec, filePath string) TypographyDetail {
	audit := auditTypographyInWorkspace(ws.Path, spec)
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainTypography, spec.ID)
	return TypographyDetail{
		Spec:      spec,
		Audit:     audit,
		Feedback:  fb,
		FilePath:  filePath,
		StudioURL: assetStudioURL(a.StudioBaseURL(ctx), ws.Slug, DomainTypography, spec.ID, ""),
	}
}

func (a *App) recordTypographyAudit(ctx context.Context, slug string, report typography.AuditReport) {
	if a.store == nil {
		return
	}
	raw, _ := json.Marshal(report)
	_, _ = a.store.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: slug,
		Domain:        DomainTypography,
		TargetID:      report.TypographyID,
		Passed:        report.Passed,
		PassCount:     report.PassCount,
		FailCount:     report.FailCount,
		ReportJSON:    string(raw),
	})
}
