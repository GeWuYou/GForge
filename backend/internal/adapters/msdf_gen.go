// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/typography"
)

// GenerateMSDFAtlasExternal runs external `msdf-atlas-gen` when installed on PATH and a single
// font file is configured (no fallback chain and single-page mode). When unavailable or not
// applicable, it cleanly returns (zero, false, nil) so callers fall back to pure-Go MSDF.
func GenerateMSDFAtlasExternal(
	ctx context.Context,
	spec typography.TypographySpec,
	fontPath string,
) (typography.RasterizedAtlas, bool, error) {
	bin, ok := ProbeMSDFAtlasGen()
	if !ok {
		return typography.RasterizedAtlas{}, false, nil
	}
	if strings.TrimSpace(fontPath) == "" || len(spec.FallbackFontPaths) > 0 || spec.MultiPage {
		return typography.RasterizedAtlas{}, false, nil
	}
	if info, statErr := os.Stat(fontPath); statErr != nil || info.IsDir() {
		return typography.RasterizedAtlas{}, false, nil //nolint:nilerr // unavailable font path cleanly falls back to pure-Go MSDF
	}
	mode, err := typography.NormalizeAtlasMode(spec.AtlasMode)
	if err != nil {
		return typography.RasterizedAtlas{}, false, err
	}
	return runMSDFAtlasGen(ctx, bin, spec, fontPath, mode)
}

func runMSDFAtlasGen(
	ctx context.Context,
	bin string,
	spec typography.TypographySpec,
	fontPath, mode string,
) (typography.RasterizedAtlas, bool, error) {
	tmpDir, err := os.MkdirTemp("", "gforge-msdf-*")
	if err != nil {
		return typography.RasterizedAtlas{}, false, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	charsetPath := filepath.Join(tmpDir, "charset.txt")
	if err := writeMSDFCharsetFile(charsetPath, spec); err != nil {
		return typography.RasterizedAtlas{}, false, err
	}

	outPNG := filepath.Join(tmpDir, "atlas.png")
	outJSON := filepath.Join(tmpDir, "atlas.json")
	size := max(8, spec.BaseSizePx)
	spread := max(2, spec.SDFSpreadPx)
	if spec.SDFSpreadPx <= 0 {
		spread = 4
	}
	args := []string{
		"-font", fontPath,
		"-charset", charsetPath,
		"-type", mode,
		"-size", strconv.Itoa(size),
		"-pxrange", strconv.Itoa(spread * 2),
		"-yorigin", "top",
		"-imageout", outPNG,
		"-json", outJSON,
	}
	if maxDim := typography.ResolveMaxAtlasSize(spec); maxDim > 0 {
		args = append(args, "-potr")
	}

	var stderr bytes.Buffer
	// #nosec G204 -- bin is discovered via exec.LookPath("msdf-atlas-gen") with explicit flags.
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return typography.RasterizedAtlas{}, false, fmt.Errorf("msdf-atlas-gen failed: %s", strings.TrimSpace(stderr.String()))
	}

	// #nosec G304 -- outJSON and outPNG are generated inside our private temp dir.
	rawJSON, err := os.ReadFile(outJSON)
	if err != nil {
		return typography.RasterizedAtlas{}, false, fmt.Errorf("read msdf-atlas-gen json: %w", err)
	}
	// #nosec G304 -- outPNG is generated inside our private temp dir.
	pngBytes, err := os.ReadFile(outPNG)
	if err != nil {
		return typography.RasterizedAtlas{}, false, fmt.Errorf("read msdf-atlas-gen png: %w", err)
	}
	atlas, err := parseMSDFAtlasGenOutput(spec, mode, rawJSON, pngBytes)
	if err != nil {
		return typography.RasterizedAtlas{}, false, err
	}
	return atlas, true, nil
}

func writeMSDFCharsetFile(dest string, spec typography.TypographySpec) error {
	plan := typography.ComputeFontSubset(spec, nil, nil)
	var sb strings.Builder
	for _, r := range plan.SubsetRunes {
		fmt.Fprintf(&sb, "0x%X ", r)
	}
	return os.WriteFile(dest, []byte(strings.TrimSpace(sb.String())+"\n"), 0o600)
}

type msdfAtlasJSON struct {
	Atlas struct {
		Type          string  `json:"type"`
		DistanceRange float64 `json:"distanceRange"`
		Size          float64 `json:"size"`
		Width         int     `json:"width"`
		Height        int     `json:"height"`
		YOrigin       string  `json:"yOrigin"`
	} `json:"atlas"`
	Metrics struct {
		EmSize     float64 `json:"emSize"`
		LineHeight float64 `json:"lineHeight"`
		Ascender   float64 `json:"ascender"`
		Descender  float64 `json:"descender"`
	} `json:"metrics"`
	Glyphs []struct {
		Unicode     int     `json:"unicode"`
		Advance     float64 `json:"advance"`
		PlaneBounds *struct {
			Left   float64 `json:"left"`
			Bottom float64 `json:"bottom"`
			Right  float64 `json:"right"`
			Top    float64 `json:"top"`
		} `json:"planeBounds"`
		AtlasBounds *struct {
			Left   float64 `json:"left"`
			Bottom float64 `json:"bottom"`
			Right  float64 `json:"right"`
			Top    float64 `json:"top"`
		} `json:"atlasBounds"`
	} `json:"glyphs"`
	Kerning []struct {
		Unicode1 int     `json:"unicode1"`
		Unicode2 int     `json:"unicode2"`
		Advance  float64 `json:"advance"`
	} `json:"kerning"`
}

