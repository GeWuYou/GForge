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

// analyzeWAVMetrics parses standard PCM 16-bit WAV headers and computes duration, peak/RMS dBFS,
// clipping flag, and a compact 48-bin waveform envelope in pure Go.
func analyzeWAVMetrics(raw []byte) (map[string]any, bool) {
	sampleRate, channels, pcmData, ok := parseWAVPCM16(raw)
	if !ok {
		return nil, false
	}
	bytesPerFrame := channels * 2
	frameCount := len(pcmData) / bytesPerFrame
	if frameCount == 0 {
		return nil, false
	}
	durationMs := float64(frameCount) * 1000.0 / float64(sampleRate)
	peak, rms, waveform := measurePCM16Envelope(pcmData, bytesPerFrame, frameCount, 48)
	peakDB := -96.0
	if peak > 1e-6 {
		peakDB = math.Round(20*math.Log10(peak)*10) / 10
	}
	rmsDB := -96.0
	if rms > 1e-6 {
		rmsDB = math.Round(20*math.Log10(rms)*10) / 10
	}
	return map[string]any{
		"sampleRate": sampleRate,
		"channels":   channels,
		"durationMs": math.Round(durationMs*10) / 10,
		"peakDb":     peakDB,
		"rmsDb":      rmsDB,
		"clipped":    peak >= 0.999,
		"waveform":   waveform,
	}, true
}

func parseWAVPCM16(raw []byte) (int, int, []byte, bool) {
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return 0, 0, nil, false
	}
	var sampleRate, channels, bitsPerSample int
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
			channels = int(binary.LittleEndian.Uint16(raw[pos+2 : pos+4]))
			sampleRate = int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
			bitsPerSample = int(binary.LittleEndian.Uint16(raw[pos+14 : pos+16]))
		} else if chunkID == "data" {
			pcmData = raw[pos : pos+chunkSize]
		}
		pos += chunkSize + chunkSize%2
	}
	if sampleRate <= 0 || channels <= 0 || bitsPerSample != 16 || len(pcmData) < 2 {
		return 0, 0, nil, false
	}
	return sampleRate, channels, pcmData, true
}

func measurePCM16Envelope(pcmData []byte, bytesPerFrame, frameCount, bins int) (float64, float64, []float64) {
	waveform := make([]float64, bins)
	peak := 0.0
	sumSq := 0.0
	for i := 0; i < frameCount; i++ {
		off := i * bytesPerFrame
		u := int(binary.LittleEndian.Uint16(pcmData[off : off+2]))
		if u >= 32768 {
			u -= 65536
		}
		s := math.Abs(float64(u) / 32768.0)
		if s > peak {
			peak = s
		}
		sumSq += s * s
		binIdx := min(bins-1, (i*bins)/frameCount)
		if s > waveform[binIdx] {
			waveform[binIdx] = math.Round(s*1000) / 1000
		}
	}
	return peak, math.Sqrt(sumSq / float64(frameCount)), waveform
}
