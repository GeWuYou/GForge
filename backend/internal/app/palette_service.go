// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// PaletteSummary summarizes one biome theme file in a workspace.
type PaletteSummary struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	StyleProfile   string `json:"styleProfile"`
	BiomeCount     int    `json:"biomeCount"`
	FilePath       string `json:"filePath"`
	AuditPassed    bool   `json:"auditPassed"`
	FeedbackStatus string `json:"feedbackStatus"`
	StudioURL      string `json:"studioUrl"`
}

// PaletteDetail bundles spec, synthesized ramps, audit report, and human feedback.
type PaletteDetail struct {
	Spec        palette.BiomeThemeSpec     `json:"spec"`
	Synthesized []palette.SynthesizedBiome `json:"synthesized"`
	Audit       palette.AuditReport        `json:"audit"`
	Feedback    palette.Feedback           `json:"feedback"`
	FilePath    string                     `json:"filePath"`
	StudioURL   string                     `json:"studioUrl"`
}

// ExtractImageInput accepts either a workspace-relative path or base64 image payload.
type ExtractImageInput struct {
	BiomeID    string
	BiomeName  string
	Path       string
	Filename   string
	DataBase64 string
}

// ExtractPaletteInput configures reference screenshot extraction.
type ExtractPaletteInput struct {
	PaletteID    string
	PaletteName  string
	ClusterCount int
	Images       []ExtractImageInput
}

// ExtractPaletteResult returns raw extraction metrics and a ready-to-save suggested BiomeThemeSpec.
type ExtractPaletteResult struct {
	Results       []palette.ExtractedImageResult `json:"results"`
	SuggestedSpec palette.BiomeThemeSpec         `json:"suggestedSpec"`
}

// ExportPaletteInput configures deterministic multi-target compilation.
type ExportPaletteInput struct {
	Targets        []string
	OutDir         string
	CreateDelivery bool
}