func parseMSDFAtlasGenOutput(
	spec typography.TypographySpec,
	mode string,
	rawJSON, pngBytes []byte,
) (typography.RasterizedAtlas, error) {
	if _, err := domain.ValidatePNGConfigBytes(pngBytes); err != nil {
		return typography.RasterizedAtlas{}, err
	}
	var doc msdfAtlasJSON
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return typography.RasterizedAtlas{}, fmt.Errorf("decode msdf-atlas-gen json: %w", err)
	}
	if doc.Atlas.Width <= 0 || doc.Atlas.Height <= 0 {
		return typography.RasterizedAtlas{}, domain.InvalidInputError("msdf-atlas-gen json has invalid atlas dimensions", nil)
	}
	pxSize := doc.Atlas.Size
	if pxSize <= 0 {
		pxSize = float64(max(8, spec.BaseSizePx))
	}
	lineH := max(1, int(math.Round(doc.Metrics.LineHeight*pxSize)))
	if doc.Metrics.LineHeight <= 0 {
		lineH = int(math.Round(pxSize * max(1.0, spec.LineHeight)))
	}
	base := max(1, int(math.Round(doc.Metrics.Ascender*pxSize)))
	if doc.Metrics.Ascender <= 0 {
		base = int(math.Round(pxSize * 0.8))
	}
	spread := max(2, int(math.Round(doc.Atlas.DistanceRange/2.0)))
	if doc.Atlas.DistanceRange <= 0 {
		spread = max(2, spec.SDFSpreadPx)
	}
	yBottom := strings.EqualFold(strings.TrimSpace(doc.Atlas.YOrigin), "bottom")
	glyphs := parseMSDFGlyphs(&doc, pxSize, base, yBottom)
	kernings := parseMSDFKernings(&doc, pxSize)

	sum := sha256.Sum256(pngBytes)
	shaHex := hex.EncodeToString(sum[:])
	page := typography.AtlasPage{
		PageIndex:  0,
		Width:      doc.Atlas.Width,
		Height:     doc.Atlas.Height,
		GlyphCount: len(glyphs),
		PNGBytes:   pngBytes,
		SHA256:     shaHex,
	}
	atlasMode := strings.ToLower(strings.TrimSpace(doc.Atlas.Type))
	if atlasMode == "" {
		atlasMode = mode
	}
	return typography.RasterizedAtlas{
		Width:     doc.Atlas.Width,
		Height:    doc.Atlas.Height,
		LineH:     lineH,
		Base:      base,
		SpreadPx:  spread,
		UsedFont:  true,
		AtlasMode: atlasMode,
		Generator: "msdf-atlas-gen",
		Pages:     []typography.AtlasPage{page},
		Glyphs:    glyphs,
		Kernings:  kernings,
		PNGBytes:  pngBytes,
		SHA256:    shaHex,
	}, nil
}

func parseMSDFGlyphs(doc *msdfAtlasJSON, pxSize float64, base int, yBottom bool) []typography.GlyphMetrics {
	glyphs := make([]typography.GlyphMetrics, 0, len(doc.Glyphs))
	for _, g := range doc.Glyphs {
		r, ok := safeUnicodeRune(g.Unicode)
		if !ok {
			continue
		}
		gm := typography.GlyphMetrics{
			Rune:     r,
			XAdvance: max(1, int(math.Round(g.Advance*pxSize))),
		}
		if g.AtlasBounds != nil {
			x := int(math.Floor(g.AtlasBounds.Left))
			w := max(1, int(math.Ceil(g.AtlasBounds.Right))-x)
			var y, h int
			if yBottom {
				top := doc.Atlas.Height - int(math.Ceil(g.AtlasBounds.Top))
				bot := doc.Atlas.Height - int(math.Floor(g.AtlasBounds.Bottom))
				y = max(0, top)
				h = max(1, bot-y)
			} else {
				y = max(0, int(math.Floor(g.AtlasBounds.Top)))
				h = max(1, int(math.Ceil(g.AtlasBounds.Bottom))-y)
			}
			gm.X, gm.Y, gm.Width, gm.Height = x, y, w, h
		}
		if g.PlaneBounds != nil {
			gm.XOffset = int(math.Round(g.PlaneBounds.Left * pxSize))
			if yBottom {
				gm.YOffset = base - int(math.Round(g.PlaneBounds.Top*pxSize))
			} else {
				gm.YOffset = base + int(math.Round(g.PlaneBounds.Top*pxSize))
			}
		}
		glyphs = append(glyphs, gm)
	}
	sort.Slice(glyphs, func(i, j int) bool { return glyphs[i].Rune < glyphs[j].Rune })
	return glyphs
}

func parseMSDFKernings(doc *msdfAtlasJSON, pxSize float64) []typography.KerningPair {
	kernings := make([]typography.KerningPair, 0, len(doc.Kerning))
	for _, k := range doc.Kerning {
		r1, ok1 := safeUnicodeRune(k.Unicode1)
		r2, ok2 := safeUnicodeRune(k.Unicode2)
		if !ok1 || !ok2 {
			continue
		}
		if amt := int(math.Round(k.Advance * pxSize)); amt != 0 {
			kernings = append(kernings, typography.KerningPair{
				First:  r1,
				Second: r2,
				Amount: amt,
			})
		}
	}
	return kernings
}

func safeUnicodeRune(cp int) (rune, bool) {
	if cp < 0 || cp > 0x10FFFF {
		return 0, false
	}
	return rune(cp), true //nolint:gosec // G115: cp strictly bounded to [0, 0x10FFFF]
}
