// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"fmt"
	"math"
	"strings"
)

const (
	maxDCOffset     = 0.01
	minPeakLinear   = 0.005
	maxEdgeClick    = 0.08
	maxBeatDeltaMs  = 25.0
	silenceFloorDB  = -120.0
	peakCeilingBump = 0.05
)

// AuditWAVBytes evaluates acoustic QA gates on a 16-bit PCM WAV clip with exact parity
// to audit_audio in audio_pipeline.py. Passing peakCeilingDB >= 0 or NaN selects the
// canonical default ceiling (-0.95 dBFS).
func AuditWAVBytes(
	raw []byte,
	filename, cueID, category string,
	loop bool,
	vfxBeats map[string]float64,
	peakCeilingDB float64,
) AuditMetrics {
	cat := strings.ToLower(category)
	if cat == "" {
		cat = CategoryImpact
	}
	if peakCeilingDB >= 0 || math.IsNaN(peakCeilingDB) {
		peakCeilingDB = DefaultAuditPeakCeilingDB
	}

	sr, ch, chSamples, err := DecodeWAVChannels(raw)
	if err != nil {
		return AuditMetrics{
			File:           filename,
			CueID:          cueID,
			Category:       cat,
			PeakDB:         silenceFloorDB,
			RMSDB:          silenceFloorDB,
			IntegratedLUFS: bs1770SilenceLUFS,
			TruePeakDBTP:   bs1770SilenceDBTP,
			Passed:         false,
			Issues:         []string{fmt.Sprintf("invalid WAV: %v", err)},
		}
	}
	samples := downmixChannelsToMono(chSamples)

	issues := make([]string, 0)
	if len(samples) == 0 {
		issues = append(issues, "empty audio")
		samples = []float64{0.0}
		chSamples = [][]float64{samples}
	}
	if hasNonFiniteChannels(chSamples) {
		issues = append(issues, "non-finite samples")
	}

	dc := measureDCOffset(samples)
	if dc > maxDCOffset {
		issues = append(issues, fmt.Sprintf("DC offset too high (%.4f)", dc))
	}

	peakVal, peakIdx := findPeakChannels(chSamples)
	peakDB := 20.0 * math.Log10(max(1e-9, peakVal))
	if peakVal < minPeakLinear {
		issues = append(issues, fmt.Sprintf("nearly silent (peak %.1f dBFS)", peakDB))
	}
	if peakDB > peakCeilingDB {
		issues = append(issues, fmt.Sprintf("peak exceeds ceiling (%.2f > %.2f dBFS)", peakDB, peakCeilingDB))
	}

	integratedLUFS, truePeakDBTP := MeasureLoudnessBS1770Channels(chSamples, sr)
	if truePeakDBTP > peakCeilingDB {
		issues = append(issues, fmt.Sprintf("true peak exceeds ceiling (%.2f > %.2f dBTP)", truePeakDBTP, peakCeilingDB))
	}

	rmsVal := measureClipRMS(samples, sr, loop)
	rmsDB := 20.0 * math.Log10(rmsVal)
	band := lookupAuditRMSBand(cat)
	if rmsDB < band.MinAllowedDB || rmsDB > band.MaxAllowedDB {
		issues = append(issues, fmt.Sprintf("RMS %.1f dBFS outside %s band [%.1f, %.1f]", rmsDB, cat, band.MinAllowedDB, band.MaxAllowedDB))
	}

	startEdge := math.Abs(samples[0])
	endEdge := math.Abs(samples[len(samples)-1])
	loopSeam, edgeIssues := checkEdgeContinuity(samples, startEdge, endEdge, loop)
	issues = append(issues, edgeIssues...)

	peakTimeMs := float64(peakIdx) * 1000.0 / float64(max(1, sr))
	beatDelta, beatIssue := checkBeatAlignment(cueID, peakTimeMs, vfxBeats)
	if beatIssue != "" {
		issues = append(issues, beatIssue)
	}

	return AuditMetrics{
		File:           filename,
		CueID:          cueID,
		Category:       cat,
		SampleRate:     sr,
		Channels:       ch,
		DurationMs:     roundTo(float64(len(samples))*1000.0/float64(max(1, sr)), 3),
		DCOffset:       roundTo(dc, 6),
		PeakDB:         roundTo(peakDB, 3),
		RMSDB:          roundTo(rmsDB, 3),
		IntegratedLUFS: roundTo(integratedLUFS, 2),
		TruePeakDBTP:   roundTo(truePeakDBTP, 2),
		StartEdge:      roundTo(startEdge, 6),
		EndEdge:        roundTo(endEdge, 6),
		LoopSeamDelta:  loopSeam,
		PeakTimeMs:     roundTo(peakTimeMs, 3),
		BeatDeltaMs:    beatDelta,
		Passed:         len(issues) == 0,
		Issues:         issues,
	}
}

