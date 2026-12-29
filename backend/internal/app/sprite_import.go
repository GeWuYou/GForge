// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg" // support JPEG input decoding for sprite import
	_ "image/png"  // support PNG input decoding for sprite import
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func executeSpriteImport(wsRoot, mode string, in ImportSpriteInput) (*image.NRGBA, sprite.SheetMeta, error) {
	bleed := resolveBleedPx(in.BleedPx)
	switch mode {
	case SpriteImportSample:
		img, meta := sprite.SampleSpriteSheet()
		return img, meta, nil
	case SpriteImportRaw:
		return importRawSprite(wsRoot, in, bleed)
	case SpriteImportStatic:
		return importStaticSprite(wsRoot, in, bleed)
	case SpriteImportSheet:
		return importSpritesheet(wsRoot, in, bleed)
	case SpriteImportDoubleBgMatte:
		return importDoubleBgMatte(wsRoot, in, bleed)
	default:
		return nil, sprite.SheetMeta{}, domain.InvalidInputError("unsupported sprite import mode: "+mode, nil)
	}
}

func importRawSprite(wsRoot string, in ImportSpriteInput, bleed int) (*image.NRGBA, sprite.SheetMeta, error) {
	img, err := decodeImportImage(wsRoot, in.Path, in.DataBase64, "input")
	if err != nil {
		return nil, sprite.SheetMeta{}, err
	}
	rgba := sprite.ToNRGBA(img)
	if bleed > 0 {
		rgba = sprite.AlphaBleed(rgba, bleed)
	}
	cols := max(1, in.Cols)
	rows := max(1, in.Rows)
	w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
	cw := max(1, w/cols)
	ch := max(1, h/rows)
	anchor := strings.TrimSpace(in.AnchorMode)
	if anchor == "" {
		anchor = sprite.AnchorModeCenter
		if rows >= 2 {
			anchor = sprite.AnchorModeFoot
		}
	}
	return rgba, sprite.SheetMeta{
		Cols:           cols,
		Rows:           rows,
		CellWidth:      cw,
		CellHeight:     ch,
		BottomPadRatio: 0,
		AnchorXRatio:   0.5,
		AnchorMode:     anchor,
	}, nil
}

func importStaticSprite(wsRoot string, in ImportSpriteInput, bleed int) (*image.NRGBA, sprite.SheetMeta, error) {
	img, err := decodeImportImage(wsRoot, in.Path, in.DataBase64, "input")
	if err != nil {
		return nil, sprite.SheetMeta{}, err
	}
	opts := sprite.DefaultProcessSpriteOptions()
	if in.TargetHeight > 0 {
		opts.TargetHeight = in.TargetHeight
	}
	if in.Pad > 0 {
		opts.Pad = in.Pad
	}
	if in.KeyColor != "" {
		opts.KeyColor = in.KeyColor
	}
	if in.KeyLow > 0 {
		opts.KeyLow = in.KeyLow
	}
	if in.KeyHigh > 0 {
		opts.KeyHigh = in.KeyHigh
	}
	opts.BleedPx = bleed
	out, err := sprite.ProcessSprite(img, opts)
	if err != nil {
		return nil, sprite.SheetMeta{}, domain.InvalidInputError(err.Error(), nil)
	}
	return out, sprite.SheetMeta{
		Cols:           1,
		Rows:           1,
		CellWidth:      out.Bounds().Dx(),
		CellHeight:     out.Bounds().Dy(),
		BottomPadRatio: 0,
		AnchorXRatio:   0.5,
		AnchorMode:     firstNonEmpty(strings.TrimSpace(in.AnchorMode), sprite.AnchorModeCenter),
	}, nil
}

func importSpritesheet(wsRoot string, in ImportSpriteInput, bleed int) (*image.NRGBA, sprite.SheetMeta, error) {
	img, err := decodeImportImage(wsRoot, in.Path, in.DataBase64, "input")
	if err != nil {
		return nil, sprite.SheetMeta{}, err
	}
	opts := sprite.DefaultProcessSheetOptions()
	if in.TargetHeight > 0 {
		opts.TargetStandingHeight = in.TargetHeight
	}
	if in.Cols > 0 {
		opts.Cols = in.Cols
	}
	if in.Rows > 0 {
		opts.Rows = in.Rows
	}
	if in.AnchorMode != "" {
		opts.AnchorMode = in.AnchorMode
	}
	if in.KeyColor != "" {
		opts.KeyColor = in.KeyColor
	}
	if in.KeyLow > 0 {
		opts.KeyLow = in.KeyLow
	}
	if in.KeyHigh > 0 {
		opts.KeyHigh = in.KeyHigh
	}
	opts.BleedPx = bleed
	sheet, meta, err := sprite.ProcessSpritesheet(img, opts)
	if err != nil {
		return nil, sprite.SheetMeta{}, domain.InvalidInputError(err.Error(), nil)
	}
	return sheet, meta, nil
}

func importDoubleBgMatte(wsRoot string, in ImportSpriteInput, bleed int) (*image.NRGBA, sprite.SheetMeta, error) {
	blackImg, err := decodeImportImage(wsRoot, in.BlackPath, in.BlackBase64, "black")
	if err != nil {
		return nil, sprite.SheetMeta{}, err
	}
	whiteImg, err := decodeImportImage(wsRoot, in.WhitePath, in.WhiteBase64, "white")
	if err != nil {
		return nil, sprite.SheetMeta{}, err
	}
	opts := sprite.DefaultDoubleBgMatteOptions()
	if in.Tolerance > 0 {
		opts.Tolerance = in.Tolerance
	}
	if in.EdgeContrast > 0 {
		opts.EdgeContrast = in.EdgeContrast
	}
	opts.FrontierErodePasses = in.ErodePasses
	opts.BleedPx = bleed
	opts.CropTight = in.CropTight
	opts.Pad = in.Pad
	out, err := sprite.DoubleBackgroundMatte(blackImg, whiteImg, opts)
	if err != nil {
		return nil, sprite.SheetMeta{}, domain.InvalidInputError(err.Error(), nil)
	}
	return out, sprite.SheetMeta{
		Cols:           1,
		Rows:           1,
		CellWidth:      out.Bounds().Dx(),
		CellHeight:     out.Bounds().Dy(),
		BottomPadRatio: 0,
		AnchorXRatio:   0.5,
		AnchorMode:     firstNonEmpty(strings.TrimSpace(in.AnchorMode), sprite.AnchorModeCenter),
	}, nil
}

