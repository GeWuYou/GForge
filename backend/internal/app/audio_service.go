// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

const maxFallbackSampleBytes = 32 << 20

// AudioPackSummary summarizes one audio recipe pack discovered in a workspace.
type AudioPackSummary struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	CueCount       int    `json:"cueCount"`
	SampleRate     int    `json:"sampleRate"`
	AuditPassed    bool   `json:"auditPassed"`
	FailCount      int    `json:"failCount"`
	FeedbackStatus string `json:"feedbackStatus"`
	FilePath       string `json:"filePath"`
	StudioURL      string `json:"studioUrl"`
}

// RenderedVariantPreview carries one synthesized WAV variant preview descriptor and 64-bin waveform.
type RenderedVariantPreview struct {
	CueID        string    `json:"cueId"`
	VariantIndex int       `json:"variantIndex"`
	Filename     string    `json:"filename"`
	PreviewURL   string    `json:"previewUrl"`
	DataURL      string    `json:"dataUrl,omitempty"`
	SHA256       string    `json:"sha256"`
	ByteSize     int64     `json:"byteSize,omitempty"`
	MIMEType     string    `json:"mimeType,omitempty"`
	DurationMs   float64   `json:"durationMs"`
	Waveform     []float64 `json:"waveform"`
}

// AudioPackDetail bundles an audio recipe pack, rendered previews, manifest, audit report, loudness report, and feedback.
type AudioPackDetail struct {
	Spec      audio.AudioRecipePack    `json:"spec"`
	Variants  []RenderedVariantPreview `json:"variants"`
	Manifest  audio.AudioManifest      `json:"manifest"`
	Audit     audio.PackAuditReport    `json:"audit"`
	Loudness  *audio.LoudnessReport    `json:"loudness,omitempty"`
	Feedback  AssetFeedback            `json:"feedback"`
	FilePath  string                   `json:"filePath"`
	StudioURL string                   `json:"studioUrl"`
}

// ExportAudioPackInput configures deterministic audio pack export compilation.
type ExportAudioPackInput struct {
	OutDir         string
	SourcesDir     string
	Target         string // godot | unity | unreal | ogg
	Format         string // wav | ogg | both
	OggCodec       string // vorbis | opus
	TargetLUFS     float64
	CreateDelivery bool
}

