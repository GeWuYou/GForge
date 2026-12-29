// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"encoding/json"
	"time"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/plugin"
	"github.com/GeWuYou/GForge/internal/selfupdate"
	"github.com/GeWuYou/GForge/internal/store"
)

func convertViaJSON[T any](src any) (T, error) {
	var zero T
	raw, err := json.Marshal(src)
	if err != nil {
		return zero, domain.InvalidInputError("encode payload failed: "+err.Error(), nil)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return zero, domain.InvalidInputError("decode payload failed: "+err.Error(), nil)
	}
	return out, nil
}

func mapDoctorReport(r app.DoctorReport) generated.DoctorReport {
	tools := make([]generated.ToolProbe, 0, len(r.Tools))
	for _, t := range r.Tools {
		tools = append(tools, generated.ToolProbe{
			Name:    t.Name,
			Status:  generated.ToolProbeStatus(t.Status),
			Path:    ptrString(t.Path),
			Version: ptrString(t.Version),
			License: t.License,
			Notes:   ptrString(t.Notes),
		})
	}
	return generated.DoctorReport{
		Version:    r.Version,
		Goos:       r.GOOS,
		Goarch:     r.GOARCH,
		CgoEnabled: r.CGOEnabled,
		Tools:      tools,
		Plugins:    mapPlugins(r.Plugins),
		CheckedAt:  r.CheckedAt,
	}
}

func mapPlugins(items []plugin.Info) []generated.PluginInfo {
	out := make([]generated.PluginInfo, 0, len(items))
	for _, p := range items {
		cmds := make([]generated.PluginCommand, 0, len(p.Commands))
		for _, c := range p.Commands {
			cmds = append(cmds, generated.PluginCommand{Name: c.Name, Summary: c.Summary})
		}
		var tools *[]generated.PluginMcpTool
		if len(p.MCPTools) > 0 {
			mt := make([]generated.PluginMcpTool, 0, len(p.MCPTools))
			for _, t := range p.MCPTools {
				mt = append(mt, generated.PluginMcpTool{Name: t.Name, Description: t.Description})
			}
			tools = &mt
		}
		out = append(out, generated.PluginInfo{
			Name:        p.Name,
			Version:     p.Version,
			License:     p.License,
			Description: p.Description,
			Executable:  p.Executable,
			Status:      ptrString(p.Status),
			Commands:    cmds,
			McpTools:    tools,
		})
	}
	return out
}

func mapWorkspaceSummary(w app.WorkspaceSummary) generated.WorkspaceSummary {
	uiCount := w.UIChromeCount
	spCount := w.SpriteCount
	auCount := w.AudioCount
	poCount := w.PortraitCount
	mqCount := w.MediaQaCount
	return generated.WorkspaceSummary{
		Slug:          w.Slug,
		Name:          w.Name,
		Path:          w.Path,
		Engine:        generated.WorkspaceSummaryEngine(w.Engine),
		PaletteCount:  w.PaletteCount,
		UIChromeCount: &uiCount,
		SpriteCount:   &spCount,
		AudioCount:    &auCount,
		PortraitCount: &poCount,
		MediaQaCount:  &mqCount,
		StudioURL:     ptrString(w.StudioURL),
		RegisteredAt:  w.RegisteredAt,
		UpdatedAt:     w.UpdatedAt,
	}
}

func mapDeliveryItem(d store.DeliveryRecord) generated.DeliveryItem {
	var paths *[]string
	if len(d.ArtifactPaths) > 0 {
		cp := make([]string, len(d.ArtifactPaths))
		copy(cp, d.ArtifactPaths)
		paths = &cp
	}
	return generated.DeliveryItem{
		ID:            d.ID,
		WorkspaceSlug: d.WorkspaceSlug,
		Domain:        d.Domain,
		TargetID:      d.TargetID,
		Title:         d.Title,
		Summary:       ptrString(d.Summary),
		StudioURL:     d.StudioURL,
		ArtifactPaths: paths,
		CreatedAt:     d.CreatedAt,
	}
}

