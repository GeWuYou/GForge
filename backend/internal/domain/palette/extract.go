// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // Register JPEG decoder for pure-Go image extraction.
	_ "image/png"  // Register PNG decoder for pure-Go image extraction.
	"math"
	"math/rand/v2"
	"slices"
	"sort"

	_ "golang.org/x/image/webp" // Register WebP decoder for pure-Go image extraction.

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	extractMaxDimension = 256
	extractKMeansSeed   = uint64(42)
	extractMaxIters     = 25
)

// ExtractFromImageBytes decodes PNG/JPEG/WebP image bytes, deterministically downscales
// to <= 256px, runs fixed-seed OKLab K-Means++, classifies the luminance key profile,
// and returns extracted clusters along with a PAL001-PAL004-aware BiomeSpec suggestion.
func ExtractFromImageBytes(
	biomeID, biomeName, source string,
	data []byte,
	clusterCount int,
) (ExtractedImageResult, BiomeSpec, error) {
	if len(data) == 0 {
		return ExtractedImageResult{}, BiomeSpec{}, domain.InvalidInputError("image data is empty", nil)
	}
	if biomeID == "" {
		biomeID = "biome"
	}
	if biomeName == "" {
		biomeName = biomeID
	}
	k := clampClusterCount(clusterCount)

	pixels, err := decodePixelsOKLab(data)
	if err != nil {
		return ExtractedImageResult{}, BiomeSpec{}, err
	}
	if len(pixels) == 0 {
		return ExtractedImageResult{}, BiomeSpec{}, domain.InvalidInputError("image contains no opaque pixels", nil)
	}

	p10, p50, p90 := computeLightnessPercentiles(pixels)
	keyProfile := classifyKeyProfile(p50)
	clusters := clusterOKLabPixels(pixels, min(k, len(pixels)))
	assigned := assignClusterRoles(clusters)
	biome := buildSuggestedBiome(biomeID, biomeName, source, keyProfile, p50, assigned)

	res := ExtractedImageResult{
		BiomeID:    biomeID,
		Source:     source,
		KeyProfile: keyProfile,
		P10L:       roundTo(p10, 4),
		P50L:       roundTo(p50, 4),
		P90L:       roundTo(p90, 4),
		Clusters:   assigned,
	}
	return res, biome, nil
}

func clampClusterCount(k int) int {
	if k <= 0 {
		return 8
	}
	if k < 4 {
		return 4
	}
	if k > 16 {
		return 16
	}
	return k
}

func decodePixelsOKLab(data []byte) ([]OKLab, error) {
	if _, _, err := domain.ValidateImageConfigBytes(data); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("decode image failed: %v", err), nil)
	}
	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, domain.InvalidInputError("image has empty dimensions", nil)
	}

	step := 1
	maxSide := max(w, h)
	if maxSide > extractMaxDimension {
		step = int(math.Ceil(float64(maxSide) / float64(extractMaxDimension)))
	}

	pixels := make([]OKLab, 0, ((w+step-1)/step)*((h+step-1)/step))
	for y := bounds.Min.Y; y < bounds.Max.Y; y += step {
		for x := bounds.Min.X; x < bounds.Max.X; x += step {
			r, g, b, a := img.At(x, y).RGBA()
			if a < 0x8000 {
				continue
			}
			rgb := RGB{
				R: float64(r) / 65535.0,
				G: float64(g) / 65535.0,
				B: float64(b) / 65535.0,
			}
			pixels = append(pixels, LinearSRGBToOKLab(toLinear(rgb)))
		}
	}
	return pixels, nil
}

func computeLightnessPercentiles(pixels []OKLab) (p10, p50, p90 float64) {
	ls := make([]float64, len(pixels))
	for i, px := range pixels {
		ls[i] = px.L
	}
	slices.Sort(ls)
	return percentile(ls, 0.10), percentile(ls, 0.50), percentile(ls, 0.90)
}

func percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Round(q * float64(len(sorted)-1)))
	idx = max(0, min(len(sorted)-1, idx))
	return sorted[idx]
}

func classifyKeyProfile(p50 float64) string {
	if p50 >= 0.62 {
		return StyleHighKeyStylized
	}
	if p50 <= 0.38 {
		return StyleLowKeyAtmospheric
	}
	return StyleBalancedStylized
}

func clusterOKLabPixels(pixels []OKLab, k int) []ColorCluster {
	// #nosec G404 -- deterministic fixed-seed PCG for reproducible K-Means++ clustering.
	rng := rand.New(rand.NewPCG(extractKMeansSeed, extractKMeansSeed))
	centroids := initKMeansPlusPlus(pixels, k, rng)
	assignments := make([]int, len(pixels))

	for range extractMaxIters {
		sums := make([]OKLab, k)
		counts := make([]int, k)
		for i, px := range pixels {
			best := nearestCentroid(px, centroids)
			assignments[i] = best
			sums[best].L += px.L
			sums[best].A += px.A
			sums[best].B += px.B
			counts[best]++
		}
		maxShift := updateCentroids(centroids, sums, counts)
		if maxShift < 1e-4 {
			break
		}
	}

	counts := make([]int, k)
	for _, idx := range assignments {
		counts[idx]++
	}
	return buildClusters(centroids, counts, len(pixels))
}