// ExportPaletteResult summarizes written artifacts, provenance path, and optional delivery link.
type ExportPaletteResult struct {
	PaletteID      string                      `json:"paletteId"`
	OutDir         string                      `json:"outDir"`
	ProvenancePath string                      `json:"provenancePath"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
	Artifacts      []workspace.WrittenArtifact `json:"artifacts"`
}

// ListPalettes lists all biome theme specs inside a workspace.
func (a *App) ListPalettes(ctx context.Context, slugOrPath string) ([]PaletteSummary, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	files, err := workspace.ListPalettes(ws.Path)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]PaletteSummary, 0, len(files))
	for _, f := range files {
		audit := palette.AuditTheme(f.Spec)
		fb, _ := a.GetPaletteFeedback(ctx, ws.Slug, f.ID)
		out = append(out, PaletteSummary{
			ID:             f.ID,
			Name:           f.Name,
			StyleProfile:   f.StyleProfile,
			BiomeCount:     f.BiomeCount,
			FilePath:       f.FilePath,
			AuditPassed:    audit.Passed,
			FeedbackStatus: fb.Status,
			StudioURL:      paletteStudioURL(base, ws.Slug, f.ID, ""),
		})
	}
	return out, nil
}

// GetPalette loads a biome theme, synthesizes ramps, runs PAL001-PAL004, and attaches feedback.
func (a *App) GetPalette(ctx context.Context, slugOrPath, id string) (PaletteDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return PaletteDetail{}, err
	}
	spec, filePath, err := workspace.LoadPalette(ws.Path, id)
	if err != nil {
		return PaletteDetail{}, err
	}
	return a.buildPaletteDetail(ctx, ws.Slug, spec, filePath), nil
}

// SavePalette validates and atomically writes a biome theme to disk, then publishes SSE.
func (a *App) SavePalette(ctx context.Context, slugOrPath, id string, spec palette.BiomeThemeSpec) (PaletteDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return PaletteDetail{}, err
	}
	if strings.TrimSpace(id) != "" {
		spec.ID = strings.TrimSpace(id)
	}
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	filePath, err := workspace.SavePalette(ws.Path, spec)
	if err != nil {
		return PaletteDetail{}, err
	}
	detail := a.buildPaletteDetail(ctx, ws.Slug, spec, filePath)
	a.recordAudit(ctx, ws.Slug, detail.Audit)
	a.PublishTopics(ctx, realtime.TopicPalette, realtime.TopicWorkspace)
	return detail, nil
}

// AuditPalette runs PAL001-PAL004 gates and records the audit run in SQLite.
func (a *App) AuditPalette(ctx context.Context, slugOrPath, id string) (palette.AuditReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return palette.AuditReport{}, err
	}
	spec, _, err := workspace.LoadPalette(ws.Path, id)
	if err != nil {
		return palette.AuditReport{}, err
	}
	report := palette.AuditTheme(spec)
	a.recordAudit(ctx, ws.Slug, report)
	return report, nil
}

// ExtractPalette extracts OKLCH clusters and builds a suggested multi-biome theme spec from images.
func (a *App) ExtractPalette(ctx context.Context, slugOrPath string, in ExtractPaletteInput) (ExtractPaletteResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExtractPaletteResult{}, err
	}
	if len(in.Images) == 0 {
		return ExtractPaletteResult{}, domain.InvalidInputError("at least one image is required", nil)
	}
	k := in.ClusterCount
	if k <= 0 {
		k = 8
	}

	results := make([]palette.ExtractedImageResult, 0, len(in.Images))
	biomes := make([]palette.BiomeSpec, 0, len(in.Images))
	styleProfile := palette.StyleHighKeyStylized

	for idx, img := range in.Images {
		if strings.TrimSpace(img.Path) != "" {
			safePath, pErr := jailPathForContext(ctx, ws.Path, img.Path)
			if pErr != nil {
				return ExtractPaletteResult{}, pErr
			}
			img.Path = safePath
		}
		raw, source, biomeID, biomeName, readErr := readExtractInput(ws.Path, img, idx)
		if readErr != nil {
			return ExtractPaletteResult{}, readErr
		}
		res, biomeSpec, extErr := palette.ExtractFromImageBytes(biomeID, biomeName, source, raw, k)
		if extErr != nil {
			return ExtractPaletteResult{}, domain.InvalidInputError(fmt.Sprintf("extract image %s: %v", source, extErr), map[string]string{"source": source})
		}
		if idx == 0 && res.KeyProfile != "" {
			styleProfile = res.KeyProfile
		}
		results = append(results, res)
		biomes = append(biomes, biomeSpec)
	}

	pid := normalizeSlug(in.PaletteID)
	if pid == "" {
		pid = "extracted-biomes"
	}
	pname := strings.TrimSpace(in.PaletteName)
	if pname == "" {
		pname = "Extracted Biome Themes"
	}

	spec := palette.BiomeThemeSpec{
		SchemaVersion: 1,
		ID:            pid,
		Name:          pname,
		StyleProfile:  styleProfile,
		Budget:        palette.DefaultBudget(),
		Biomes:        biomes,
	}
	return ExtractPaletteResult{
		Results:       results,
		SuggestedSpec: spec,
	}, nil
}

// ExportPalette compiles requested targets deterministically and updates SOURCE.md provenance.
func (a *App) ExportPalette(ctx context.Context, slugOrPath, id string, in ExportPaletteInput) (ExportPaletteResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportPaletteResult{}, err
	}
	spec, _, err := workspace.LoadPalette(ws.Path, id)
	if err != nil {
		return ExportPaletteResult{}, err
	}
	if len(in.Targets) == 0 {
		return ExportPaletteResult{}, domain.InvalidInputError("at least one export target is required", nil)
	}
	cfg, cfgErr := workspace.LoadConfig(ws.Path)
	outDir := strings.TrimSpace(in.OutDir)
	if outDir == "" {
		if cfgErr == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
			outDir = filepath.Join(cfg.Paths.Exports, "palettes", spec.ID)
		} else {
			outDir = filepath.Join("exports", "palettes", spec.ID)
		}
	}
	godotResRoot := ""
	if cfgErr == nil {
		godotResRoot = cfg.Project.GodotResRoot
	}
	compiled, err := palette.CompileExportsWithOptions(spec, in.Targets, palette.ExportOptions{
		GodotResPrefix: computeGodotResPrefix(ws.Path, godotResRoot, outDir),
	})
	if err != nil {
		return ExportPaletteResult{}, err
	}
	written, provPath, err := workspace.WriteExports(ws.Path, outDir, compiled)
	if err != nil {
		return ExportPaletteResult{}, err
	}
	res := ExportPaletteResult{
		PaletteID:      spec.ID,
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
			Domain:        "palette",
			TargetID:      spec.ID,
			Title:         fmt.Sprintf("Palette Export: %s", spec.Name),
			Summary:       fmt.Sprintf("Exported %d artifact(s) to %s", len(written), outDir),
			ArtifactPaths: paths,
		})
		if dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:palette", paths)
	a.PublishTopics(ctx, realtime.TopicPalette, realtime.TopicDelivery)
	return res, nil
}

// GetPaletteFeedback returns structured human review feedback from disk or SQLite.
func (a *App) GetPaletteFeedback(ctx context.Context, slugOrPath, paletteID string) (palette.Feedback, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return palette.Feedback{}, err
	}
	if fb, loadErr := workspace.LoadFeedback(ws.Path, paletteID); loadErr == nil {
		return fb, nil
	}
	if a.store != nil {
		if rec, dbErr := a.store.GetFeedback(ctx, ws.Slug, paletteID); dbErr == nil {
			var notes []palette.FeedbackNote
			if strings.TrimSpace(rec.BiomeNotesJSON) != "" {
				_ = json.Unmarshal([]byte(rec.BiomeNotesJSON), &notes)
			}
			return palette.Feedback{
				SchemaVersion: 1,
				PaletteID:     paletteID,
				UpdatedAt:     rec.UpdatedAt.UTC().Format(time.RFC3339),
				Status:        rec.Status,
				Notes:         rec.Notes,
				BiomeNotes:    notes,
			}, nil
		}
	}
	return palette.Feedback{
		SchemaVersion: 1,
		PaletteID:     paletteID,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
		Status:        palette.FeedbackPending,
	}, nil
}

// SavePaletteFeedback persists structured human review feedback to both disk and SQLite.
func (a *App) SavePaletteFeedback(ctx context.Context, slugOrPath, paletteID string, fb palette.Feedback) (palette.Feedback, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return palette.Feedback{}, err
	}
	fb.SchemaVersion = 1
	fb.PaletteID = paletteID
	fb.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(fb.Status) == "" {
		fb.Status = palette.FeedbackPending
	}
	if _, err := workspace.SaveFeedback(ws.Path, fb); err != nil {
		return palette.Feedback{}, err
	}
	notesJSON, _ := json.Marshal(fb.BiomeNotes)
	if a.store != nil {
		_, _ = a.store.UpsertFeedback(ctx, store.FeedbackRecord{
			WorkspaceSlug:  ws.Slug,
			PaletteID:      paletteID,
			Status:         fb.Status,
			Notes:          fb.Notes,
			BiomeNotesJSON: string(notesJSON),
		})
		_, _ = a.store.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
			WorkspaceSlug: ws.Slug,
			Domain:        "palette",
			TargetID:      paletteID,
			Status:        fb.Status,
			Notes:         fb.Notes,
			DetailJSON:    string(notesJSON),
		})
	}
	a.PublishTopics(ctx, realtime.TopicPalette)
	return fb, nil
}

func (a *App) buildPaletteDetail(ctx context.Context, slug string, spec palette.BiomeThemeSpec, filePath string) PaletteDetail {
	fb, _ := a.GetPaletteFeedback(ctx, slug, spec.ID)
	return PaletteDetail{
		Spec:        spec,
		Synthesized: palette.SynthesizeTheme(spec),
		Audit:       palette.AuditTheme(spec),
		Feedback:    fb,
		FilePath:    filePath,
		StudioURL:   paletteStudioURL(a.StudioBaseURL(ctx), slug, spec.ID, ""),
	}
}

func (a *App) recordAudit(ctx context.Context, slug string, report palette.AuditReport) {
	if a.store == nil {
		return
	}
	raw, _ := json.Marshal(report)
	_, _ = a.store.RecordAuditRun(ctx, store.AuditRunRecord{
		WorkspaceSlug: slug,
		PaletteID:     report.PaletteID,
		Passed:        report.Passed,
		PassCount:     report.PassCount,
		FailCount:     report.FailCount,
		ReportJSON:    string(raw),
	})
	_, _ = a.store.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: slug,
		Domain:        "palette",
		TargetID:      report.PaletteID,
		Passed:        report.Passed,
		PassCount:     report.PassCount,
		FailCount:     report.FailCount,
		ReportJSON:    string(raw),
	})
}

func readExtractInput(wsRoot string, img ExtractImageInput, idx int) ([]byte, string, string, string, error) {
	raw, source, err := loadExtractImageBytes(wsRoot, img, idx)
	if err != nil {
		return nil, "", "", "", err
	}
	baseName := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	biomeID := firstNonEmpty(normalizeSlug(img.BiomeID), normalizeSlug(baseName), fmt.Sprintf("biome-%d", idx+1))
	biomeName := firstNonEmpty(strings.TrimSpace(img.BiomeName), baseName, fmt.Sprintf("Biome %d", idx+1))
	return raw, source, biomeID, biomeName, nil
}

const maxExtractImageBytes = 32 << 20

func loadExtractImageBytes(wsRoot string, img ExtractImageInput, idx int) ([]byte, string, error) {
	if strings.TrimSpace(img.DataBase64) != "" {
		payload := img.DataBase64
		if comma := strings.Index(payload, ","); strings.HasPrefix(payload, "data:") && comma > 0 {
			payload = payload[comma+1:]
		}
		trimmed := strings.TrimSpace(payload)
		if len(trimmed) > base64.StdEncoding.EncodedLen(maxExtractImageBytes)+4 {
			return nil, "", domain.InvalidInputError(fmt.Sprintf("base64 image payload exceeds %d byte limit", maxExtractImageBytes), nil)
		}
		decoded, err := base64.StdEncoding.DecodeString(trimmed)
		if err != nil {
			return nil, "", domain.InvalidInputError("invalid base64 image payload", nil)
		}
		if len(decoded) > maxExtractImageBytes {
			return nil, "", domain.InvalidInputError(fmt.Sprintf("decoded image payload exceeds %d byte limit", maxExtractImageBytes), nil)
		}
		source := firstNonEmpty(strings.TrimSpace(img.Filename), fmt.Sprintf("upload_%d.png", idx+1))
		return decoded, source, nil
	}
	if strings.TrimSpace(img.Path) == "" {
		return nil, "", domain.InvalidInputError("image input requires either path or dataBase64", nil)
	}
	resolved := strings.TrimSpace(img.Path)
	if !filepath.IsAbs(resolved) {
		safe, err := workspace.ResolveSafePath(wsRoot, resolved)
		if err != nil {
			return nil, "", err
		}
		resolved = safe
	}
	f, err := os.Open(resolved) //nolint:gosec // G304: explicit user/agent image input path
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("read image %s: %v", img.Path, err), map[string]string{"path": img.Path})
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxExtractImageBytes+1))
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("read image %s: %v", img.Path, err), map[string]string{"path": img.Path})
	}
	if len(data) > maxExtractImageBytes {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("image %s exceeds %d byte limit", img.Path, maxExtractImageBytes), map[string]string{"path": img.Path})
	}
	return data, img.Path, nil
}