func mapUpdateResult(r selfupdate.Result) generated.UpdateResult {
	var chPtr *generated.UpdateResultChannel
	if r.Channel != "" {
		ch := generated.UpdateResultChannel(r.Channel)
		chPtr = &ch
	}
	manifestVerified := r.ManifestVerified
	canApply := r.CanApply
	restarting := r.RestartScheduled
	fromCache := r.FromCache
	return generated.UpdateResult{
		CurrentVersion:   r.CurrentVersion,
		LatestVersion:    r.LatestVersion,
		LatestTag:        r.LatestTag,
		Channel:          chPtr,
		GitCommit:        ptrString(r.GitCommit),
		ReleaseURL:       ptrString(r.ReleaseURL),
		ReleaseNotes:     ptrString(r.ReleaseNotes),
		PublishedAt:      r.PublishedAt,
		CheckedAt:        r.CheckedAt,
		AssetName:        ptrString(r.AssetName),
		AssetSha256:      ptrString(r.AssetSHA256),
		ManifestVerified: &manifestVerified,
		ExecutablePath:   ptrString(r.ExecutablePath),
		UpdateAvailable:  r.UpdateAvailable,
		CanApply:         &canApply,
		Updated:          r.Updated,
		Restarting:       &restarting,
		Action:           r.Action,
		Message:          r.Message,
		CheckError:       ptrString(r.CheckError),
		FromCache:        &fromCache,
	}
}

func mapPaletteDetail(d app.PaletteDetail) generated.PaletteDetailResponse {
	synth := make([]generated.SynthesizedBiome, 0, len(d.Synthesized))
	for _, sb := range d.Synthesized {
		ramps := make(map[string][]generated.RampStop, len(sb.Ramps))
		for role, stops := range sb.Ramps {
			gs := make([]generated.RampStop, 0, len(stops))
			for _, st := range stops {
				gs = append(gs, generated.RampStop{
					Index:           st.Index,
					Hex:             st.Hex,
					L:               float32(st.L),
					C:               float32(st.C),
					H:               float32(st.H),
					DeuteranopiaHex: st.DeuteranopiaHex,
					ProtanopiaHex:   st.ProtanopiaHex,
					TritanopiaHex:   st.TritanopiaHex,
				})
			}
			ramps[role] = gs
		}
		synth = append(synth, generated.SynthesizedBiome{
			BiomeID: sb.BiomeID,
			Ramps:   ramps,
		})
	}
	return generated.PaletteDetailResponse{
		Spec:        mapBiomeThemeSpec(d.Spec),
		Synthesized: synth,
		Audit:       mapAuditReport(d.Audit),
		Feedback:    mapFeedback(d.Feedback),
		FilePath:    d.FilePath,
		StudioURL:   d.StudioURL,
	}
}

func mapAuditReport(r palette.AuditReport) generated.PaletteAuditReport {
	findings := make([]generated.PaletteGateFinding, 0, len(r.Findings))
	for _, f := range r.Findings {
		findings = append(findings, generated.PaletteGateFinding{
			Code:        generated.PaletteGateFindingCode(f.Code),
			BiomeID:     f.BiomeID,
			Severity:    generated.PaletteGateFindingSeverity(f.Severity),
			Passed:      f.Passed,
			Pair:        ptrString(f.Pair),
			Metric:      float32(f.Metric),
			Threshold:   float32(f.Threshold),
			Message:     f.Message,
			Remediation: ptrString(f.Remediation),
		})
	}
	return generated.PaletteAuditReport{
		PaletteID: r.PaletteID,
		Passed:    r.Passed,
		PassCount: r.PassCount,
		FailCount: r.FailCount,
		Findings:  findings,
	}
}

func mapFeedback(fb palette.Feedback) generated.PaletteFeedback {
	ts, err := time.Parse(time.RFC3339, fb.UpdatedAt)
	if err != nil {
		ts = time.Now().UTC()
	}
	var notes *[]generated.BiomeFeedbackNote
	if len(fb.BiomeNotes) > 0 {
		list := make([]generated.BiomeFeedbackNote, 0, len(fb.BiomeNotes))
		for _, n := range fb.BiomeNotes {
			list = append(list, generated.BiomeFeedbackNote{
				BiomeID: n.BiomeID,
				Status:  generated.BiomeFeedbackNoteStatus(n.Status),
				Note:    n.Note,
			})
		}
		notes = &list
	}
	return generated.PaletteFeedback{
		SchemaVersion: fb.SchemaVersion,
		PaletteID:     fb.PaletteID,
		UpdatedAt:     ts,
		Status:        generated.PaletteFeedbackStatus(fb.Status),
		Notes:         ptrString(fb.Notes),
		BiomeNotes:    notes,
	}
}