func initKMeansPlusPlus(pixels []OKLab, k int, rng *rand.Rand) []OKLab {
	centroids := make([]OKLab, 0, k)
	centroids = append(centroids, pixels[rng.IntN(len(pixels))])
	dists := make([]float64, len(pixels))

	for len(centroids) < k {
		total := 0.0
		for i, px := range pixels {
			minD2 := math.MaxFloat64
			for _, c := range centroids {
				d := OKLabDistance(px, c)
				if d*d < minD2 {
					minD2 = d * d
				}
			}
			dists[i] = minD2
			total += minD2
		}
		if total <= 1e-12 {
			centroids = append(centroids, pixels[len(centroids)%len(pixels)])
			continue
		}
		target := rng.Float64() * total
		acc := 0.0
		picked := len(pixels) - 1
		for i, d2 := range dists {
			acc += d2
			if acc >= target {
				picked = i
				break
			}
		}
		centroids = append(centroids, pixels[picked])
	}
	return centroids
}

func nearestCentroid(px OKLab, centroids []OKLab) int {
	best := 0
	bestD := math.MaxFloat64
	for i, c := range centroids {
		d := OKLabDistance(px, c)
		if d < bestD {
			bestD = d
			best = i
		}
	}
	return best
}

func updateCentroids(centroids, sums []OKLab, counts []int) float64 {
	maxShift := 0.0
	for i := range centroids {
		if counts[i] == 0 {
			continue
		}
		inv := 1.0 / float64(counts[i])
		next := OKLab{L: sums[i].L * inv, A: sums[i].A * inv, B: sums[i].B * inv}
		shift := OKLabDistance(centroids[i], next)
		if shift > maxShift {
			maxShift = shift
		}
		centroids[i] = next
	}
	return maxShift
}

