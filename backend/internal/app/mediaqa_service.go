// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// VfxManifestSummary summarizes one VFX preview manifest in a workspace.
type VfxManifestSummary struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	SpecimenCount  int    `json:"specimenCount"`
	AuditPassed    bool   `json:"auditPassed"`
	FailCount      int    `json:"failCount"`
	AdvisoryCount  int    `json:"advisoryCount"`
	FeedbackStatus string `json:"feedbackStatus"`
	FilePath       string `json:"filePath"`
	StudioURL      string `json:"studioUrl"`
}

// TrailerManifestSummary summarizes one trailer deliverable manifest in a workspace.
type TrailerManifestSummary struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	DeliverableCount  int      `json:"deliverableCount"`
	TargetDurationSec *float64 `json:"targetDurationSec,omitempty"`
	AuditPassed       *bool    `json:"auditPassed,omitempty"`
	FailCount         int      `json:"failCount"`
	FeedbackStatus    string   `json:"feedbackStatus"`
	FilePath          string   `json:"filePath"`
	StudioURL         string   `json:"studioUrl"`
}

// MediaQAList aggregates all VFX preview manifests and trailer manifests in a workspace.
type MediaQAList struct {
	VfxManifests     []VfxManifestSummary     `json:"vfxManifests"`
	TrailerManifests []TrailerManifestSummary `json:"trailerManifests"`
	Warnings         []string                 `json:"warnings,omitempty"`
}

// VfxSpecimenPreview bundles one specimen's metadata and blob preview URL.
type VfxSpecimenPreview struct {
	Key            string `json:"key"`
	Name           string `json:"name"`
	Category       string `json:"category"`
	Path           string `json:"path"`
	PreviewURL     string `json:"previewUrl,omitempty"`
	HeadPreviewURL string `json:"headPreviewUrl,omitempty"`
	DataURL        string `json:"dataUrl,omitempty"`
	SHA256         string `json:"sha256,omitempty"`
	ByteSize       int64  `json:"byteSize,omitempty"`
	MIMEType       string `json:"mimeType,omitempty"`
}

// VfxManifestDetail bundles a VFX preview manifest, specimen previews, live audit, and feedback.
type VfxManifestDetail struct {
	Manifest  mediaqa.VfxPreviewManifest `json:"manifest"`
	Specimens []VfxSpecimenPreview       `json:"specimens"`
	Audit     mediaqa.VfxAuditReport     `json:"audit"`
	Feedback  AssetFeedback              `json:"feedback"`
	FilePath  string                     `json:"filePath"`
	StudioURL string                     `json:"studioUrl"`
}

// TrailerManifestDetail bundles a trailer manifest, latest recorded audit if any, and feedback.
type TrailerManifestDetail struct {
	Manifest        mediaqa.TrailerManifest         `json:"manifest"`
	DeliverableURLs map[string]DeliverableMediaURLs `json:"deliverableUrls,omitempty"`
	LatestAudit     *mediaqa.TrailerAuditReport     `json:"latestAudit,omitempty"`
	Feedback        AssetFeedback                   `json:"feedback"`
	FilePath        string                          `json:"filePath"`
	StudioURL       string                          `json:"studioUrl"`
}

// AuditTrailerInput configures optional TRL001-TRL005 evaluation overrides.
type AuditTrailerInput struct {
	CheckVolume *bool
	DurationTol *float64
	MinMeanDB   *float64
	MaxMeanDB   *float64
	MaxPeakDB   *float64
	MinWavPeak  *float64
	RawDir      string
}

