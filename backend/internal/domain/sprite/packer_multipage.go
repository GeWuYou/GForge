// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Supported companion channel identifiers for multi-channel synced atlas packing.
const (
	ChannelNormal   = "normal"
	ChannelEmission = "emission"
	ChannelSpecular = "specular"
	ChannelMask     = "mask"
)

// PackedAtlasPage holds one page of a single- or multi-page packed atlas along with
// any synced companion channel sheets packed with identical UVs and extrusion.
type PackedAtlasPage struct {
	Page       int                     `json:"page"`
	Width      int                     `json:"width"`
	Height     int                     `json:"height"`
	Efficiency float64                 `json:"efficiency"`
	SHA256     string                  `json:"sha256"`
	Filename   string                  `json:"filename"`
	Image      *image.NRGBA            `json:"-"`
	PNGBytes   []byte                  `json:"-"`
	Channels   map[string]*image.NRGBA `json:"-"`
	ChannelPNG map[string][]byte       `json:"-"`
	ChannelSHA map[string]string       `json:"channelSha256,omitempty"`
}

// NormalizeAtlasChannel canonicalizes a companion channel name (normal|emission|specular|mask).
func NormalizeAtlasChannel(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ChannelNormal, "n", "norm", "normal_map":
		return ChannelNormal, nil
	case ChannelEmission, "e", "emissive", "emit":
		return ChannelEmission, nil
	case ChannelSpecular, "s", "spec":
		return ChannelSpecular, nil
	case ChannelMask, "m", "roughness_mask", "orm":
		return ChannelMask, nil
	default:
		return "", domain.InvalidInputError(
			fmt.Sprintf("unsupported atlas channel %q (expected: normal|emission|specular|mask)", raw), nil)
	}
}

func normalizeAtlasChannels(requested []string, frames []PackInputFrame) ([]string, error) {
	seen := make(map[string]bool)
	for _, raw := range requested {
		ch, err := NormalizeAtlasChannel(raw)
		if err != nil {
			return nil, err
		}
		seen[ch] = true
	}
	for _, f := range frames {
		for raw := range f.Channels {
			ch, err := NormalizeAtlasChannel(raw)
			if err != nil {
				return nil, err
			}
			seen[ch] = true
		}
	}
	if len(seen) == 0 {
		return nil, nil
	}
	order := []string{ChannelNormal, ChannelEmission, ChannelSpecular, ChannelMask}
	out := make([]string, 0, len(seen))
	for _, ch := range order {
		if seen[ch] {
			out = append(out, ch)
		}
	}
	return out, nil
}

type pageAssignment struct {
	items      []packItem
	width      int
	height     int
	placements []image.Point
}

func packAtlasPages(items []packItem, opts PackAtlasOptions) ([]pageAssignment, error) {
	maxPages := opts.MaxPages
	if maxPages <= 0 {
		maxPages = 1
	}
	if maxPages == 1 {
		w, h, pts, err := chooseAtlasPlacement(items, opts)
		if err != nil {
			return nil, err
		}
		return []pageAssignment{{items: items, width: w, height: h, placements: pts}}, nil
	}

	remaining := append([]packItem(nil), items...)
	var pages []pageAssignment
	for len(remaining) > 0 {
		if len(pages) >= maxPages {
			return nil, domain.InvalidInputError(
				fmt.Sprintf("frames exceed maxPages=%d limit within %dx%d pages (%d frame(s) unplaced)",
					maxPages, opts.MaxWidth, opts.MaxHeight, len(remaining)), nil)
		}
		placed, pts, unplaced := greedyPackPageBSSF(remaining, opts.MaxWidth, opts.MaxHeight, opts.PaddingPx)
		if len(placed) == 0 {
			return nil, domain.InvalidInputError(
				fmt.Sprintf("frame %q cannot fit inside %dx%d atlas page", remaining[0].name, opts.MaxWidth, opts.MaxHeight), nil)
		}
		// Tighten dimensions for the placed subset so trailing pages don't waste VRAM.
		w, h, tightPts, err := chooseAtlasPlacement(placed, opts)
		if err != nil {
			w, h, tightPts = opts.MaxWidth, opts.MaxHeight, pts
			if !opts.PowerOfTwo {
				w, h = measureUsedExtent(placed, pts, opts.ExtrudePx)
			}
		}
		pages = append(pages, pageAssignment{
			items:      placed,
			width:      w,
			height:     h,
			placements: tightPts,
		})
		remaining = unplaced
	}
	return pages, nil
}

