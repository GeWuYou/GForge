// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package adapters probes optional external game development toolchains.
package adapters

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Tool availability statuses returned by ProbeTools.
const (
	StatusAvailable = "available"
	StatusMissing   = "missing"
)

const (
	probeTimeout      = 2 * time.Second
	maxVersionLineLen = 200
)

// ToolProbe describes the detected installation status of an optional external tool.
type ToolProbe struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	License string `json:"license"`
	Notes   string `json:"notes,omitempty"`
}

type toolSpec struct {
	name        string
	candidates  []string
	versionArgs []string
	license     string
	notes       string
}

var defaultToolSpecs = []toolSpec{
	{
		name:        "godot",
		candidates:  []string{"godot4", "godot"},
		versionArgs: []string{"--version"},
		license:     "MIT",
		notes:       "Optional headless Godot 4 runtime for scene and shader verification.",
	},
	{
		name:        "aseprite",
		candidates:  []string{"aseprite"},
		versionArgs: []string{"--version"},
		license:     "EULA/Source-Available",
		notes:       "Optional pixel-art sprite editor for palette and sprite export.",
	},
	{
		name:        "blender",
		candidates:  []string{"blender"},
		versionArgs: []string{"--version"},
		license:     "GPL-3.0",
		notes:       "Optional 3D authoring and headless rendering pipeline.",
	},
	{
		name:        "ffmpeg",
		candidates:  []string{"ffmpeg"},
		versionArgs: []string{"-version"},
		license:     "LGPL/GPL",
		notes:       "Optional media transcoding and capture tooling.",
	},
	{
		name:        "ffprobe",
		candidates:  []string{"ffprobe"},
		versionArgs: []string{"-version"},
		license:     "LGPL/GPL",
		notes:       "Optional media stream inspector for trailer deliverable QA.",
	},
	{
		name:        "resvg",
		candidates:  []string{"resvg"},
		versionArgs: []string{"--version"},
		license:     "MPL-2.0",
		notes:       "Optional SVG rasterizer for vector UI icons.",
	},
	{
		name:        "msdf-atlas-gen",
		candidates:  []string{"msdf-atlas-gen"},
		versionArgs: []string{"-version"},
		license:     "MIT",
		notes:       "Optional multi-channel signed distance field font atlas generator for typography exports.",
	},
	{
		name:        "cwebp",
		candidates:  []string{"cwebp"},
		versionArgs: []string{"-version"},
		license:     "BSD-3-Clause",
		notes:       "Optional libwebp encoder for lossy/lossless WebP sprite and atlas exports (pure-Go VP8L fallback built in).",
	},
	{
		name:        "toktx",
		candidates:  []string{"toktx"},
		versionArgs: []string{"--version"},
		license:     "Apache-2.0",
		notes:       "Optional KTX-Software encoder for Basis Universal ETC1S/UASTC KTX2 GPU textures with mipmaps.",
	},
	{
		name:        "basisu",
		candidates:  []string{"basisu"},
		versionArgs: []string{"-version"},
		license:     "Apache-2.0",
		notes:       "Optional Basis Universal CLI encoder for KTX2 GPU textures.",
	},
	{
		name:        "python3",
		candidates:  []string{"python3"},
		versionArgs: []string{"--version"},
		license:     "PSF",
		notes:       "Optional Python 3 interpreter for auxiliary art/audio scripts.",
	},
	{
		name:        "dotnet",
		candidates:  []string{"dotnet"},
		versionArgs: []string{"--version"},
		license:     "MIT",
		notes:       "Optional .NET SDK for C# game engine projects.",
	},
}

// ProbeTools probes all known optional external game development tools on PATH.
// Results are always returned in deterministic tool order.
func ProbeTools(ctx context.Context) []ToolProbe {
	return probeSpecs(ctx, defaultToolSpecs)
}

func probeSpecs(ctx context.Context, specs []toolSpec) []ToolProbe {
	results := make([]ToolProbe, len(specs))
	var wg sync.WaitGroup
	for i, spec := range specs {
		wg.Add(1)
		go func(idx int, sp toolSpec) {
			defer wg.Done()
			results[idx] = probeOne(ctx, sp)
		}(i, spec)
	}
	wg.Wait()
	return results
}

func probeOne(ctx context.Context, spec toolSpec) ToolProbe {
	probe := ToolProbe{
		Name:    spec.name,
		Status:  StatusMissing,
		License: spec.license,
		Notes:   spec.notes,
	}
	foundPath := lookupCandidate(spec.candidates)
	if foundPath == "" {
		return probe
	}

	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	out, err := exec.CommandContext(probeCtx, foundPath, spec.versionArgs...).CombinedOutput()
	if err != nil {
		probe.Status = StatusMissing
		probe.Path = foundPath
		probe.Version = ParseVersionLine(string(out))
		return probe
	}
	probe.Status = StatusAvailable
	probe.Path = foundPath
	probe.Version = ParseVersionLine(string(out))
	return probe
}

func lookupCandidate(candidates []string) string {
	for _, bin := range candidates {
		if p, err := exec.LookPath(bin); err == nil && p != "" {
			return p
		}
	}
	return ""
}

// ParseVersionLine extracts the first non-empty trimmed line from tool version output.
func ParseVersionLine(raw string) string {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if len(trimmed) > maxVersionLineLen {
			return trimmed[:maxVersionLineLen]
		}
		return trimmed
	}
	return ""
}