// ListMediaQA lists both VFX preview manifests and trailer manifests in a workspace.
func (a *App) ListMediaQA(ctx context.Context, slugOrPath string) (MediaQAList, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return MediaQAList{}, err
	}
	vfxFiles, vfxWarnings, err := workspace.ListVfxManifestsWithWarnings(ws.Path)
	if err != nil {
		return MediaQAList{}, err
	}
	trlFiles, trlWarnings, err := workspace.ListTrailerManifestsWithWarnings(ws.Path)
	if err != nil {
		return MediaQAList{}, err
	}
	warnings := append(vfxWarnings, trlWarnings...)
	base := a.StudioBaseURL(ctx)

	vfxOut := make([]VfxManifestSummary, 0, len(vfxFiles))
	for _, f := range vfxFiles {
		sha := vfxCompositeSHA(ws.Path, f)
		passed, failCount, summary := a.cachedAuditOutcomeWithSummary(ctx, ws.Slug, DomainMediaQA, f.ID, sha, func() (bool, int, int, map[string]any) {
			manifest, imgs, _, lErr := workspace.LoadVfxManifest(ws.Path, f.ID)
			if lErr != nil {
				return false, 0, 1, map[string]any{"advisoryCount": 0}
			}
			rep, aErr := mediaqa.AuditVfxManifest(manifest, imgs)
			if aErr != nil {
				return false, 0, 1, map[string]any{"advisoryCount": 0}
			}
			return rep.Passed, rep.PassCount, rep.FailCount, map[string]any{"advisoryCount": rep.AdvisoryCount}
		})
		advCount := 0
		switch v := summary["advisoryCount"].(type) {
		case float64:
			advCount = int(v)
		case int:
			advCount = v
		}
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainMediaQA, f.ID)
		vfxOut = append(vfxOut, VfxManifestSummary{
			ID:             f.ID,
			Name:           f.Name,
			SpecimenCount:  f.SpecimenCount,
			AuditPassed:    passed,
			FailCount:      failCount,
			AdvisoryCount:  advCount,
			FeedbackStatus: fb.Status,
			FilePath:       f.FilePath,
			StudioURL:      mediaQAStudioURL(base, ws.Slug, f.ID, ""),
		})
	}

	trlOut := make([]TrailerManifestSummary, 0, len(trlFiles))
	for _, f := range trlFiles {
		var passedPtr *bool
		failCount := 0
		if latest := a.loadLatestTrailerAudit(ctx, ws.Slug, f.ID); latest != nil {
			p := latest.Passed
			passedPtr = &p
			failCount = latest.FailureCount
		}
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainMediaQA, f.ID)
		trlOut = append(trlOut, TrailerManifestSummary{
			ID:                f.ID,
			Name:              f.Name,
			DeliverableCount:  f.DeliverableCount,
			TargetDurationSec: f.Manifest.TargetDurationSec,
			AuditPassed:       passedPtr,
			FailCount:         failCount,
			FeedbackStatus:    fb.Status,
			FilePath:          f.FilePath,
			StudioURL:         mediaQAStudioURL(base, ws.Slug, f.ID, ""),
		})
	}

	return MediaQAList{
		VfxManifests:     vfxOut,
		TrailerManifests: trlOut,
		Warnings:         warnings,
	}, nil
}

// GetVfxManifest loads a VFX preview manifest, specimen PNG data URLs, live VFX001-VFX005 audit, and feedback.
func (a *App) GetVfxManifest(ctx context.Context, slugOrPath, id string) (VfxManifestDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return VfxManifestDetail{}, err
	}
	manifest, images, filePath, err := workspace.LoadVfxManifest(ws.Path, id)
	if err != nil {
		return VfxManifestDetail{}, err
	}
	return a.buildVfxManifestDetail(ctx, ws, manifest, images, filePath)
}

// CreateSampleVfxManifest creates and saves a starter VFX preview manifest + specimen PNGs.
func (a *App) CreateSampleVfxManifest(ctx context.Context, slugOrPath, id, name string) (VfxManifestDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return VfxManifestDetail{}, err
	}
	manifest, images := mediaqa.SampleVfxManifest(id, name)
	filePath, err := workspace.SaveVfxManifest(ws.Path, manifest, images)
	if err != nil {
		return VfxManifestDetail{}, err
	}
	detail, err := a.buildVfxManifestDetail(ctx, ws, manifest, images, filePath)
	if err != nil {
		return VfxManifestDetail{}, err
	}
	a.recordMediaQAAudit(ctx, ws.Slug, manifest.ID, detail.Audit.Passed, detail.Audit.PassCount, detail.Audit.FailCount, detail.Audit)
	a.PublishTopics(ctx, realtime.TopicMediaQA, realtime.TopicWorkspace)
	return detail, nil
}

// AuditVfxManifest evaluates VFX001-VFX005 + golden SHA-256 on a saved VFX manifest and records the run.
func (a *App) AuditVfxManifest(ctx context.Context, slugOrPath, id string) (mediaqa.VfxAuditReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return mediaqa.VfxAuditReport{}, err
	}
	manifest, images, _, err := workspace.LoadVfxManifest(ws.Path, id)
	if err != nil {
		return mediaqa.VfxAuditReport{}, err
	}
	report, err := auditVfxManifestInWorkspace(ws.Path, manifest, images)
	if err != nil {
		return mediaqa.VfxAuditReport{}, err
	}
	a.recordMediaQAAudit(ctx, ws.Slug, manifest.ID, report.Passed, report.PassCount, report.FailCount, report)
	return report, nil
}

// GetTrailerManifest loads a trailer manifest, its latest audit run if available, and feedback.
func (a *App) GetTrailerManifest(ctx context.Context, slugOrPath, id string) (TrailerManifestDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return TrailerManifestDetail{}, err
	}
	manifest, filePath, err := workspace.LoadTrailerManifest(ws.Path, id)
	if err != nil {
		return TrailerManifestDetail{}, err
	}
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainMediaQA, manifest.ID)
	return TrailerManifestDetail{
		Manifest:        manifest,
		DeliverableURLs: buildTrailerDeliverableURLs(ws.Slug, ws.Path, manifest),
		LatestAudit:     a.loadLatestTrailerAudit(ctx, ws.Slug, manifest.ID),
		Feedback:        fb,
		FilePath:        filePath,
		StudioURL:       mediaQAStudioURL(a.StudioBaseURL(ctx), ws.Slug, manifest.ID, ""),
	}, nil
}