// AuditRenderedPack runs AuditWAVBytes across all rendered variants of pack and aggregates counts.
func AuditRenderedPack(
	pack AudioRecipePack,
	variants []RenderedVariant,
	vfxBeats map[string]float64,
) PackAuditReport {
	cueByID := make(map[string]CueSpec, len(pack.Cues))
	for _, c := range pack.Cues {
		cueByID[c.ID] = c
	}

	auditCeiling := DefaultAuditPeakCeilingDB
	if pack.PeakCeilingDB != nil {
		auditCeiling = min(DefaultAuditPeakCeilingDB, *pack.PeakCeilingDB+peakCeilingBump)
	}

	results := make([]AuditMetrics, 0, len(variants))
	passCount := 0
	failCount := 0

	for _, v := range variants {
		cue := cueByID[v.CueID]
		m := AuditWAVBytes(v.WAVBytes, v.Filename, v.CueID, cue.Category, cue.Loop, vfxBeats, auditCeiling)
		results = append(results, m)
		if m.Passed {
			passCount++
		} else {
			failCount++
		}
	}

	return PackAuditReport{
		PackID:    pack.ID,
		Passed:    failCount == 0 && len(results) > 0,
		PassCount: passCount,
		FailCount: failCount,
		Results:   results,
	}
}

func hasNonFiniteChannels(chSamples [][]float64) bool {
	for _, ch := range chSamples {
		for _, v := range ch {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return true
			}
		}
	}
	return false
}

func measureDCOffset(samples []float64) float64 {
	var sum float64
	for _, v := range samples {
		sum += v
	}
	return math.Abs(sum / float64(len(samples)))
}

func findPeakChannels(chSamples [][]float64) (peakVal float64, peakIdx int) {
	for _, ch := range chSamples {
		for i, v := range ch {
			av := math.Abs(v)
			if av > peakVal {
				peakVal = av
				peakIdx = i
			}
		}
	}
	return peakVal, peakIdx
}

func lookupAuditRMSBand(category string) CategoryRMSBand {
	if band, ok := CategoryRMSDB[category]; ok {
		return band
	}
	return CategoryRMSBand{TargetDB: -24.0, MinAllowedDB: -34.0, MaxAllowedDB: -15.0}
}

func checkEdgeContinuity(samples []float64, startEdge, endEdge float64, loop bool) (*float64, []string) {
	if loop {
		n := len(samples)
		ampDelta := math.Abs(samples[n-1] - samples[0])
		seam := roundTo(ampDelta, 6)
		var issues []string
		if ampDelta > maxEdgeClick {
			issues = append(issues, fmt.Sprintf("loop seam discontinuity (%.3f)", seam))
		} else if n >= 3 {
			// First-derivative slope continuity across the loop wrap boundary:
			// a phase-inverted zero crossing has ampDelta~0 but a sharp slope kink.
			slopeWrap := samples[0] - samples[n-1]
			slopeStart := samples[1] - samples[0]
			slopeEnd := samples[n-1] - samples[n-2]
			expectedSlope := 0.5 * (slopeStart + slopeEnd)
			slopeJump := math.Abs(slopeWrap - expectedSlope)
			slopeDelta := math.Abs(slopeStart - slopeEnd)
			if slopeJump > maxEdgeClick || slopeDelta > maxEdgeClick*1.5 {
				seam = roundTo(max(ampDelta, max(slopeJump, slopeDelta)), 6)
				issues = append(issues, fmt.Sprintf("loop seam slope/phase discontinuity (%.3f)", seam))
			}
		}
		return &seam, issues
	}
	var issues []string
	if startEdge > maxEdgeClick {
		issues = append(issues, fmt.Sprintf("start click edge (%.3f)", startEdge))
	}
	if endEdge > maxEdgeClick {
		issues = append(issues, fmt.Sprintf("end click/cut edge (%.3f)", endEdge))
	}
	return nil, issues
}

func checkBeatAlignment(cueID string, peakTimeMs float64, vfxBeats map[string]float64) (*float64, string) {
	beatMs, ok := vfxBeats[cueID]
	if !ok {
		return nil, ""
	}
	delta := roundTo(math.Abs(peakTimeMs-beatMs), 3)
	if delta > maxBeatDeltaMs {
		return &delta, fmt.Sprintf("peak %.1fms misses beat %.1fms by %.1fms", peakTimeMs, beatMs, delta)
	}
	return &delta, ""
}
