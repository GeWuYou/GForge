// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"path"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	defaultSwapMaxColors = 64
	limitSwapMaxColors   = 256
	swapKMeansSeed       = uint64(1337)
	swapKMeansMaxIters   = 20
)

// SwapSkinSpec defines one target skin variant row in a runtime palette-swap LUT.
type SwapSkinSpec struct {
	ID          string            `json:"id"`
	Name        string            `json:"name,omitempty"`
	BiomeID     string            `json:"biomeId,omitempty"`
	Remap       map[string]string `json:"remap,omitempty"`
	HueShiftDeg float64           `json:"hueShiftDeg,omitempty"`
	SatMult     float64           `json:"satMult,omitempty"`
	LightShift  float64           `json:"lightShift,omitempty"`
}

// SwapLUTOptions configures deterministic palette-swap LUT and indexed sprite generation.
type SwapLUTOptions struct {
	AssetID        string         `json:"assetId"`
	MaxColors      int            `json:"maxColors,omitempty"`
	Skins          []SwapSkinSpec `json:"skins,omitempty"`
	IncludeSkinPNG bool           `json:"includeSkinPngs,omitempty"`
	IncludeGodot   bool           `json:"includeGodot,omitempty"`
	IncludeUnity   bool           `json:"includeUnity,omitempty"`
	AlphaThreshold uint8          `json:"alphaThreshold,omitempty"`
}