// CreateSampleTrailerManifest creates and saves a starter trailer deliverable manifest.
func (a *App) CreateSampleTrailerManifest(ctx context.Context, slugOrPath, id, name string) (TrailerManifestDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return TrailerManifestDetail{}, err
	}
	manifest := mediaqa.SampleTrailerManifest(id, name)
	filePath, err := workspace.SaveTrailerManifest(ws.Path, manifest)
	if err != nil {
		return TrailerManifestDetail{}, err
	}
	a.PublishTopics(ctx, realtime.TopicMediaQA, realtime.TopicWorkspace)
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainMediaQA, manifest.ID)
	return TrailerManifestDetail{
		Manifest:        manifest,
		DeliverableURLs: buildTrailerDeliverableURLs(ws.Slug, ws.Path, manifest),
		Feedback:        fb,
		FilePath:        filePath,
		StudioURL:       mediaQAStudioURL(a.StudioBaseURL(ctx), ws.Slug, manifest.ID, ""),
	}, nil
}

// AuditTrailerManifest probes existing MP4 deliverables via ffprobe/ffmpeg (handling missing files
// gracefully as TRL001 failures), scans optional rawDir shot_meta.json for TRL005, and records the run.
func (a *App) AuditTrailerManifest(ctx context.Context, slugOrPath, id string, in AuditTrailerInput) (mediaqa.TrailerAuditReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return mediaqa.TrailerAuditReport{}, err
	}
	manifest, _, err := workspace.LoadTrailerManifest(ws.Path, id)
	if err != nil {
		return mediaqa.TrailerAuditReport{}, err
	}
	trailersDir, err := workspace.ResolveTrailersDir(ws.Path)
	if err != nil {
		return mediaqa.TrailerAuditReport{}, err
	}

	opts := applyTrailerEvalOptions(in)
	probed := make(map[string]mediaqa.ProbedMedia, len(manifest.Deliverables))
	for variant, spec := range manifest.Deliverables {
		resolved, ok := resolveTrailerDeliverablePath(ws.Path, trailersDir, manifest.ID, spec.Path)
		if !ok {
			continue
		}
		pm, pErr := adapters.ProbeMedia(ctx, resolved, opts.CheckVolume)
		if pErr != nil {
			return mediaqa.TrailerAuditReport{}, fmt.Errorf("probe trailer deliverable %q (%s): %w", variant, spec.Path, pErr)
		}
		probed[variant] = pm
	}

	var shots []mediaqa.RawShotMeta
	rawDir := strings.TrimSpace(in.RawDir)
	if rawDir == "" {
		rawDir = strings.TrimSpace(manifest.RawDir)
	}
	if rawDir != "" {
		if safeRaw, rErr := workspace.ResolveSafePath(ws.Path, rawDir); rErr == nil {
			loaded, _ := ScanRawShotMeta(safeRaw)
			shots = loaded
		} else {
			shots = []mediaqa.RawShotMeta{}
		}
	}

	minWavPeak := mediaqa.DefaultMinWavPeak
	if in.MinWavPeak != nil && *in.MinWavPeak > 0 {
		minWavPeak = *in.MinWavPeak
	}
	report := mediaqa.EvaluateTrailerManifest(manifest, probed, shots, opts, minWavPeak)
	passCount := 0
	if report.Passed {
		passCount = max(1, report.DeliverablesChecked)
	}
	a.recordMediaQAAudit(ctx, ws.Slug, manifest.ID, report.Passed, passCount, report.FailureCount, report)
	return report, nil
}

