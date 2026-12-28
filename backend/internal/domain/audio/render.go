// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// RenderPack deterministically synthesizes all cues and variants of pack into 16-bit PCM WAV bytes
// along with SHA-256 digests, waveform peaks, and an engine-facing AudioManifest.
func RenderPack(pack AudioRecipePack, loader SampleLoader) ([]RenderedVariant, AudioManifest, error) {
	sampleRate := pack.SampleRate
	if sampleRate <= 0 {
		sampleRate = DefaultSampleRate
	}
	peakCeilingDB := floatOr(pack.PeakCeilingDB, DefaultPeakCeilingDB)
	highpassHz := floatOr(pack.HighpassHz, DefaultHighpassHz)
	lowpassHz := floatOr(pack.LowpassHz, DefaultLowpassHz)
	resPrefix := strings.TrimRight(pack.ResPrefix, "/")
	if resPrefix == "" {
		resPrefix = DefaultResPrefix
	}

	sampleCache := make(map[string][]float64)
	variants := make([]RenderedVariant, 0, len(pack.Cues)*2)
	manifestCues := make([]ManifestCue, 0, len(pack.Cues))

	for _, cue := range pack.Cues {
		cueVariants, manifestCue, err := renderCue(
			cue,
			sampleRate,
			peakCeilingDB,
			highpassHz,
			lowpassHz,
			resPrefix,
			loader,
			sampleCache,
		)
		if err != nil {
			return nil, AudioManifest{}, err
		}
		variants = append(variants, cueVariants...)
		manifestCues = append(manifestCues, manifestCue)
	}

	manifest := AudioManifest{
		SchemaVersion: 1,
		SampleRate:    sampleRate,
		Cues:          manifestCues,
	}
	return variants, manifest, nil
}

func renderCue(
	cue CueSpec,
	sampleRate int,
	peakCeilingDB, highpassHz, lowpassHz float64,
	resPrefix string,
	loader SampleLoader,
	sampleCache map[string][]float64,
) ([]RenderedVariant, ManifestCue, error) {
	category := strings.ToLower(cue.Category)
	if category == "" {
		category = CategoryImpact
	}
	durationMs := cue.DurationMs
	if durationMs <= 0 {
		durationMs = 200.0
	}
	numVariants := max(1, cue.Variants)
	baseSeed := defaultCueSeed(cue.ID)
	if cue.Seed != nil {
		baseSeed = *cue.Seed
	}

	extraMs := 0.0
	if cue.Loop {
		extraMs = 140.0
	}
	totalSamples := max(64, int((durationMs+extraMs)*float64(sampleRate)/1000.0))

	rendered := make([]RenderedVariant, 0, numVariants)
	variantPaths := make([]string, 0, numVariants)

	for vIdx := range numVariants {
		rng := newVariantRNG(baseSeed, vIdx)
		mix := make([]float64, totalSamples)
		for _, layer := range cue.Layers {
			startIdx, lBuf, err := renderLayer(layer, sampleRate, durationMs+extraMs, vIdx, rng, loader, sampleCache)
			if err != nil {
				return nil, ManifestCue{}, fmt.Errorf("cue %q variant %d: %w", cue.ID, vIdx, err)
			}
			endIdx := min(totalSamples, startIdx+len(lBuf))
			for i := startIdx; i < endIdx; i++ {
				mix[i] += lBuf[i-startIdx]
			}
		}

		final := finalizeBuffer(mix, sampleRate, category, cue.Loop, highpassHz, lowpassHz, peakCeilingDB, cue.TargetRMSDB)
		filename := cueVariantFilename(cue, numVariants, vIdx)
		wavBytes := EncodeWAV(final, sampleRate)
		sum := sha256.Sum256(wavBytes)

		rendered = append(rendered, RenderedVariant{
			CueID:        cue.ID,
			VariantIndex: vIdx,
			Filename:     filename,
			WAVBytes:     wavBytes,
			SHA256:       hex.EncodeToString(sum[:]),
			DurationMs:   roundTo(float64(len(final))*1000.0/float64(sampleRate), 3),
			Waveform:     ComputeWaveformPeaks(final, DefaultWaveformBins),
		})
		variantPaths = append(variantPaths, resPrefix+"/"+filename)
	}

	return rendered, buildManifestCue(cue, category, variantPaths), nil
}

func cueVariantFilename(cue CueSpec, numVariants, vIdx int) string {
	if numVariants == 1 && cue.FileName != "" {
		return cue.FileName
	}
	if vIdx == 0 {
		return cue.ID + ".wav"
	}
	return fmt.Sprintf("%s_%d.wav", cue.ID, vIdx+1)
}

func buildManifestCue(cue CueSpec, category string, variantPaths []string) ManifestCue {
	isUI := category == CategoryUI
	voiceGroup := firstNonEmpty(cue.VoiceGroup, pickString(isUI, "Interface", "Combat"))
	maxConcurrent := cue.MaxConcurrentSameCue
	if maxConcurrent <= 0 {
		maxConcurrent = pickInt(isUI, 2, 3)
	}
	bus := cue.Bus
	if bus == "" {
		switch category {
		case CategoryAmbient:
			bus = "Ambient"
		case CategoryUI:
			bus = "UI"
		default:
			bus = "SFX"
		}
	}

	return ManifestCue{
		CueID:                cue.ID,
		Category:             category,
		Loop:                 cue.Loop,
		Variants:             variantPaths,
		VoiceGroup:           voiceGroup,
		Priority:             cue.Priority,
		MinIntervalMsec:      intOr(cue.MinIntervalMsec, pickInt(isUI, 45, 60)),
		MaxConcurrentSameCue: maxConcurrent,
		GainDB:               cue.GainDB,
		PitchJitter:          floatOr(cue.PitchJitter, pickFloat(isUI, 0.03, 0.05)),
		VolumeJitterDB:       floatOr(cue.VolumeJitterDB, pickFloat(isUI, 0.5, 1.0)),
		Bus:                  bus,
	}
}

func firstNonEmpty(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

func pickString(cond bool, tVal, fVal string) string {
	if cond {
		return tVal
	}
	return fVal
}

func pickInt(cond bool, tVal, fVal int) int {
	if cond {
		return tVal
	}
	return fVal
}

func pickFloat(cond bool, tVal, fVal float64) float64 {
	if cond {
		return tVal
	}
	return fVal
}