// SwapSkinRow records one palette row inside the compiled N x (1+K) swap LUT texture.
type SwapSkinRow struct {
	RowIndex int      `json:"rowIndex"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	BiomeID  string   `json:"biomeId,omitempty"`
	Colors   []string `json:"colors"`
}

// SwapLUTManifest is serialized as <assetId>_swap_manifest.json.
type SwapLUTManifest struct {
	SchemaVersion int           `json:"schemaVersion"`
	AssetID       string        `json:"assetId"`
	PaletteID     string        `json:"paletteId,omitempty"`
	ColorCount    int           `json:"colorCount"`
	SkinCount     int           `json:"skinCount"`
	LUTWidth      int           `json:"lutWidth"`
	LUTHeight     int           `json:"lutHeight"`
	IndexedFile   string        `json:"indexedFile"`
	LUTFile       string        `json:"lutFile"`
	BaseColors    []string      `json:"baseColors"`
	Rows          []SwapSkinRow `json:"rows"`
}

// SwapLUTResult holds the compiled manifest and all deterministic swap LUT artifacts.
type SwapLUTResult struct {
	Manifest  SwapLUTManifest  `json:"manifest"`
	Artifacts []ExportArtifact `json:"-"`
}

type rgbKey struct {
	r, g, b uint8
}

type indexedColor struct {
	key rgbKey
	rgb RGB
	lab OKLab
	hex string
}

// BuildPaletteSwapLUT extracts a deterministic base palette (<= MaxColors, default 64, max 256)
// from srcImg, generates an indexed sprite PNG (R=G=B=idx, original A), builds an N x (1+K)
// swap LUT PNG (row 0 = base, rows 1..K = skins), optional baked skin preview PNGs, a JSON
// manifest, and optional Godot 4 / Unity URP exact nearest-texel LUT swap shaders.
func BuildPaletteSwapLUT(spec BiomeThemeSpec, srcImg image.Image, opts SwapLUTOptions) (SwapLUTResult, error) {
	if srcImg == nil {
		return SwapLUTResult{}, domain.InvalidInputError("source image is required", nil)
	}
	b := srcImg.Bounds()
	if err := domain.ValidateImageDimensions(b.Dx(), b.Dy()); err != nil {
		return SwapLUTResult{}, err
	}
	assetID := sanitizeSwapAssetID(opts.AssetID)
	maxColors := normalizeSwapMaxColors(opts.MaxColors)
	alphaCutoff := max(uint8(1), opts.AlphaThreshold)

	basePalette, exactMap, err := extractDeterministicBasePalette(srcImg, maxColors, alphaCutoff)
	if err != nil {
		return SwapLUTResult{}, err
	}

	indexedImg, indexGrid := buildIndexedSprite(srcImg, basePalette, exactMap, alphaCutoff)
	skins := resolveSwapSkins(spec, opts.Skins)
	rows, rowRGBs, err := buildSwapRows(spec, basePalette, skins)
	if err != nil {
		return SwapLUTResult{}, err
	}

	lutImg := renderSwapLUTImage(rowRGBs)
	indexedBytes, err := encodeDeterministicPNG(indexedImg)
	if err != nil {
		return SwapLUTResult{}, err
	}
	lutBytes, err := encodeDeterministicPNG(lutImg)
	if err != nil {
		return SwapLUTResult{}, err
	}

	baseDir := swapOutputDir(spec.ID, assetID)
	indexedName := assetID + "_indexed.png"
	lutName := assetID + "_swap_lut.png"

	artifacts := make([]ExportArtifact, 0, 4+len(skins))
	artifacts = append(artifacts,
		newArtifact("swap_indexed", "all", path.Join(baseDir, indexedName), indexedBytes),
		newArtifact("swap_lut", "all", path.Join(baseDir, lutName), lutBytes),
	)

	if opts.IncludeSkinPNG {
		for k := 1; k < len(rows); k++ {
			skinImg := renderBakedSkinImage(srcImg, indexGrid, rowRGBs[k], alphaCutoff)
			skinBytes, sErr := encodeDeterministicPNG(skinImg)
			if sErr != nil {
				return SwapLUTResult{}, sErr
			}
			skinFile := fmt.Sprintf("%s_skin_%s.png", assetID, sanitizeSwapAssetID(rows[k].ID))
			artifacts = append(artifacts, newArtifact("swap_skin", rows[k].ID, path.Join(baseDir, skinFile), skinBytes))
		}
	}

	baseHex := make([]string, len(basePalette))
	for i, c := range basePalette {
		baseHex[i] = c.hex
	}
	manifest := SwapLUTManifest{
		SchemaVersion: 1,
		AssetID:       assetID,
		PaletteID:     spec.ID,
		ColorCount:    len(basePalette),
		SkinCount:     len(skins),
		LUTWidth:      len(basePalette),
		LUTHeight:     len(rows),
		IndexedFile:   indexedName,
		LUTFile:       lutName,
		BaseColors:    baseHex,
		Rows:          rows,
	}
	rawManifest, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return SwapLUTResult{}, fmt.Errorf("marshal swap manifest: %w", err)
	}
	artifacts = append(artifacts, newArtifact("swap_manifest", "all", path.Join(baseDir, assetID+"_swap_manifest.json"), append(rawManifest, '\n')))

	if opts.IncludeGodot {
		shader := renderGodotPaletteSwapShader(assetID, manifest.LUTWidth, manifest.LUTHeight)
		artifacts = append(artifacts, newArtifact(TargetGodot, "all", path.Join(baseDir, assetID+"_palette_swap.gdshader"), shader))
	}
	if opts.IncludeUnity {
		shader := renderUnityPaletteSwapShader(assetID, manifest.LUTWidth, manifest.LUTHeight)
		artifacts = append(artifacts, newArtifact(TargetUnity, "all", path.Join(baseDir, assetID+"_PaletteSwap.shader"), shader))
	}

	return SwapLUTResult{
		Manifest:  manifest,
		Artifacts: artifacts,
	}, nil
}

func sanitizeSwapAssetID(raw string) string {
	clean := sanitizeCSSIdent(strings.TrimSpace(raw))
	if clean == "" {
		return "sprite"
	}
	return clean
}

func swapOutputDir(specID, assetID string) string {
	if s := strings.TrimSpace(specID); s != "" {
		return path.Join(s, "swap", assetID)
	}
	return path.Join("swap", assetID)
}

func normalizeSwapMaxColors(n int) int {
	if n <= 0 {
		return defaultSwapMaxColors
	}
	if n > limitSwapMaxColors {
		return limitSwapMaxColors
	}
	return n
}

func extractDeterministicBasePalette(srcImg image.Image, maxColors int, alphaCutoff uint8) ([]indexedColor, map[rgbKey]int, error) {
	b := srcImg.Bounds()
	counts := make(map[rgbKey]int)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(srcImg.At(x, y)).(color.NRGBA)
			if c.A < alphaCutoff {
				continue
			}
			counts[rgbKey{r: c.R, g: c.G, b: c.B}]++
		}
	}
	if len(counts) == 0 {
		return nil, nil, domain.InvalidInputError("source image contains no visible pixels", nil)
	}

	unique := make([]rgbKey, 0, len(counts))
	for k := range counts {
		unique = append(unique, k)
	}
	sortRGBKeys(unique)

	var chosen []indexedColor
	if len(unique) <= maxColors {
		chosen = make([]indexedColor, len(unique))
		for i, k := range unique {
			chosen[i] = makeIndexedColor(k)
		}
	} else {
		chosen = quantizeColorsOKLab(unique, counts, maxColors)
	}

	sort.Slice(chosen, func(i, j int) bool {
		if chosen[i].lab.L != chosen[j].lab.L {
			return chosen[i].lab.L < chosen[j].lab.L
		}
		return chosen[i].hex < chosen[j].hex
	})

	exactMap := make(map[rgbKey]int, len(chosen))
	for i, c := range chosen {
		exactMap[c.key] = i
	}
	return chosen, exactMap, nil
}

func makeIndexedColor(k rgbKey) indexedColor {
	rgb := RGB{R: float64(k.r) / 255.0, G: float64(k.g) / 255.0, B: float64(k.b) / 255.0}
	lab := LinearSRGBToOKLab(toLinear(rgb))
	return indexedColor{
		key: k,
		rgb: rgb,
		lab: lab,
		hex: fmt.Sprintf("#%02X%02X%02X", k.r, k.g, k.b),
	}
}

func sortRGBKeys(keys []rgbKey) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].r != keys[j].r {
			return keys[i].r < keys[j].r
		}
		if keys[i].g != keys[j].g {
			return keys[i].g < keys[j].g
		}
		return keys[i].b < keys[j].b
	})
}

func quantizeColorsOKLab(unique []rgbKey, counts map[rgbKey]int, k int) []indexedColor {
	labs := make([]OKLab, len(unique))
	weights := make([]float64, len(unique))
	for i, uk := range unique {
		labs[i] = makeIndexedColor(uk).lab
		weights[i] = float64(counts[uk])
	}

	// #nosec G404 -- deterministic fixed-seed PCG for reproducible OKLab quantization.
	rng := rand.New(rand.NewPCG(swapKMeansSeed, swapKMeansSeed))
	centroids := initKMeansPlusPlus(labs, k, rng)

	for range swapKMeansMaxIters {
		sums := make([]OKLab, k)
		wSums := make([]float64, k)
		for i, px := range labs {
			best := nearestCentroid(px, centroids)
			w := weights[i]
			sums[best].L += px.L * w
			sums[best].A += px.A * w
			sums[best].B += px.B * w
			wSums[best] += w
		}
		maxShift := 0.0
		for i := range centroids {
			if wSums[i] <= 0 {
				continue
			}
			inv := 1.0 / wSums[i]
			next := OKLab{L: sums[i].L * inv, A: sums[i].A * inv, B: sums[i].B * inv}
			if d := OKLabDistance(centroids[i], next); d > maxShift {
				maxShift = d
			}
			centroids[i] = next
		}
		if maxShift < 1e-4 {
			break
		}
	}

	seen := make(map[rgbKey]bool, k)
	out := make([]indexedColor, 0, k)
	for _, c := range centroids {
		rgb := OKLCHToSRGB(OKLabToOKLCH(c))
		key := rgbKey{r: clampByte(rgb.R), g: clampByte(rgb.G), b: clampByte(rgb.B)}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, makeIndexedColor(key))
	}
	return out
}

func buildIndexedSprite(
	srcImg image.Image,
	basePalette []indexedColor,
	exactMap map[rgbKey]int,
	alphaCutoff uint8,
) (*image.NRGBA, []int) {
	b := srcImg.Bounds()
	w, h := b.Dx(), b.Dy()
	indexed := image.NewNRGBA(image.Rect(0, 0, w, h))
	grid := make([]int, w*h)
	cache := make(map[rgbKey]int, len(exactMap)*2)
	for k, idx := range exactMap {
		cache[k] = idx
	}

	for y := range h {
		for x := range w {
			c := color.NRGBAModel.Convert(srcImg.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if c.A < alphaCutoff {
				grid[y*w+x] = -1
				continue
			}
			key := rgbKey{r: c.R, g: c.G, b: c.B}
			idx, ok := cache[key]
			if !ok {
				idx = nearestIndexedColor(makeIndexedColor(key).lab, basePalette)
				cache[key] = idx
			}
			grid[y*w+x] = idx
			u := uint8(idx) //nolint:gosec // G115: idx < len(basePalette) <= 256
			indexed.SetNRGBA(x, y, color.NRGBA{R: u, G: u, B: u, A: c.A})
		}
	}
	return indexed, grid
}

func nearestIndexedColor(lab OKLab, pal []indexedColor) int {
	best := 0
	bestD := math.MaxFloat64
	for i, c := range pal {
		if d := OKLabDistance(lab, c.lab); d < bestD {
			bestD = d
			best = i
		}
	}
	return best
}