func mapExtractResult(res app.ExtractPaletteResult) generated.ExtractPaletteResponse {
	items := make([]generated.ExtractedImageResult, 0, len(res.Results))
	for _, r := range res.Results {
		clusters := make([]generated.ColorCluster, 0, len(r.Clusters))
		for _, c := range r.Clusters {
			clusters = append(clusters, generated.ColorCluster{
				Hex:           c.Hex,
				L:             float32(c.L),
				C:             float32(c.C),
				H:             float32(c.H),
				Ratio:         float32(c.Ratio),
				SuggestedRole: c.SuggestedRole,
			})
		}
		items = append(items, generated.ExtractedImageResult{
			BiomeID:    r.BiomeID,
			Source:     r.Source,
			KeyProfile: generated.ExtractedImageResultKeyProfile(r.KeyProfile),
			P10L:       float32(r.P10L),
			P50L:       float32(r.P50L),
			P90L:       float32(r.P90L),
			Clusters:   clusters,
		})
	}
	return generated.ExtractPaletteResponse{
		Results:       items,
		SuggestedSpec: mapBiomeThemeSpec(res.SuggestedSpec),
	}
}

func mapAnchor(a palette.OklchAnchor) generated.OklchAnchor {
	return generated.OklchAnchor{
		L:         float32(a.L),
		C:         float32(a.C),
		H:         float32(a.H),
		RampStops: generated.OklchAnchorRampStops(a.RampStops),
	}
}

func unmapAnchor(a generated.OklchAnchor) palette.OklchAnchor {
	return palette.OklchAnchor{
		L:         float64(a.L),
		C:         float64(a.C),
		H:         float64(a.H),
		RampStops: int(a.RampStops),
	}
}

func mapProvenanceMeta(p *domain.ProvenanceMeta) *generated.AssetProvenanceMeta {
	if p == nil {
		return nil
	}
	out := &generated.AssetProvenanceMeta{
		LicenseSpdx: ptrString(p.LicenseSPDX),
		Author:      ptrString(p.Author),
		Model:       ptrString(p.Model),
		Notes:       ptrString(p.Notes),
	}
	if p.Origin != "" {
		o := generated.AssetProvenanceMetaOrigin(p.Origin)
		out.Origin = &o
	}
	if len(p.SourceURLs) > 0 {
		cp := append([]string(nil), p.SourceURLs...)
		out.SourceUrls = &cp
	}
	return out
}

func unmapProvenanceMeta(p *generated.AssetProvenanceMeta) *domain.ProvenanceMeta {
	if p == nil {
		return nil
	}
	out := &domain.ProvenanceMeta{
		LicenseSPDX: derefString(p.LicenseSpdx),
		Author:      derefString(p.Author),
		Model:       derefString(p.Model),
		Notes:       derefString(p.Notes),
	}
	if p.Origin != nil {
		out.Origin = string(*p.Origin)
	}
	if p.SourceUrls != nil && len(*p.SourceUrls) > 0 {
		out.SourceURLs = append([]string(nil), (*p.SourceUrls)...)
	}
	return out
}