func decodeImportImage(wsRoot, rawPath, rawBase64, label string) (image.Image, error) {
	data, err := readImportBytes(wsRoot, rawPath, rawBase64, label)
	if err != nil {
		return nil, err
	}
	if _, _, err := domain.ValidateImageConfigBytes(data); err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("invalid %s image dimensions: %v", label, err), nil)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("decode %s image: %v", label, err), nil)
	}
	return img, nil
}

func readImportBytes(wsRoot, rawPath, rawBase64, label string) ([]byte, error) {
	if strings.TrimSpace(rawBase64) != "" {
		payload := rawBase64
		if comma := strings.Index(payload, ","); strings.HasPrefix(payload, "data:") && comma > 0 {
			payload = payload[comma+1:]
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(payload))
		if err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("invalid base64 %s image payload", label), nil)
		}
		if len(decoded) > workspace.MaxSpritePNGBytes {
			return nil, domain.InvalidInputError(fmt.Sprintf("%s image exceeds 16 MiB limit", label), nil)
		}
		return decoded, nil
	}
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return nil, domain.InvalidInputError(fmt.Sprintf("%s image requires path or base64 payload", label), nil)
	}
	resolved := trimmed
	if !filepath.IsAbs(resolved) {
		safe, err := workspace.ResolveSafePath(wsRoot, resolved)
		if err != nil {
			return nil, err
		}
		resolved = safe
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("read %s image %s: %v", label, rawPath, err), nil)
	}
	if info.Size() > workspace.MaxSpritePNGBytes {
		return nil, domain.InvalidInputError(fmt.Sprintf("%s image exceeds 16 MiB limit", label), nil)
	}
	data, err := os.ReadFile(resolved) //nolint:gosec // G304: explicit user/agent image input path
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("read %s image %s: %v", label, rawPath, err), nil)
	}
	return data, nil
}

func quickAuditSpriteFile(wsRoot, id string) (bool, *bool) {
	pngBytes, meta, _, err := workspace.LoadSprite(wsRoot, id)
	if err != nil {
		return false, nil
	}
	img, err := sprite.DecodePNG(pngBytes)
	if err != nil {
		return false, nil
	}
	layerRep, err := sprite.AuditLayerIntegrity(img, nil, sprite.DefaultLayerAuditOptions())
	if err != nil {
		return false, nil
	}
	var walkPassed *bool
	if rowIdx, ok := resolveWalkRow(meta, nil); ok {
		walkOpts := sprite.DefaultWalkGaitOptions()
		walkOpts.RowIndex = rowIdx
		wr := sprite.AuditWalkGait(img, meta, walkOpts)
		v := wr.Passed
		walkPassed = &v
	}
	return layerRep.Passed, walkPassed
}

func resolveWalkRow(meta sprite.SheetMeta, override *int) (int, bool) {
	if override != nil {
		if *override >= 0 && *override < meta.Rows {
			return *override, true
		}
		return 0, false
	}
	if meta.Animations != nil {
		if row, ok := meta.Animations["walk"]; ok && row >= 0 && row < meta.Rows {
			return row, true
		}
	}
	if meta.Rows >= 2 {
		return 1, true
	}
	return 0, false
}

func spriteAuditPassed(layer sprite.LayerAuditReport, walk *sprite.WalkGaitReport) bool {
	if !layer.Passed {
		return false
	}
	if walk != nil && !walk.Passed {
		return false
	}
	return true
}

func resolveImportMode(in ImportSpriteInput) string {
	m := strings.TrimSpace(in.Mode)
	if m != "" {
		return m
	}
	if strings.TrimSpace(in.BlackPath) != "" || strings.TrimSpace(in.BlackBase64) != "" {
		return SpriteImportDoubleBgMatte
	}
	if strings.TrimSpace(in.Path) != "" || strings.TrimSpace(in.DataBase64) != "" {
		return SpriteImportRaw
	}
	return SpriteImportSample
}

func resolveImportSpriteID(in ImportSpriteInput, mode string) string {
	if id := normalizeSpriteID(in.ID, ""); id != "" {
		return id
	}
	if p := firstNonEmpty(strings.TrimSpace(in.Path), strings.TrimSpace(in.BlackPath)); p != "" {
		base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		if id := normalizeSpriteID(base, ""); id != "" {
			return id
		}
	}
	if mode == SpriteImportSample {
		return "hero-sample"
	}
	return "imported-sprite"
}

func normalizeSpriteID(raw, fallback string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var sb strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			sb.WriteRune(r)
		} else if r == ' ' || r == '.' {
			sb.WriteRune('-')
		}
	}
	cleaned := strings.Trim(sb.String(), "-_")
	if len(cleaned) > 64 {
		cleaned = strings.Trim(cleaned[:64], "-_")
	}
	if cleaned == "" {
		return fallback
	}
	return cleaned
}

func resolveBleedPx(p *int) int {
	if p == nil {
		return 2
	}
	if *p < 0 {
		return 0
	}
	return *p
}