// ScanRawShotMeta recursively locates and parses shot_meta.json files under rawDir for TRL005 checks.
func ScanRawShotMeta(rawDir string) ([]mediaqa.RawShotMeta, error) {
	paths := make([]string, 0)
	err := filepath.WalkDir(rawDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && d.Name() == "shot_meta.json" {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return []mediaqa.RawShotMeta{}, err
	}
	sort.Strings(paths)
	shots := make([]mediaqa.RawShotMeta, 0, len(paths))
	for _, p := range paths {
		// #nosec G304 -- p comes from walking caller-validated rawDir.
		raw, rErr := os.ReadFile(p)
		if rErr != nil {
			return nil, fmt.Errorf("read %s: %w", p, rErr)
		}
		var meta mediaqa.RawShotMeta
		if uErr := json.Unmarshal(raw, &meta); uErr != nil {
			return nil, fmt.Errorf("parse %s: %w", p, uErr)
		}
		shots = append(shots, meta)
	}
	return shots, nil
}

func (a *App) buildVfxManifestDetail(
	ctx context.Context,
	ws store.WorkspaceRecord,
	manifest mediaqa.VfxPreviewManifest,
	images map[string][]byte,
	filePath string,
) (VfxManifestDetail, error) {
	report, err := auditVfxManifestInWorkspace(ws.Path, manifest, images)
	if err != nil {
		return VfxManifestDetail{}, err
	}
	shaByKey := make(map[string]string, len(report.Specimens))
	for _, sr := range report.Specimens {
		shaByKey[sr.Key] = sr.SHA256
	}
	previews := make([]VfxSpecimenPreview, 0, len(manifest.Specimens))
	for _, spec := range manifest.Specimens {
		prevURL := ""
		var byteSize int64
		if raw := images[spec.Key]; len(raw) > 0 {
			u, blobMeta := a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, raw, spec.Key+".png", "image/png")
			prevURL = u
			byteSize = blobMeta.ByteSize
		}
		relPath := resolveVfxSpecimenRelPath(ws.Path, manifest.ID, spec.Path)
		headURL := ""
		if relPath != "" {
			headURL = headBlobPreviewURL(ws.Slug, relPath)
			if prevURL == "" {
				prevURL = blobPreviewURL(ws.Slug, workspace.EncodeRelBlobRef(relPath), "")
			}
		}
		previews = append(previews, VfxSpecimenPreview{
			Key:            spec.Key,
			Name:           spec.Name,
			Category:       spec.Category,
			Path:           spec.Path,
			PreviewURL:     prevURL,
			HeadPreviewURL: headURL,
			SHA256:         shaByKey[spec.Key],
			ByteSize:       byteSize,
			MIMEType:       "image/png",
		})
	}
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainMediaQA, manifest.ID)
	return VfxManifestDetail{
		Manifest:  manifest,
		Specimens: previews,
		Audit:     report,
		Feedback:  fb,
		FilePath:  filePath,
		StudioURL: mediaQAStudioURL(a.StudioBaseURL(ctx), ws.Slug, manifest.ID, ""),
	}, nil
}

func (a *App) recordMediaQAAudit(ctx context.Context, slug, targetID string, passed bool, passCount, failCount int, report any) {
	if a.store == nil {
		return
	}
	raw, _ := json.Marshal(report)
	_, _ = a.store.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: slug,
		Domain:        DomainMediaQA,
		TargetID:      targetID,
		Passed:        passed,
		PassCount:     passCount,
		FailCount:     failCount,
		ReportJSON:    string(raw),
	})
}

func (a *App) loadLatestTrailerAudit(ctx context.Context, slug, id string) *mediaqa.TrailerAuditReport {
	if a.store == nil {
		return nil
	}
	runs, err := a.store.ListAssetAuditRuns(ctx, slug, DomainMediaQA, id, 1)
	if err != nil || len(runs) == 0 {
		return nil
	}
	var rep mediaqa.TrailerAuditReport
	if err := json.Unmarshal([]byte(runs[0].ReportJSON), &rep); err != nil {
		return nil
	}
	return &rep
}

func (a *App) latestTrailerAuditSummary(ctx context.Context, slug, id string) (bool, int) {
	if latest := a.loadLatestTrailerAudit(ctx, slug, id); latest != nil {
		return latest.Passed, latest.FailureCount
	}
	return false, 0
}

func applyTrailerEvalOptions(in AuditTrailerInput) mediaqa.DeliverableEvalOptions {
	opts := mediaqa.DefaultDeliverableEvalOptions()
	if in.CheckVolume != nil {
		opts.CheckVolume = *in.CheckVolume
	}
	if in.DurationTol != nil {
		opts.DurationTol = *in.DurationTol
	}
	if in.MinMeanDB != nil {
		opts.MinMeanDB = *in.MinMeanDB
	}
	if in.MaxMeanDB != nil {
		opts.MaxMeanDB = *in.MaxMeanDB
	}
	if in.MaxPeakDB != nil {
		opts.MaxPeakDB = *in.MaxPeakDB
	}
	return opts
}

func resolveTrailerDeliverablePath(wsRoot, trailersDir, manifestID, specPath string) (string, bool) {
	rel := filepath.FromSlash(strings.TrimSpace(specPath))
	if rel == "" {
		return "", false
	}
	candidates := []string{
		filepath.Join(trailersDir, manifestID, rel),
		filepath.Join(trailersDir, rel),
		rel,
	}
	for _, cand := range candidates {
		safe, err := workspace.ResolveSafePath(wsRoot, cand)
		if err != nil {
			continue
		}
		if info, sErr := os.Stat(safe); sErr == nil && !info.IsDir() {
			return safe, true
		}
	}
	return "", false
}
