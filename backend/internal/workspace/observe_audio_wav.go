// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

func parseTolerantAudioRecipes(wfs FS, recipePaths []string) (map[string]map[string]any, []string) {
	out := make(map[string]map[string]any)
	var warnings []string
	for _, rel := range recipePaths {
		raw, err := wfs.ReadFile(rel)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("audio recipe %s unreadable: %v", rel, err))
			continue
		}
		var doc map[string]any
		if uErr := json.Unmarshal(raw, &doc); uErr != nil {
			warnings = append(warnings, fmt.Sprintf("audio recipe %s invalid json: %v", rel, uErr))
			continue
		}
		cues, ok := doc["cues"]
		if !ok {
			continue
		}
		ingestRecipeCues(rel, cues, out)
	}
	return out, warnings
}

func ingestRecipeCues(recipeRel string, cues any, out map[string]map[string]any) {
	switch typed := cues.(type) {
	case []any:
		for _, item := range typed {
			if m, ok := item.(map[string]any); ok {
				id := firstNonEmptyStr(strField(m, "id"), strField(m, "cueId"), strField(m, "name"))
				attachRecipeSummary(recipeRel, id, m, out)
			}
		}
	case map[string]any:
		for k, item := range typed {
			if m, ok := item.(map[string]any); ok {
				attachRecipeSummary(recipeRel, k, m, out)
			}
		}
	}
}

func attachRecipeSummary(recipeRel, id string, m map[string]any, out map[string]map[string]any) {
	if id == "" {
		return
	}
	summary := map[string]any{
		"recipeFile": recipeRel,
		"id":         id,
		"mode":       "external-recipe",
	}
	if types := extractRecipeLayerTypes(m); len(types) > 0 {
		summary["layerTypes"] = types
	}
	out[strings.ToLower(id)] = summary
	out[normalizeLooseCueKey(id)] = summary
}

func extractRecipeLayerTypes(m map[string]any) []string {
	layers, ok := m["layers"].([]any)
	if !ok {
		return nil
	}
	types := make([]string, 0, len(layers))
	for _, l := range layers {
		if lm, ok := l.(map[string]any); ok {
			if t := strField(lm, "type"); t != "" {
				types = append(types, t)
			}
		}
	}
	return types
}

func lookupAudioRecipe(byCue map[string]map[string]any, cueID string) (map[string]any, bool) {
	if r, ok := byCue[strings.ToLower(cueID)]; ok {
		return r, true
	}
	if r, ok := byCue[normalizeLooseCueKey(cueID)]; ok {
		return r, true
	}
	return nil, false
}

func normalizeLooseCueKey(s string) string {
	lower := strings.ToLower(s)
	lower = strings.TrimPrefix(lower, "sfx_")
	lower = strings.ReplaceAll(lower, "_", "")
	lower = strings.ReplaceAll(lower, ".", "")
	lower = strings.ReplaceAll(lower, "-", "")
	return lower
}

// analyzeWAVMetrics parses standard PCM (16/24/32-bit int) and IEEE float (32/64-bit) WAV headers
// and computes duration, peak/RMS dBFS across all channels, clipping flag, and a 48-bin waveform.
func analyzeWAVMetrics(raw []byte) (map[string]any, bool) {
	hdr, pcmData, ok := parseWAVData(raw)
	if !ok {
		return nil, false
	}
	bytesPerSample := hdr.bitsPerSample / 8
	bytesPerFrame := hdr.channels * bytesPerSample
	if bytesPerFrame <= 0 {
		return nil, false
	}
	frameCount := len(pcmData) / bytesPerFrame
	if frameCount == 0 {
		return nil, false
	}
	durationMs := float64(frameCount) * 1000.0 / float64(hdr.sampleRate)
	peak, rms, waveform := measureWAVEnvelope(pcmData, hdr, bytesPerSample, bytesPerFrame, frameCount, 48)
	peakDB := -96.0
	if peak > 1e-6 {
		peakDB = math.Round(20*math.Log10(peak)*10) / 10
	}
	rmsDB := -96.0
	if rms > 1e-6 {
		rmsDB = math.Round(20*math.Log10(rms)*10) / 10
	}
	return map[string]any{
		"sampleRate":    hdr.sampleRate,
		"channels":      hdr.channels,
		"bitsPerSample": hdr.bitsPerSample,
		"audioFormat":   hdr.audioFormat,
		"durationMs":    math.Round(durationMs*10) / 10,
		"peakDb":        peakDB,
		"rmsDb":         rmsDB,
		"clipped":       peak >= 0.999,
		"waveform":      waveform,
	}, true
}