func greedyPackPageBSSF(items []packItem, binW, binH, pad int) ([]packItem, []image.Point, []packItem) {
	freeRects := []image.Rectangle{image.Rect(0, 0, binW+pad, binH+pad)}
	var placed []packItem
	var placements []image.Point
	var unplaced []packItem

	for _, it := range items {
		bestIdx := -1
		bestShort := int(^uint(0) >> 1)
		bestLong := int(^uint(0) >> 1)
		var bestPt image.Point

		for idx, r := range freeRects {
			if r.Dx() < it.slotW || r.Dy() < it.slotH {
				continue
			}
			leftoverH := r.Dx() - it.slotW
			leftoverV := r.Dy() - it.slotH
			shortSide := min(leftoverH, leftoverV)
			longSide := max(leftoverH, leftoverV)
			if isBetterBSSF(shortSide, longSide, r.Min, bestIdx, bestShort, bestLong, bestPt) {
				bestIdx = idx
				bestShort = shortSide
				bestLong = longSide
				bestPt = r.Min
			}
		}
		if bestIdx < 0 {
			unplaced = append(unplaced, it)
			continue
		}
		placed = append(placed, it)
		placements = append(placements, bestPt)
		used := image.Rect(bestPt.X, bestPt.Y, bestPt.X+it.slotW, bestPt.Y+it.slotH)
		freeRects = splitAndPruneFreeRects(freeRects, used)
	}
	return placed, placements, unplaced
}

// AtlasPageFilename returns the canonical albedo filename for pageIdx out of totalPages.
// Single-page atlases preserve the legacy "<atlasID>_atlas.png" filename.
func AtlasPageFilename(atlasID string, pageIdx, totalPages int) string {
	if totalPages <= 1 {
		return atlasID + "_atlas.png"
	}
	return fmt.Sprintf("%s_atlas_p%d.png", atlasID, pageIdx)
}

// AtlasChannelPageFilename returns the canonical companion channel filename for a page.
func AtlasChannelPageFilename(atlasID string, pageIdx, totalPages int, channel string) string {
	if totalPages <= 1 {
		return fmt.Sprintf("%s_atlas_%s.png", atlasID, channel)
	}
	return fmt.Sprintf("%s_atlas_p%d_%s.png", atlasID, pageIdx, channel)
}