// ExportAudioPackResult summarizes written WAVs, audio_manifest.json, LUFS loudness report, SOURCE.md provenance, and optional delivery.
type ExportAudioPackResult struct {
	PackID         string                      `json:"packId"`
	OutDir         string                      `json:"outDir"`
	Target         string                      `json:"target,omitempty"`
	ManifestPath   string                      `json:"manifestPath"`
	ProvenancePath string                      `json:"provenancePath"`
	Loudness       *audio.LoudnessReport       `json:"loudness,omitempty"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
	Artifacts      []workspace.WrittenArtifact `json:"artifacts"`
}

// ListAudioPacks lists all audio recipe packs in a workspace.
func (a *App) ListAudioPacks(ctx context.Context, slugOrPath string) ([]AudioPackSummary, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	files, err := workspace.ListAudioPacks(ws.Path)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]AudioPackSummary, 0, len(files))
	for _, f := range files {
		sha := jsonSHA256(f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainAudio, f.ID, sha, func() (bool, int, int) {
			loader := a.workspaceAudioLoader(ctx, ws.Path)
			variants, _, rErr := audio.RenderPack(f.Spec, loader)
			if rErr != nil {
				return false, 0, 1
			}
			rep := audio.AuditRenderedPack(f.Spec, variants, nil)
			return rep.Passed, rep.PassCount, rep.FailCount
		})
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainAudio, f.ID)
		out = append(out, AudioPackSummary{
			ID:             f.ID,
			Name:           f.Name,
			CueCount:       f.CueCount,
			SampleRate:     f.SampleRate,
			AuditPassed:    passed,
			FailCount:      failCount,
			FeedbackStatus: fb.Status,
			FilePath:       f.FilePath,
			StudioURL:      audioStudioURL(base, ws.Slug, f.ID, ""),
		})
	}
	return out, nil
}

// GetAudioPack loads an audio recipe pack, renders preview WAV data URLs + waveforms,
// runs acoustic QA gates, and attaches stored review feedback.
func (a *App) GetAudioPack(ctx context.Context, slugOrPath, id string) (AudioPackDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return AudioPackDetail{}, err
	}
	spec, filePath, err := workspace.LoadAudioPack(ws.Path, id)
	if err != nil {
		return AudioPackDetail{}, err
	}
	return a.buildAudioPackDetail(ctx, ws, spec, filePath)
}

// SaveAudioPack validates and atomically persists an audio recipe pack, records its audit run,
// and publishes realtime SSE invalidations.
func (a *App) SaveAudioPack(ctx context.Context, slugOrPath, id string, spec audio.AudioRecipePack) (AudioPackDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return AudioPackDetail{}, err
	}
	if strings.TrimSpace(id) != "" {
		spec.ID = strings.TrimSpace(id)
	}
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	filePath, err := workspace.SaveAudioPack(ws.Path, spec)
	if err != nil {
		return AudioPackDetail{}, err
	}
	detail, err := a.buildAudioPackDetail(ctx, ws, spec, filePath)
	if err != nil {
		return AudioPackDetail{}, err
	}
	a.recordAudioAudit(ctx, ws.Slug, detail.Audit)
	a.PublishTopics(ctx, realtime.TopicAudio, realtime.TopicWorkspace)
	return detail, nil
}

// CreateSampleAudioPack creates and saves a starter 4-cue procedural audio recipe pack.
func (a *App) CreateSampleAudioPack(ctx context.Context, slugOrPath, id, name string) (AudioPackDetail, error) {
	spec := audio.SampleAudioPack(id, name)
	return a.SaveAudioPack(ctx, slugOrPath, spec.ID, spec)
}

// AuditAudioPack renders and audits an audio recipe pack against acoustic QA gates and records the run.
func (a *App) AuditAudioPack(ctx context.Context, slugOrPath, id string, vfxBeats map[string]float64) (audio.PackAuditReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return audio.PackAuditReport{}, err
	}
	spec, _, err := workspace.LoadAudioPack(ws.Path, id)
	if err != nil {
		return audio.PackAuditReport{}, err
	}
	variants, _, err := audio.RenderPack(spec, a.workspaceAudioLoader(ctx, ws.Path))
	if err != nil {
		return audio.PackAuditReport{}, err
	}
	report := audio.AuditRenderedPack(spec, variants, vfxBeats)
	a.recordAudioAudit(ctx, ws.Slug, report)
	return report, nil
}

// ExportAudioPack renders WAVs + audio_manifest.json, updates SOURCE.md provenance,
// and optionally creates a clickable Studio delivery link.
func (a *App) ExportAudioPack(ctx context.Context, slugOrPath, id string, in ExportAudioPackInput) (ExportAudioPackResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportAudioPackResult{}, err
	}
	spec, _, err := workspace.LoadAudioPack(ws.Path, id)
	if err != nil {
		return ExportAudioPackResult{}, err
	}
	sourcesDir := strings.TrimSpace(in.SourcesDir)
	if sourcesDir == "" {
		sourcesDir = a.defaultAudioSourcesDir(ws.Path)
	} else if IsStrictSlugLookup(ctx) {
		safeSrc, pErr := workspace.ResolveSafePath(ws.Path, sourcesDir)
		if pErr != nil {
			return ExportAudioPackResult{}, pErr
		}
		sourcesDir = safeSrc
	}
	variants, manifest, err := audio.RenderPack(spec, NewSampleLoaderWithFFmpegFallback(ctx, sourcesDir))
	if err != nil {
		return ExportAudioPackResult{}, err
	}

	outDir := resolveAudioExportOutDir(ws.Path, spec.ID, in.OutDir)
	target, format, fmtErr := resolveAudioExportFormat(in.Target, in.Format)
	if fmtErr != nil {
		return ExportAudioPackResult{}, fmtErr
	}
	written, manifestPath, provPath, err := workspace.WriteAudioExports(ws.Path, outDir, spec.ID, variants, manifest)
	if err != nil {
		return ExportAudioPackResult{}, err
	}
	written, provPath, err = appendOptionalOGGExports(ctx, ws.Path, outDir, spec.ID, format, in.OggCodec, variants, written, provPath)
	if err != nil {
		return ExportAudioPackResult{}, err
	}
	engineArts, loudReport, engErr := audio.CompileEngineArtifacts(spec, manifest, variants, target, in.TargetLUFS)
	if engErr != nil {
		return ExportAudioPackResult{}, engErr
	}
	if extraWritten, extraProv, wErr := workspace.WriteAudioEngineExports(ws.Path, outDir, spec.ID, engineArts); wErr == nil {
		written = append(written, extraWritten...)
		if extraProv != "" {
			provPath = extraProv
		}
	}
	res := ExportAudioPackResult{
		PackID:         spec.ID,
		OutDir:         outDir,
		Target:         target,
		ManifestPath:   manifestPath,
		ProvenancePath: provPath,
		Loudness:       &loudReport,
		Artifacts:      written,
	}
	paths := collectArtifactPaths(written)
	if in.CreateDelivery {
		if deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
			WorkspaceSlug: ws.Slug,
			Domain:        DomainAudio,
			TargetID:      spec.ID,
			Title:         fmt.Sprintf("Audio Pack Export: %s", spec.Name),
			Summary:       fmt.Sprintf("Exported %d audio variant(s) (%s) + manifest to %s", len(variants), format, outDir),
			ArtifactPaths: paths,
		}); dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:audio", paths)
	a.PublishTopics(ctx, realtime.TopicAudio, realtime.TopicDelivery)
	return res, nil
}

func (a *App) buildAudioPackDetail(ctx context.Context, ws store.WorkspaceRecord, spec audio.AudioRecipePack, filePath string) (AudioPackDetail, error) {
	variants, manifest, err := audio.RenderPack(spec, a.workspaceAudioLoader(ctx, ws.Path))
	if err != nil {
		return AudioPackDetail{}, err
	}
	previews := make([]RenderedVariantPreview, 0, len(variants))
	for _, v := range variants {
		prevURL, meta := a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, v.WAVBytes, v.Filename, "audio/wav")
		previews = append(previews, RenderedVariantPreview{
			CueID:        v.CueID,
			VariantIndex: v.VariantIndex,
			Filename:     v.Filename,
			PreviewURL:   prevURL,
			SHA256:       v.SHA256,
			ByteSize:     meta.ByteSize,
			MIMEType:     "audio/wav",
			DurationMs:   v.DurationMs,
			Waveform:     v.Waveform,
		})
	}
	audit := audio.AuditRenderedPack(spec, variants, nil)
	loudness := audio.BuildLoudnessReport(spec, variants, audio.TargetGodot, 0)
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainAudio, spec.ID)
	return AudioPackDetail{
		Spec:      spec,
		Variants:  previews,
		Manifest:  manifest,
		Audit:     audit,
		Loudness:  &loudness,
		Feedback:  fb,
		FilePath:  filePath,
		StudioURL: audioStudioURL(a.StudioBaseURL(ctx), ws.Slug, spec.ID, ""),
	}, nil
}

func (a *App) recordAudioAudit(ctx context.Context, slug string, report audio.PackAuditReport) {
	if a.store == nil {
		return
	}
	raw, _ := json.Marshal(report)
	_, _ = a.store.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: slug,
		Domain:        DomainAudio,
		TargetID:      report.PackID,
		Passed:        report.Passed,
		PassCount:     report.PassCount,
		FailCount:     report.FailCount,
		ReportJSON:    string(raw),
	})
}

func (a *App) defaultAudioSourcesDir(wsRoot string) string {
	dir, err := workspace.ResolveAudioDir(wsRoot)
	if err == nil {
		sources := filepath.Join(dir, "sources")
		if info, sErr := os.Stat(sources); sErr == nil && info.IsDir() {
			return sources
		}
		return dir
	}
	return wsRoot
}

func (a *App) workspaceAudioLoader(ctx context.Context, wsRoot string) audio.SampleLoader {
	return NewSampleLoaderWithFFmpegFallback(ctx, a.defaultAudioSourcesDir(wsRoot))
}

// NewSampleLoaderWithFFmpegFallback loads pure-Go 16-bit WAV/ZIP samples from sourcesDir
// and falls back to adapters.DecodeAudioToMonoFloat (ffmpeg) for non-WAV formats (.ogg/.mp3/.flac).
func NewSampleLoaderWithFFmpegFallback(ctx context.Context, sourcesDir string) audio.SampleLoader {
	cleanRoot := filepath.Clean(sourcesDir)
	wavLoader := audio.NewDirSampleLoader(cleanRoot)
	return func(sourceSpec string, sampleRate int) ([]float64, error) {
		if samples, err := wavLoader(sourceSpec, sampleRate); err == nil {
			return samples, nil
		}
		raw, err := readAudioSourceBytes(cleanRoot, sourceSpec)
		if err != nil {
			return nil, err
		}
		decoded, decErr := adapters.DecodeAudioToMonoFloat(ctx, raw, sampleRate)
		if decErr != nil {
			return nil, decErr
		}
		return normalizeDecodedMonoSamples(decoded, sampleRate), nil
	}
}

func readAudioSourceBytes(cleanRoot, sourceSpec string) ([]byte, error) {
	if archiveName, innerName, ok := strings.Cut(sourceSpec, "::"); ok {
		archivePath, err := workspace.ResolveSafePath(cleanRoot, archiveName)
		if err != nil {
			return nil, err
		}
		return readAudioZipEntry(archivePath, innerName)
	}
	filePath, err := workspace.ResolveSafePath(cleanRoot, sourceSpec)
	if err != nil {
		return nil, err
	}
	// #nosec G304 -- filePath is strictly jailed within cleanRoot via ResolveSafePath.
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxFallbackSampleBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFallbackSampleBytes {
		return nil, fmt.Errorf("sample %q exceeds %d byte cap", sourceSpec, maxFallbackSampleBytes)
	}
	return data, nil
}

func readAudioZipEntry(archivePath, innerName string) ([]byte, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("open zip %q: %w", archivePath, err)
	}
	defer func() { _ = zr.Close() }()
	target := strings.TrimPrefix(filepath.ToSlash(innerName), "/")
	for _, f := range zr.File {
		if f.Name != target {
			continue
		}
		rc, oErr := f.Open()
		if oErr != nil {
			return nil, oErr
		}
		data, rErr := io.ReadAll(io.LimitReader(rc, maxFallbackSampleBytes+1))
		_ = rc.Close()
		if rErr != nil {
			return nil, rErr
		}
		if len(data) > maxFallbackSampleBytes {
			return nil, fmt.Errorf("zip entry %q exceeds byte cap", innerName)
		}
		return data, nil
	}
	return nil, fmt.Errorf("zip entry %q not found in %q", innerName, archivePath)
}

func normalizeDecodedMonoSamples(mono []float64, sampleRate int) []float64 {
	if len(mono) == 0 {
		return nil
	}
	var sum float64
	for _, x := range mono {
		sum += x
	}
	dc := sum / float64(len(mono))
	peak := 0.0
	for i := range mono {
		mono[i] -= dc
		if a := math.Abs(mono[i]); a > peak {
			peak = a
		}
	}
	if peak == 0 {
		return mono
	}
	threshold := peak * 0.03
	first := 0
	for i, x := range mono {
		if math.Abs(x) > threshold {
			first = max(0, i-int(float64(sampleRate)*0.0005))
			break
		}
	}
	trimmed := mono[first:]
	trimPeak := 0.0
	for _, x := range trimmed {
		if a := math.Abs(x); a > trimPeak {
			trimPeak = a
		}
	}
	if trimPeak == 0 {
		trimPeak = 1.0
	}
	out := make([]float64, len(trimmed))
	for i, x := range trimmed {
		out[i] = x / trimPeak
	}
	return out
}
