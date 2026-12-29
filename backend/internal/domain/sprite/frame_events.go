// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"encoding/json"
	"fmt"
	"math"
	"path"
	"strings"
)

func hasTimingOrEvents(meta SheetMeta) bool {
	return len(meta.FrameDurationsMs) > 0 || len(meta.FrameEvents) > 0
}

func godotFrameDurationFactor(meta SheetMeta, row, col int, fps float64) float64 {
	if len(meta.FrameDurationsMs) == 0 || fps <= 0 {
		return 1.0
	}
	ms := meta.FrameDurationsMs[fmt.Sprintf("%d:%d", row, col)]
	if ms <= 0 {
		return 1.0
	}
	baseMs := 1000.0 / fps
	return math.Round((float64(ms)/baseMs)*1000.0) / 1000.0
}

func frameDurationMsFor(meta SheetMeta, row, col int) int {
	if len(meta.FrameDurationsMs) == 0 {
		return 0
	}
	return meta.FrameDurationsMs[fmt.Sprintf("%d:%d", row, col)]
}

func compileEventsSidecar(target, spriteID, filename string, meta SheetMeta) (ExportArtifact, bool) {
	if !hasTimingOrEvents(meta) {
		return ExportArtifact{}, false
	}
	doc := map[string]any{
		"schemaVersion": 1,
		"spriteId":      spriteID,
		"fps":           meta.FPS,
	}
	if len(meta.FrameDurationsMs) > 0 {
		doc["frameDurationsMs"] = meta.FrameDurationsMs
	}
	if len(meta.FrameEvents) > 0 {
		doc["frameEvents"] = meta.FrameEvents
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, false
	}
	return newSpriteArtifact(target, path.Join(spriteID, filename), append(raw, '\n')), true
}

func remapFrameDurations(in map[string]int, frameMap map[string]string) map[string]int {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int, len(in))
	for k, ms := range in {
		if ms <= 0 {
			continue
		}
		if newKey, ok := frameMap[strings.TrimSpace(k)]; ok {
			out[newKey] = ms
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func remapFrameEvents(events []FrameEvent, frameMap map[string]string) []FrameEvent {
	if len(events) == 0 {
		return nil
	}
	out := make([]FrameEvent, 0, len(events))
	for _, ev := range events {
		key := strings.TrimSpace(ev.Frame)
		if newKey, ok := frameMap[key]; ok {
			ev.Frame = newKey
			out = append(out, ev)
		} else if !strings.Contains(key, ":") && key != "" {
			// Preserve symbolic frame-name events untouched.
			out = append(out, ev)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
