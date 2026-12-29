// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// ListMediaQa handles GET /api/v1/workspaces/{slug}/media-qa.
func (s *Server) ListMediaQa(ctx context.Context, req generated.ListMediaQaRequestObject) (generated.ListMediaQaResponseObject, error) {
	list, err := s.app.ListMediaQA(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListMediaQa404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	vfxOut := make([]generated.VfxManifestSummary, 0, len(list.VfxManifests))
	for _, v := range list.VfxManifests {
		vfxOut = append(vfxOut, generated.VfxManifestSummary{
			ID:             v.ID,
			Name:           v.Name,
			SpecimenCount:  v.SpecimenCount,
			AuditPassed:    v.AuditPassed,
			FailCount:      v.FailCount,
			AdvisoryCount:  v.AdvisoryCount,
			FeedbackStatus: v.FeedbackStatus,
			FilePath:       v.FilePath,
			StudioURL:      v.StudioURL,
		})
	}
	trlOut := make([]generated.TrailerManifestSummary, 0, len(list.TrailerManifests))
	for _, t := range list.TrailerManifests {
		trlOut = append(trlOut, generated.TrailerManifestSummary{
			ID:                t.ID,
			Name:              t.Name,
			DeliverableCount:  t.DeliverableCount,
			TargetDurationSec: t.TargetDurationSec,
			AuditPassed:       t.AuditPassed,
			FailCount:         t.FailCount,
			FeedbackStatus:    t.FeedbackStatus,
			FilePath:          t.FilePath,
			StudioURL:         t.StudioURL,
		})
	}
	return generated.ListMediaQa200JSONResponse(generated.MediaQaListResponse{
		VfxManifests:     vfxOut,
		TrailerManifests: trlOut,
	}), nil
}

// GetVfxManifest handles GET /api/v1/workspaces/{slug}/media-qa/vfx/{id}.
func (s *Server) GetVfxManifest(ctx context.Context, req generated.GetVfxManifestRequestObject) (generated.GetVfxManifestResponseObject, error) {
	detail, err := s.app.GetVfxManifest(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetVfxManifest404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.GetVfxManifest200JSONResponse(mapVfxManifestDetail(req.Slug, detail)), nil
}

// CreateSampleVfx handles POST /api/v1/workspaces/{slug}/media-qa/vfx/sample.
func (s *Server) CreateSampleVfx(ctx context.Context, req generated.CreateSampleVfxRequestObject) (generated.CreateSampleVfxResponseObject, error) {
	id, name := "", ""
	if req.Body != nil {
		id = derefString(req.Body.ID)
		name = derefString(req.Body.Name)
	}
	detail, err := s.app.CreateSampleVfxManifest(requestContext(ctx), req.Slug, id, name)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.CreateSampleVfx404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.CreateSampleVfx400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.CreateSampleVfx200JSONResponse(mapVfxManifestDetail(req.Slug, detail)), nil
}

// AuditVfxManifest handles POST /api/v1/workspaces/{slug}/media-qa/vfx/{id}/audit.
func (s *Server) AuditVfxManifest(ctx context.Context, req generated.AuditVfxManifestRequestObject) (generated.AuditVfxManifestResponseObject, error) {
	report, err := s.app.AuditVfxManifest(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditVfxManifest404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.AuditVfxManifest200JSONResponse(mapVfxAuditReport(report)), nil
}

// GetTrailerManifest handles GET /api/v1/workspaces/{slug}/media-qa/trailers/{id}.
func (s *Server) GetTrailerManifest(ctx context.Context, req generated.GetTrailerManifestRequestObject) (generated.GetTrailerManifestResponseObject, error) {
	detail, err := s.app.GetTrailerManifest(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetTrailerManifest404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	resp := generated.TrailerManifestDetailResponse{
		Manifest:  mapTrailerManifest(req.Slug, detail.Manifest, detail.DeliverableURLs),
		Feedback:  mapAssetFeedback(detail.Feedback),
		FilePath:  detail.FilePath,
		StudioURL: detail.StudioURL,
	}
	if detail.LatestAudit != nil {
		mapped := mapTrailerAuditReport(*detail.LatestAudit)
		resp.LatestAudit = &mapped
	}
	return generated.GetTrailerManifest200JSONResponse(resp), nil
}

// AuditTrailerManifest handles POST /api/v1/workspaces/{slug}/media-qa/trailers/{id}/audit.
func (s *Server) AuditTrailerManifest(ctx context.Context, req generated.AuditTrailerManifestRequestObject) (generated.AuditTrailerManifestResponseObject, error) {
	in := app.AuditTrailerInput{}
	if req.Body != nil {
		in.CheckVolume = req.Body.CheckVolume
		in.DurationTol = req.Body.DurationTol
		in.MinMeanDB = req.Body.MinMeanDB
		in.MaxMeanDB = req.Body.MaxMeanDB
		in.MaxPeakDB = req.Body.MaxPeakDB
		in.MinWavPeak = req.Body.MinWavPeak
		in.RawDir = derefString(req.Body.RawDir)
	}
	report, err := s.app.AuditTrailerManifest(requestContext(ctx), req.Slug, req.ID, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditTrailerManifest404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.AuditTrailerManifest400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.AuditTrailerManifest200JSONResponse(mapTrailerAuditReport(report)), nil
}

func mapVfxManifestDetail(slug string, d app.VfxManifestDetail) generated.VfxManifestDetailResponse {
	specimens := make([]generated.VfxSpecimenSpec, 0, len(d.Manifest.Specimens))
	for _, sp := range d.Manifest.Specimens {
		specimens = append(specimens, generated.VfxSpecimenSpec{
			Key:          sp.Key,
			Name:         sp.Name,
			Category:     generated.VfxSpecimenSpecCategory(sp.Category),
			Path:         sp.Path,
			GoldenSha256: ptrString(sp.GoldenSHA256),
			GoldenPath:   ptrString(sp.GoldenPath),
			MinSsim:      sp.MinSSIM,
			MaxDeltaE:    sp.MaxDeltaE,
		})
	}
	previews := make([]generated.VfxSpecimenPreview, 0, len(d.Specimens))
	for _, p := range d.Specimens {
		prevURL := p.PreviewURL
		if prevURL == "" && strings.TrimSpace(p.Path) != "" {
			prevURL = relBlobURL(slug, p.Path)
		}
		headURL := p.HeadPreviewURL
		if headURL == "" && strings.TrimSpace(p.Path) != "" {
			headURL = headBlobURL(slug, p.Path)
		}
		previews = append(previews, generated.VfxSpecimenPreview{
			Key:            p.Key,
			Name:           p.Name,
			Category:       p.Category,
			Path:           p.Path,
			PreviewURL:     ptrString(prevURL),
			HeadPreviewURL: ptrString(headURL),
			DataURL:        ptrString(p.DataURL),
			Sha256:         ptrString(p.SHA256),
			ByteSize:       ptrInt64(p.ByteSize),
			MimeType:       ptrString(p.MIMEType),
		})
	}
	return generated.VfxManifestDetailResponse{
		Manifest: generated.VfxPreviewManifest{
			SchemaVersion: d.Manifest.SchemaVersion,
			ID:            d.Manifest.ID,
			Name:          d.Manifest.Name,
			BackgroundRgb: []int{int(d.Manifest.BackgroundRGB[0]), int(d.Manifest.BackgroundRGB[1]), int(d.Manifest.BackgroundRGB[2])},
			Specimens:     specimens,
		},
		Specimens: previews,
		Audit:     mapVfxAuditReport(d.Audit),
		Feedback:  mapAssetFeedback(d.Feedback),
		FilePath:  d.FilePath,
		StudioURL: d.StudioURL,
	}
}

func mapVfxAuditReport(r mediaqa.VfxAuditReport) generated.VfxAuditReport {
	specimens := make([]generated.VfxSpecimenReport, 0, len(r.Specimens))
	for _, sp := range r.Specimens {
		findings := mapVfxFindings(sp.Findings)
		failures := mapVfxFindings(sp.Failures)
		var advisories *[]generated.VfxGateFinding
		if len(sp.Advisories) > 0 {
			adv := mapVfxFindings(sp.Advisories)
			advisories = &adv
		}
		var pDiff *generated.PerceptualDiffReport
		if sp.PerceptualDiff != nil {
			pDiff = &generated.PerceptualDiffReport{
				Width:          sp.PerceptualDiff.Width,
				Height:         sp.PerceptualDiff.Height,
				DimensionMatch: sp.PerceptualDiff.DimensionMatch,
				Ssim:           sp.PerceptualDiff.SSIM,
				MeanDeltaE:     sp.PerceptualDiff.MeanDeltaE,
				MaxDeltaE:      sp.PerceptualDiff.MaxDeltaE,
				DiffPixelRatio: sp.PerceptualDiff.DiffPixelRatio,
				ExactMatch:     sp.PerceptualDiff.ExactMatch,
				Passed:         sp.PerceptualDiff.Passed,
				Reason:         ptrString(sp.PerceptualDiff.Reason),
			}
		}
		specimens = append(specimens, generated.VfxSpecimenReport{
			Key:            sp.Key,
			Name:           sp.Name,
			Category:       sp.Category,
			Path:           sp.Path,
			Passed:         sp.Passed,
			Sha256:         ptrString(sp.SHA256),
			GoldenMatch:    sp.GoldenMatch,
			PerceptualDiff: pDiff,
			Metrics: generated.VfxSpecimenMetrics{
				Width:            sp.Metrics.Width,
				Height:           sp.Metrics.Height,
				TotalPixels:      sp.Metrics.TotalPixels,
				ForegroundPixels: sp.Metrics.ForegroundPixels,
				Coverage:         sp.Metrics.Coverage,
				EdgeMarginPx:     sp.Metrics.EdgeMarginPx,
				BgLuma:           sp.Metrics.BgLuma,
				MeanFgLuma:       sp.Metrics.MeanFgLuma,
				P10FgLuma:        sp.Metrics.P10FgLuma,
				P85FgLuma:        sp.Metrics.P85FgLuma,
				P90FgLuma:        sp.Metrics.P90FgLuma,
				BgContrastDelta:  sp.Metrics.BgContrastDelta,
				LumaSpread:       sp.Metrics.LumaSpread,
				BrightAccentRate: sp.Metrics.BrightAccentRate,
				Sha256:           ptrString(sp.Metrics.SHA256),
			},
			Findings:   findings,
			Failures:   failures,
			Advisories: advisories,
		})
	}
	return generated.VfxAuditReport{
		ManifestID:    r.ManifestID,
		Passed:        r.Passed,
		PassCount:     r.PassCount,
		FailCount:     r.FailCount,
		AdvisoryCount: r.AdvisoryCount,
		Specimens:     specimens,
		Findings:      mapVfxFindings(r.Findings),
	}
}

func mapVfxFindings(in []mediaqa.VfxGateFinding) []generated.VfxGateFinding {
	out := make([]generated.VfxGateFinding, 0, len(in))
	for _, f := range in {
		out = append(out, generated.VfxGateFinding{
			Gate:        f.Gate,
			SpecimenKey: ptrString(f.SpecimenKey),
			Severity:    f.Severity,
			Passed:      f.Passed,
			Message:     f.Message,
			Metric:      f.Metric,
			Threshold:   f.Threshold,
		})
	}
	return out
}

func mapTrailerManifest(slug string, m mediaqa.TrailerManifest, urls map[string]app.DeliverableMediaURLs) generated.TrailerManifest {
	delivs := make(map[string]generated.TrailerDeliverableSpec, len(m.Deliverables))
	for k, v := range m.Deliverables {
		prevURL := ""
		headURL := ""
		if u, ok := urls[k]; ok {
			prevURL = u.PreviewURL
			headURL = u.HeadPreviewURL
		}
		if prevURL == "" && strings.TrimSpace(v.Path) != "" {
			prevURL = relBlobURL(slug, v.Path)
		}
		if headURL == "" && strings.TrimSpace(v.Path) != "" {
			headURL = headBlobURL(slug, v.Path)
		}
		delivs[k] = generated.TrailerDeliverableSpec{
			Path:           v.Path,
			Width:          v.Width,
			Height:         v.Height,
			Fps:            v.FPS,
			DurationSec:    v.DurationSec,
			MaxMb:          v.MaxMB,
			PreviewURL:     ptrString(prevURL),
			HeadPreviewURL: ptrString(headURL),
		}
	}
	return generated.TrailerManifest{
		SchemaVersion:     m.SchemaVersion,
		ID:                m.ID,
		Name:              m.Name,
		TargetDurationSec: m.TargetDurationSec,
		RawDir:            ptrString(m.RawDir),
		Deliverables:      delivs,
	}
}

func relBlobURL(slug, relPath string) string {
	clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(strings.TrimSpace(relPath))), "/")
	if clean == "" || clean == "." {
		return ""
	}
	return fmt.Sprintf("/api/v1/workspaces/%s/blobs/%s", url.PathEscape(slug), workspace.EncodeRelBlobRef(clean))
}

func headBlobURL(slug, relPath string) string {
	clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(strings.TrimSpace(relPath))), "/")
	if clean == "" || clean == "." {
		return ""
	}
	segs := strings.Split(clean, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return fmt.Sprintf("/api/v1/workspaces/%s/blobs/head/%s", url.PathEscape(slug), strings.Join(segs, "/"))
}

func mapTrailerAuditReport(r mediaqa.TrailerAuditReport) generated.TrailerAuditReport {
	delivs := make(map[string]generated.ProbedMedia, len(r.Deliverables))
	for k, pm := range r.Deliverables {
		mapped := generated.ProbedMedia{
			Path:        pm.Path,
			SizeBytes:   pm.SizeBytes,
			SizeMb:      pm.SizeMB,
			DurationSec: pm.DurationSec,
		}
		if pm.Video != nil {
			mapped.Video = &generated.VideoStreamInfo{
				Codec:  pm.Video.Codec,
				PixFmt: pm.Video.PixFmt,
				Width:  pm.Video.Width,
				Height: pm.Video.Height,
				Fps:    pm.Video.FPS,
			}
		}
		if pm.Audio != nil {
			mapped.Audio = &generated.AudioStreamInfo{
				Codec:        pm.Audio.Codec,
				SampleRate:   pm.Audio.SampleRate,
				Channels:     pm.Audio.Channels,
				MeanVolumeDB: pm.Audio.MeanVolumeDB,
				MaxVolumeDB:  pm.Audio.MaxVolumeDB,
			}
		}
		delivs[k] = mapped
	}
	findings := make([]generated.TrailerFinding, 0, len(r.Findings))
	for _, f := range r.Findings {
		findings = append(findings, generated.TrailerFinding{
			Gate:    f.Gate,
			Target:  f.Target,
			Status:  f.Status,
			Message: f.Message,
		})
	}
	return generated.TrailerAuditReport{
		ManifestID:          ptrString(r.ManifestID),
		Status:              r.Status,
		Passed:              r.Passed,
		DeliverablesChecked: r.DeliverablesChecked,
		RawShotsChecked:     r.RawShotsChecked,
		FailureCount:        r.FailureCount,
		Deliverables:        delivs,
		Findings:            findings,
	}
}