func mapBiomeThemeSpec(s palette.BiomeThemeSpec) generated.BiomeThemeSpec {
	biomes := make([]generated.BiomeSpec, 0, len(s.Biomes))
	for _, b := range s.Biomes {
		var refs *[]string
		if len(b.ReferenceImages) > 0 {
			cp := make([]string, len(b.ReferenceImages))
			copy(cp, b.ReferenceImages)
			refs = &cp
		}
		biomes = append(biomes, generated.BiomeSpec{
			ID:              b.ID,
			Name:            b.Name,
			ReferenceImages: refs,
			Anchors: generated.BiomeAnchors{
				Ground:      mapAnchor(b.Anchors.Ground),
				Foliage:     mapAnchor(b.Anchors.Foliage),
				Structural:  mapAnchor(b.Anchors.Structural),
				Interactive: mapAnchor(b.Anchors.Interactive),
				Hazard:      mapAnchor(b.Anchors.Hazard),
				UISurface:   mapAnchor(b.Anchors.UISurface),
				UIText:      mapAnchor(b.Anchors.UIText),
			},
			Atmosphere: generated.BiomeAtmosphere{
				KeyLight:      b.Atmosphere.KeyLight,
				ShadowTint:    b.Atmosphere.ShadowTint,
				FogColor:      b.Atmosphere.FogColor,
				RimColor:      b.Atmosphere.RimColor,
				BiomeStrength: float32(b.Atmosphere.BiomeStrength),
			},
			Lut: generated.BiomeLutConfig{
				Size:               generated.BiomeLutConfigSize(b.Lut.Size),
				Contrast:           float32(b.Lut.Contrast),
				Saturation:         float32(b.Lut.Saturation),
				ShadowCoolShift:    float32(b.Lut.ShadowCoolShift),
				HighlightWarmShift: float32(b.Lut.HighlightWarmShift),
			},
		})
	}
	return generated.BiomeThemeSpec{
		SchemaVersion: s.SchemaVersion,
		ID:            s.ID,
		Name:          s.Name,
		StyleProfile:  generated.BiomeThemeSpecStyleProfile(s.StyleProfile),
		Budget: generated.PaletteBudget{
			GroundRatio:            float32(s.Budget.GroundRatio),
			StructuralRatio:        float32(s.Budget.StructuralRatio),
			AccentMaxRatio:         float32(s.Budget.AccentMaxRatio),
			MinFigureGroundDeltaL:  float32(s.Budget.MinFigureGroundDeltaL),
			MinUITextApcaLc:        float32(s.Budget.MinUITextApcaLc),
			MinCvdSeparationDeltaE: float32(s.Budget.MinCvdSeparationDeltaE),
		},
		Biomes:     biomes,
		Provenance: mapProvenanceMeta(s.Provenance),
	}
}

func unmapBiomeThemeSpec(s generated.BiomeThemeSpec) palette.BiomeThemeSpec {
	biomes := make([]palette.BiomeSpec, 0, len(s.Biomes))
	for _, b := range s.Biomes {
		var refs []string
		if b.ReferenceImages != nil {
			refs = make([]string, len(*b.ReferenceImages))
			copy(refs, *b.ReferenceImages)
		}
		biomes = append(biomes, palette.BiomeSpec{
			ID:              b.ID,
			Name:            b.Name,
			ReferenceImages: refs,
			Anchors: palette.BiomeAnchors{
				Ground:      unmapAnchor(b.Anchors.Ground),
				Foliage:     unmapAnchor(b.Anchors.Foliage),
				Structural:  unmapAnchor(b.Anchors.Structural),
				Interactive: unmapAnchor(b.Anchors.Interactive),
				Hazard:      unmapAnchor(b.Anchors.Hazard),
				UISurface:   unmapAnchor(b.Anchors.UISurface),
				UIText:      unmapAnchor(b.Anchors.UIText),
			},
			Atmosphere: palette.BiomeAtmosphere{
				KeyLight:      b.Atmosphere.KeyLight,
				ShadowTint:    b.Atmosphere.ShadowTint,
				FogColor:      b.Atmosphere.FogColor,
				RimColor:      b.Atmosphere.RimColor,
				BiomeStrength: float64(b.Atmosphere.BiomeStrength),
			},
			Lut: palette.BiomeLutConfig{
				Size:               int(b.Lut.Size),
				Contrast:           float64(b.Lut.Contrast),
				Saturation:         float64(b.Lut.Saturation),
				ShadowCoolShift:    float64(b.Lut.ShadowCoolShift),
				HighlightWarmShift: float64(b.Lut.HighlightWarmShift),
			},
		})
	}
	return palette.BiomeThemeSpec{
		SchemaVersion: s.SchemaVersion,
		ID:            s.ID,
		Name:          s.Name,
		StyleProfile:  string(s.StyleProfile),
		Budget: palette.PaletteBudget{
			GroundRatio:            float64(s.Budget.GroundRatio),
			StructuralRatio:        float64(s.Budget.StructuralRatio),
			AccentMaxRatio:         float64(s.Budget.AccentMaxRatio),
			MinFigureGroundDeltaL:  float64(s.Budget.MinFigureGroundDeltaL),
			MinUITextApcaLc:        float64(s.Budget.MinUITextApcaLc),
			MinCvdSeparationDeltaE: float64(s.Budget.MinCvdSeparationDeltaE),
		},
		Biomes:     biomes,
		Provenance: unmapProvenanceMeta(s.Provenance),
	}
}
