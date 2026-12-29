// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
)

// ListAudioPacks handles GET /api/v1/workspaces/{slug}/audio.
func (s *Server) ListAudioPacks(ctx context.Context, req generated.ListAudioPacksRequestObject) (generated.ListAudioPacksResponseObject, error) {
	items, err := s.app.ListAudioPacks(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListAudioPacks404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.AudioPackSummary, 0, len(items))
	for _, it := range items {
		out = append(out, generated.AudioPackSummary{
			ID:             it.ID,
			Name:           it.Name,
			CueCount:       it.CueCount,
			SampleRate:     it.SampleRate,
			AuditPassed:    it.AuditPassed,
			FailCount:      it.FailCount,
			FeedbackStatus: it.FeedbackStatus,
			FilePath:       it.FilePath,
			StudioURL:      it.StudioURL,
		})
	}
	return generated.ListAudioPacks200JSONResponse(generated.AudioPackListResponse{AudioPacks: out}), nil
}

// GetAudioPack handles GET /api/v1/workspaces/{slug}/audio/{id}.
func (s *Server) GetAudioPack(ctx context.Context, req generated.GetAudioPackRequestObject) (generated.GetAudioPackResponseObject, error) {
	detail, err := s.app.GetAudioPack(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetAudioPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := mapAudioPackDetail(detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.GetAudioPack200JSONResponse(mapped), nil
}

// SaveAudioPack handles PUT /api/v1/workspaces/{slug}/audio/{id}.
func (s *Server) SaveAudioPack(ctx context.Context, req generated.SaveAudioPackRequestObject) (generated.SaveAudioPackResponseObject, error) {
	if req.Body == nil {
		return generated.SaveAudioPack400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("audio recipe pack body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, req.Params.IfMatch, func() (any, error) {
		cur, loadErr := s.app.GetAudioPack(reqCtx, req.Slug, req.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		return cur.Spec, nil
	}); err != nil {
		if errors.Is(err, domain.ErrPreconditionFailed) {
			return generated.SaveAudioPack412JSONResponse{PreconditionFailedJSONResponse: preconditionFailedResp(err)}, nil
		}
		return nil, err
	}
	spec, err := convertViaJSON[audio.AudioRecipePack](*req.Body)
	if err != nil {
		return generated.SaveAudioPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	detail, err := s.app.SaveAudioPack(reqCtx, req.Slug, req.ID, spec)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SaveAudioPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SaveAudioPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := mapAudioPackDetail(detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.SaveAudioPack200JSONResponse(mapped), nil
}

// AuditAudioPack handles POST /api/v1/workspaces/{slug}/audio/{id}/audit.
func (s *Server) AuditAudioPack(ctx context.Context, req generated.AuditAudioPackRequestObject) (generated.AuditAudioPackResponseObject, error) {
	var beats map[string]float64
	if req.Body != nil && req.Body.VfxBeats != nil {
		beats = *req.Body.VfxBeats
	}
	report, err := s.app.AuditAudioPack(requestContext(ctx), req.Slug, req.ID, beats)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditAudioPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.AuditAudioPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.AuditAudioPack200JSONResponse(mapAudioPackAuditReport(report)), nil
}

// ExportAudioPack handles POST /api/v1/workspaces/{slug}/audio/{id}/export.
func (s *Server) ExportAudioPack(ctx context.Context, req generated.ExportAudioPackRequestObject) (generated.ExportAudioPackResponseObject, error) {
	reqCtx := requestContext(ctx)
	in := app.ExportAudioPackInput{}
	if req.Body != nil {
		in.OutDir = derefString(req.Body.OutDir)
		in.SourcesDir = derefString(req.Body.SourcesDir)
		if req.Body.Target != nil {
			in.Target = string(*req.Body.Target)
		}
		if req.Body.Format != nil {
			in.Format = string(*req.Body.Format)
		}
		if req.Body.OggCodec != nil {
			in.OggCodec = string(*req.Body.OggCodec)
		}
		if req.Body.TargetLufs != nil {
			in.TargetLUFS = *req.Body.TargetLufs
		}
		in.CreateDelivery = derefBool(req.Body.CreateDelivery)
	}
	if err := s.jailOptionalWorkspacePaths(reqCtx, req.Slug, &in.SourcesDir); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportAudioPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportAudioPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	res, err := s.app.ExportAudioPack(reqCtx, req.Slug, req.ID, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportAudioPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportAudioPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	artifacts := make([]generated.AudioExportedArtifact, 0, len(res.Artifacts))
	for _, art := range res.Artifacts {
		artifacts = append(artifacts, generated.AudioExportedArtifact{
			Target: art.Target,
			CueID:  art.CueID,
			Path:   art.Path,
			Sha256: art.SHA256,
			Bytes:  art.Bytes,
		})
	}
	resp := generated.ExportAudioPackResponse{
		PackID:         res.PackID,
		OutDir:         res.OutDir,
		Target:         ptrString(res.Target),
		ManifestPath:   res.ManifestPath,
		ProvenancePath: ptrString(res.ProvenancePath),
		Artifacts:      artifacts,
	}
	if res.Loudness != nil {
		if mapped, mErr := convertViaJSON[generated.AudioLoudnessReport](*res.Loudness); mErr == nil {
			resp.Loudness = &mapped
		}
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		resp.Delivery = &d
	}
	return generated.ExportAudioPack200JSONResponse(resp), nil
}

func mapAudioPackDetail(d app.AudioPackDetail) (generated.AudioPackDetailResponse, error) {
	spec, err := convertViaJSON[generated.AudioRecipePack](d.Spec)
	if err != nil {
		return generated.AudioPackDetailResponse{}, err
	}
	variants := make([]generated.RenderedVariantPreview, 0, len(d.Variants))
	for _, v := range d.Variants {
		wf := v.Waveform
		if wf == nil {
			wf = []float64{}
		}
		variants = append(variants, generated.RenderedVariantPreview{
			CueID:        v.CueID,
			VariantIndex: v.VariantIndex,
			Filename:     v.Filename,
			PreviewURL:   v.PreviewURL,
			DataURL:      ptrString(v.DataURL),
			Sha256:       v.SHA256,
			ByteSize:     ptrInt64(v.ByteSize),
			MimeType:     ptrString(v.MIMEType),
			DurationMs:   v.DurationMs,
			Waveform:     wf,
		})
	}
	cues := make([]generated.AudioManifestCue, 0, len(d.Manifest.Cues))
	for _, c := range d.Manifest.Cues {
		vPaths := c.Variants
		if vPaths == nil {
			vPaths = []string{}
		}
		cues = append(cues, generated.AudioManifestCue{
			CueID:                c.CueID,
			Category:             c.Category,
			Loop:                 c.Loop,
			Variants:             vPaths,
			VoiceGroup:           c.VoiceGroup,
			Priority:             c.Priority,
			MinIntervalMsec:      c.MinIntervalMsec,
			MaxConcurrentSameCue: c.MaxConcurrentSameCue,
			GainDB:               c.GainDB,
			PitchJitter:          c.PitchJitter,
			VolumeJitterDB:       c.VolumeJitterDB,
			Bus:                  c.Bus,
		})
	}
	resp := generated.AudioPackDetailResponse{
		Spec:     spec,
		Variants: variants,
		Manifest: generated.AudioManifest{
			SchemaVersion: d.Manifest.SchemaVersion,
			SampleRate:    d.Manifest.SampleRate,
			Cues:          cues,
		},
		Audit:     mapAudioPackAuditReport(d.Audit),
		Feedback:  mapAssetFeedback(d.Feedback),
		FilePath:  d.FilePath,
		StudioURL: d.StudioURL,
	}
	if d.Loudness != nil {
		if mapped, mErr := convertViaJSON[generated.AudioLoudnessReport](*d.Loudness); mErr == nil {
			resp.Loudness = &mapped
		}
	}
	return resp, nil
}

func mapAudioPackAuditReport(r audio.PackAuditReport) generated.AudioPackAuditReport {
	results := make([]generated.AudioAuditMetrics, 0, len(r.Results))
	for _, m := range r.Results {
		issues := m.Issues
		if issues == nil {
			issues = []string{}
		}
		lufs := m.IntegratedLUFS
		tp := m.TruePeakDBTP
		results = append(results, generated.AudioAuditMetrics{
			File:           m.File,
			CueID:          m.CueID,
			Category:       m.Category,
			SampleRate:     m.SampleRate,
			Channels:       m.Channels,
			DurationMs:     m.DurationMs,
			DcOffset:       m.DCOffset,
			PeakDB:         m.PeakDB,
			RmsDB:          m.RMSDB,
			IntegratedLufs: &lufs,
			TruePeakDbtp:   &tp,
			StartEdge:      m.StartEdge,
			EndEdge:        m.EndEdge,
			LoopSeamDelta:  m.LoopSeamDelta,
			PeakTimeMs:     m.PeakTimeMs,
			BeatDeltaMs:    m.BeatDeltaMs,
			Passed:         m.Passed,
			Issues:         issues,
		})
	}
	return generated.AudioPackAuditReport{
		PackID:    r.PackID,
		Passed:    r.Passed,
		PassCount: r.PassCount,
		FailCount: r.FailCount,
		Results:   results,
	}
}