func buildClusters(centroids []OKLab, counts []int, total int) []ColorCluster {
	out := make([]ColorCluster, 0, len(centroids))
	invTotal := 1.0 / float64(total)
	for i, c := range centroids {
		if counts[i] == 0 {
			continue
		}
		lch := OKLabToOKLCH(c)
		rgb := OKLCHToSRGB(lch)
		actual := RGBToOKLCH(rgb)
		out = append(out, ColorCluster{
			Hex:   FormatHex(rgb),
			L:     roundTo(actual.L, 4),
			C:     roundTo(actual.C, 4),
			H:     roundTo(actual.H, 2),
			Ratio: roundTo(float64(counts[i])*invTotal, 4),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Ratio != out[j].Ratio {
			return out[i].Ratio > out[j].Ratio
		}
		if out[i].L != out[j].L {
			return out[i].L > out[j].L
		}
		return out[i].H < out[j].H
	})
	return out
}

func assignClusterRoles(clusters []ColorCluster) []ColorCluster {
	out := make([]ColorCluster, len(clusters))
	copy(out, clusters)
	for i := range out {
		c := out[i]
		switch {
		case i == 0:
			out[i].SuggestedRole = RoleGround
		case c.C <= 0.05 && c.L >= 0.85:
			out[i].SuggestedRole = RoleUISurface
		case c.C <= 0.05 && c.L <= 0.25:
			out[i].SuggestedRole = RoleUIText
		case c.C >= 0.14 && (c.H <= 55 || c.H >= 330):
			out[i].SuggestedRole = RoleHazard
		case c.C >= 0.12 && c.H >= 175 && c.H <= 275:
			out[i].SuggestedRole = RoleInteractive
		case c.H >= 80 && c.H <= 170 && c.C >= 0.05:
			out[i].SuggestedRole = RoleFoliage
		default:
			out[i].SuggestedRole = RoleStructural
		}
	}
	return out
}

func buildSuggestedBiome(
	id, name, source, keyProfile string,
	p50 float64,
	clusters []ColorCluster,
) BiomeSpec {
	maxGroundC := 0.14
	if keyProfile == StyleHighKeyStylized {
		maxGroundC = 0.18
	}

	ground := pickRoleAnchor(clusters, RoleGround, OklchAnchor{L: clampRange(p50, 0.30, 0.82), C: 0.07, H: 120, RampStops: 5})
	ground.C = math.Min(ground.C, maxGroundC-0.02)

	foliage := pickRoleAnchor(clusters, RoleFoliage, OklchAnchor{L: clampRange(ground.L-0.06, 0.28, 0.78), C: 0.10, H: 142, RampStops: 5})
	structural := pickRoleAnchor(clusters, RoleStructural, OklchAnchor{L: clampRange(ground.L-0.12, 0.32, 0.72), C: 0.04, H: 230, RampStops: 5})

	// Pick figure accents separated from ground/foliage lightness and CVD-safe against each other.
	interactiveL, hazardL := pickSeparatedAccentLightness(ground.L, foliage.L)
	interactive := pickRoleAnchor(clusters, RoleInteractive, OklchAnchor{L: interactiveL, C: 0.19, H: 245, RampStops: 5})
	interactive.L = interactiveL
	interactive.C = clampRange(math.Max(interactive.C, 0.16), 0.14, 0.24)
	interactive.H = clampHueRange(interactive.H, 195, 265, 245)

	hazard := pickRoleAnchor(clusters, RoleHazard, OklchAnchor{L: hazardL, C: 0.21, H: 28, RampStops: 5})
	hazard.L = hazardL
	hazard.C = clampRange(math.Max(hazard.C, 0.18), 0.16, 0.25)
	hazard.H = clampHueRange(hazard.H, 15, 50, 28)

	uiSurface, uiText := buildUIPair(p50, ground.H)

	refs := []string(nil)
	if source != "" {
		refs = []string{source}
	}

	return BiomeSpec{
		ID:              id,
		Name:            name,
		ReferenceImages: refs,
		Anchors: BiomeAnchors{
			Ground:      roundAnchor(ground),
			Foliage:     roundAnchor(foliage),
			Structural:  roundAnchor(structural),
			Interactive: roundAnchor(interactive),
			Hazard:      roundAnchor(hazard),
			UISurface:   roundAnchor(uiSurface),
			UIText:      roundAnchor(uiText),
		},
		Atmosphere: buildSuggestedAtmosphere(ground, interactive),
		Lut: BiomeLutConfig{
			Size:               32,
			Contrast:           1.04,
			Saturation:         1.05,
			ShadowCoolShift:    0.12,
			HighlightWarmShift: 0.10,
		},
	}
}

func pickRoleAnchor(clusters []ColorCluster, role string, fallback OklchAnchor) OklchAnchor {
	for _, c := range clusters {
		if c.SuggestedRole == role {
			return OklchAnchor{L: c.L, C: c.C, H: c.H, RampStops: fallback.RampStops}
		}
	}
	return fallback
}

func pickSeparatedAccentLightness(groundL, foliageL float64) (interactiveL, hazardL float64) {
	avgBg := 0.5 * (groundL + foliageL)
	if avgBg >= 0.55 {
		hi := math.Min(groundL, foliageL)
		base := clampRange(hi-0.24, 0.28, 0.50)
		return base, clampRange(base-0.06, 0.24, 0.44)
	}
	lo := math.Max(groundL, foliageL)
	base := clampRange(lo+0.30, 0.68, 0.86)
	return base, clampRange(base-0.12, 0.58, 0.76)
}

func clampHueRange(h, lo, hi, fallback float64) float64 {
	if h >= lo && h <= hi {
		return h
	}
	return fallback
}

func buildUIPair(p50, groundHue float64) (surface, text OklchAnchor) {
	if p50 >= 0.45 {
		return OklchAnchor{L: 0.96, C: 0.02, H: normalizeHue(groundHue), RampStops: 3},
			OklchAnchor{L: 0.20, C: 0.03, H: 255, RampStops: 3}
	}
	return OklchAnchor{L: 0.19, C: 0.02, H: 265, RampStops: 3},
		OklchAnchor{L: 0.95, C: 0.02, H: 85, RampStops: 3}
}

func buildSuggestedAtmosphere(ground, interactive OklchAnchor) BiomeAtmosphere {
	keyHex := FormatHex(OKLCHToSRGB(OKLCH{L: 0.96, C: 0.04, H: 85}))
	shadowHex := FormatHex(OKLCHToSRGB(OKLCH{L: clampRange(ground.L*0.45, 0.18, 0.42), C: 0.06, H: 255}))
	fogHex := FormatHex(OKLCHToSRGB(OKLCH{L: clampRange(ground.L+0.08, 0.30, 0.92), C: math.Min(ground.C*0.6, 0.05), H: ground.H}))
	rimHex := FormatHex(OKLCHToSRGB(OKLCH{L: 0.84, C: 0.11, H: interactive.H}))
	return BiomeAtmosphere{
		KeyLight:      keyHex,
		ShadowTint:    shadowHex,
		FogColor:      fogHex,
		RimColor:      rimHex,
		BiomeStrength: 0.32,
	}
}

func roundAnchor(a OklchAnchor) OklchAnchor {
	return OklchAnchor{
		L:         roundTo(clamp01(a.L), 4),
		C:         roundTo(clampRange(a.C, 0, 0.4), 4),
		H:         roundTo(normalizeHue(a.H), 2),
		RampStops: normalizeRampStops(a.RampStops),
	}
}