type wavFormatHeader struct {
	audioFormat   int
	channels      int
	sampleRate    int
	bitsPerSample int
}

func parseWAVData(raw []byte) (wavFormatHeader, []byte, bool) {
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return wavFormatHeader{}, nil, false
	}
	var hdr wavFormatHeader
	var pcmData []byte
	pos := 12
	for pos+8 <= len(raw) {
		chunkID := string(raw[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		if chunkSize < 0 || pos+chunkSize > len(raw) {
			break
		}
		if chunkID == "fmt " && chunkSize >= 16 {
			hdr.audioFormat = int(binary.LittleEndian.Uint16(raw[pos : pos+2]))
			hdr.channels = int(binary.LittleEndian.Uint16(raw[pos+2 : pos+4]))
			hdr.sampleRate = int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
			hdr.bitsPerSample = int(binary.LittleEndian.Uint16(raw[pos+14 : pos+16]))
		} else if chunkID == "data" {
			pcmData = raw[pos : pos+chunkSize]
		}
		pos += chunkSize + chunkSize%2
	}
	if hdr.sampleRate <= 0 || hdr.channels <= 0 || len(pcmData) == 0 {
		return wavFormatHeader{}, nil, false
	}
	switch hdr.audioFormat {
	case 1:
		if hdr.bitsPerSample != 16 && hdr.bitsPerSample != 24 && hdr.bitsPerSample != 32 {
			return wavFormatHeader{}, nil, false
		}
	case 3:
		if hdr.bitsPerSample != 32 && hdr.bitsPerSample != 64 {
			return wavFormatHeader{}, nil, false
		}
	default:
		return wavFormatHeader{}, nil, false
	}
	return hdr, pcmData, true
}

func measureWAVEnvelope(pcmData []byte, hdr wavFormatHeader, bytesPerSample, bytesPerFrame, frameCount, bins int) (float64, float64, []float64) {
	waveform := make([]float64, bins)
	peak := 0.0
	sumSq := 0.0
	totalSamples := frameCount * hdr.channels
	for i := 0; i < frameCount; i++ {
		frameBase := i * bytesPerFrame
		framePeak := 0.0
		for ch := 0; ch < hdr.channels; ch++ {
			off := frameBase + ch*bytesPerSample
			s := decodeWAVSample(pcmData[off:off+bytesPerSample], hdr.audioFormat, hdr.bitsPerSample)
			absS := math.Abs(s)
			if absS > peak {
				peak = absS
			}
			if absS > framePeak {
				framePeak = absS
			}
			sumSq += s * s
		}
		binIdx := min(bins-1, (i*bins)/frameCount)
		if framePeak > waveform[binIdx] {
			waveform[binIdx] = math.Round(framePeak*1000) / 1000
		}
	}
	return peak, math.Sqrt(sumSq / float64(max(1, totalSamples))), waveform
}

func decodeWAVSample(b []byte, audioFormat, bitsPerSample int) float64 {
	if audioFormat == 3 {
		if bitsPerSample == 32 {
			v := float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return 0
			}
			return v
		}
		v := math.Float64frombits(binary.LittleEndian.Uint64(b))
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return v
	}
	switch bitsPerSample {
	case 16:
		v := int(b[0]) | int(b[1])<<8
		if v >= 0x8000 {
			v -= 0x10000
		}
		return float64(v) / 32768.0
	case 24:
		v := int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
		if v&0x800000 != 0 {
			v |= ^0xffffff
		}
		return float64(v) / 8388608.0
	case 32:
		v := int64(b[0]) | int64(b[1])<<8 | int64(b[2])<<16 | int64(b[3])<<24
		if v >= 0x80000000 {
			v -= 0x100000000
		}
		return float64(v) / 2147483648.0
	default:
		return 0
	}
}