func buildPackedAtlasPages(
	atlasID string,
	assignments []pageAssignment,
	totalFrames int,
	channels []string,
	opts PackAtlasOptions,
) ([]PackedAtlasPage, []PackedFrame, float64, error) {
	pages := make([]PackedAtlasPage, 0, len(assignments))
	outFrames := make([]PackedFrame, totalFrames)
	totalUsedArea := 0
	totalCanvasArea := 0
	totalPages := len(assignments)

	for pageIdx, pa := range assignments {
		canvas := renderPackedAtlasImage(pa.width, pa.height, pa.items, pa.placements, opts.ExtrudePx)
		pngBytes, err := EncodePNG(canvas)
		if err != nil {
			return nil, nil, 0, err
		}
		sum := sha256.Sum256(pngBytes)

		pageUsedArea := 0
		for i, it := range pa.items {
			pt := pa.placements[i]
			pf := PackedFrame{
				Name:     it.name,
				Anim:     it.anim,
				FPS:      it.fps,
				PivotX:   it.pivotX,
				PivotY:   it.pivotY,
				HasPivot: it.hasPivot,
				Page:     pageIdx,
				X:        pt.X + opts.ExtrudePx,
				Y:        pt.Y + opts.ExtrudePx,
				W:        it.crop.Dx(),
				H:        it.crop.Dy(),
				Trimmed:  it.trimmed,
				SourceX:  it.crop.Min.X,
				SourceY:  it.crop.Min.Y,
				SourceW:  it.srcW,
				SourceH:  it.srcH,
			}
			outFrames[it.origIdx] = pf
			pageUsedArea += pf.W * pf.H
		}
		totalUsedArea += pageUsedArea
		totalCanvasArea += pa.width * pa.height

		pageEff := 0.0
		if pa.width*pa.height > 0 {
			pageEff = roundTo(float64(pageUsedArea)/float64(pa.width*pa.height), 4)
		}

		page := PackedAtlasPage{
			Page:       pageIdx,
			Width:      pa.width,
			Height:     pa.height,
			Efficiency: pageEff,
			SHA256:     hex.EncodeToString(sum[:]),
			Filename:   AtlasPageFilename(atlasID, pageIdx, totalPages),
			Image:      canvas,
			PNGBytes:   pngBytes,
		}
		if len(channels) > 0 {
			page.Channels = make(map[string]*image.NRGBA, len(channels))
			page.ChannelPNG = make(map[string][]byte, len(channels))
			page.ChannelSHA = make(map[string]string, len(channels))
			for _, ch := range channels {
				chCanvas := renderCompanionChannelImage(pa.width, pa.height, pa.items, pa.placements, opts.ExtrudePx, ch)
				chBytes, encErr := EncodePNG(chCanvas)
				if encErr != nil {
					return nil, nil, 0, encErr
				}
				chSum := sha256.Sum256(chBytes)
				page.Channels[ch] = chCanvas
				page.ChannelPNG[ch] = chBytes
				page.ChannelSHA[ch] = hex.EncodeToString(chSum[:])
			}
		}
		pages = append(pages, page)
	}

	overallEff := 0.0
	if totalCanvasArea > 0 {
		overallEff = roundTo(float64(totalUsedArea)/float64(totalCanvasArea), 4)
	}
	return pages, outFrames, overallEff, nil
}

func renderCompanionChannelImage(width, height int, items []packItem, placements []image.Point, extrudePx int, channel string) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	if channel == ChannelNormal {
		// Initialize empty background of normal atlas with flat tangent normal (0.5, 0.5, 1.0, 0).
		fillNRGBA(canvas, color.NRGBA{R: 128, G: 128, B: 255, A: 0})
	}
	for i, it := range items {
		src := it.channels[channel]
		if src == nil {
			src = synthesizeFallbackChannel(it.img, channel)
		}
		blitAndExtrudeFrame(canvas, src, it.crop, placements[i].X+extrudePx, placements[i].Y+extrudePx, extrudePx)
	}
	return canvas
}

func synthesizeFallbackChannel(albedo *image.NRGBA, channel string) *image.NRGBA {
	b := albedo.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if channel != ChannelNormal {
		return out
	}
	for y := range h {
		sRow := y * albedo.Stride
		dRow := y * out.Stride
		for x := range w {
			a := albedo.Pix[sRow+x*4+3]
			off := dRow + x*4
			out.Pix[off] = 128
			out.Pix[off+1] = 128
			out.Pix[off+2] = 255
			out.Pix[off+3] = a
		}
	}
	return out
}

func fillNRGBA(dst *image.NRGBA, c color.NRGBA) {
	for i := 0; i < len(dst.Pix); i += 4 {
		dst.Pix[i] = c.R
		dst.Pix[i+1] = c.G
		dst.Pix[i+2] = c.B
		dst.Pix[i+3] = c.A
	}
}

func normalizedFrameChannels(frame PackInputFrame, expectedW, expectedH int) (map[string]*image.NRGBA, error) {
	if len(frame.Channels) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(frame.Channels))
	for k := range frame.Channels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]*image.NRGBA, len(frame.Channels))
	for _, raw := range keys {
		img := frame.Channels[raw]
		if img == nil {
			continue
		}
		ch, err := NormalizeAtlasChannel(raw)
		if err != nil {
			return nil, err
		}
		norm := ToNRGBA(img)
		if norm.Bounds().Dx() != expectedW || norm.Bounds().Dy() != expectedH {
			return nil, domain.InvalidInputError(
				fmt.Sprintf("frame %q channel %q dimensions %dx%d do not match albedo %dx%d",
					frame.Name, ch, norm.Bounds().Dx(), norm.Bounds().Dy(), expectedW, expectedH), nil)
		}
		out[ch] = norm
	}
	return out, nil
}
