// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	aseHeaderSize    = 128
	aseFrameHdrSize  = 16
	aseChunkHdrSize  = 6
	aseFileMagic     = 0xA5E0
	aseFrameMagic    = 0xF1FA
	aseChunkOldPal   = 0x0004
	aseChunkLayer    = 0x2004
	aseChunkCel      = 0x2005
	aseChunkTags     = 0x2018
	aseChunkPalette  = 0x2019
	aseChunkSlice    = 0x2022
	aseMaxDim        = 8192
	aseMaxPixels     = 33554432 // 32M pixels cap
	aseMaxFrames     = 4096
	aseMaxInputBytes = 32 << 20
)

// AsepriteLayer describes one layer parsed from chunk 0x2004.
type AsepriteLayer struct {
	Index      int    `json:"index"`
	Name       string `json:"name"`
	Flags      uint16 `json:"flags"`
	LayerType  uint16 `json:"layerType"` // 0=normal, 1=group, 2=tilemap
	ChildLevel uint16 `json:"childLevel"`
	BlendMode  uint16 `json:"blendMode"`
	Opacity    uint8  `json:"opacity"`
	Visible    bool   `json:"visible"`
}

// AsepriteCel describes one cel parsed from chunk 0x2005.
type AsepriteCel struct {
	LayerIndex int
	X          int
	Y          int
	Opacity    uint8
	CelType    uint16 // 0=raw, 1=linked, 2=compressed
	ZIndex     int16
	LinkedTo   int
	Width      int
	Height     int
	RawPixels  []byte
}

// AsepriteTag describes one animation frame tag parsed from chunk 0x2018.
type AsepriteTag struct {
	Name      string `json:"name"`
	From      int    `json:"from"`
	To        int    `json:"to"`
	Direction string `json:"direction"`
	Repeat    int    `json:"repeat,omitempty"`
}

// AsepriteSliceKey describes one frame key inside an Aseprite slice chunk 0x2022.
type AsepriteSliceKey struct {
	Frame    int  `json:"frame"`
	X        int  `json:"x"`
	Y        int  `json:"y"`
	W        int  `json:"w"`
	H        int  `json:"h"`
	HasPivot bool `json:"hasPivot,omitempty"`
	PivotX   int  `json:"pivotX,omitempty"`
	PivotY   int  `json:"pivotY,omitempty"`
}

// AsepriteSlice describes one named slice parsed from chunk 0x2022.
type AsepriteSlice struct {
	Name string             `json:"name"`
	Keys []AsepriteSliceKey `json:"keys"`
}

// AsepriteFrame holds one parsed frame's duration, raw cels, and composited RGBA image.
type AsepriteFrame struct {
	Index      int           `json:"index"`
	DurationMs int           `json:"durationMs"`
	Cels       []AsepriteCel `json:"-"`
	Image      *image.NRGBA  `json:"-"`
}

// AsepriteFile represents a parsed .aseprite / .ase binary sprite document.
type AsepriteFile struct {
	Width            int             `json:"width"`
	Height           int             `json:"height"`
	ColorDepth       uint16          `json:"colorDepth"`
	TransparentIndex uint8           `json:"transparentIndex"`
	Layers           []AsepriteLayer `json:"layers"`
	Tags             []AsepriteTag   `json:"tags,omitempty"`
	Slices           []AsepriteSlice `json:"slices,omitempty"`
	Palette          []color.NRGBA   `json:"-"`
	Frames           []AsepriteFrame `json:"frames"`
}

// ParseAseprite parses a raw .aseprite or .ase binary file in pure Go without external CLIs,
// decoding headers, frames, layers (0x2004), raw/linked/zlib cels (0x2005), tags (0x2018),
// palettes (0x2019 / 0x0004), slices (0x2022), and compositing visible layers into RGBA frames.
func ParseAseprite(raw []byte) (AsepriteFile, error) {
	if len(raw) < aseHeaderSize {
		return AsepriteFile{}, domain.InvalidInputError("aseprite file too short for 128-byte header", nil)
	}
	if len(raw) > aseMaxInputBytes {
		return AsepriteFile{}, domain.InvalidInputError("aseprite file exceeds 32 MiB limit", nil)
	}
	magic := binary.LittleEndian.Uint16(raw[4:6])
	if magic != aseFileMagic {
		return AsepriteFile{}, domain.InvalidInputError(
			fmt.Sprintf("invalid aseprite magic 0x%04X (expected 0x%04X)", magic, aseFileMagic), nil)
	}
	numFrames := int(binary.LittleEndian.Uint16(raw[6:8]))
	width := int(binary.LittleEndian.Uint16(raw[8:10]))
	height := int(binary.LittleEndian.Uint16(raw[10:12]))
	depth := binary.LittleEndian.Uint16(raw[12:14])
	defaultSpeed := int(binary.LittleEndian.Uint16(raw[18:20]))
	transIdx := raw[28]

	if err := validateAseHeader(numFrames, width, height, depth); err != nil {
		return AsepriteFile{}, err
	}

	doc := AsepriteFile{
		Width:            width,
		Height:           height,
		ColorDepth:       depth,
		TransparentIndex: transIdx,
		Frames:           make([]AsepriteFrame, 0, numFrames),
	}

	off := aseHeaderSize
	for fi := range numFrames {
		frame, nextOff, err := parseAseFrame(&doc, raw, off, fi, defaultSpeed)
		if err != nil {
			return AsepriteFile{}, err
		}
		doc.Frames = append(doc.Frames, frame)
		off = nextOff
	}

	resolveLayerGroupVisibility(&doc)
	if err := compositeAseFrames(&doc); err != nil {
		return AsepriteFile{}, err
	}
	return doc, nil
}

func parseAseFrame(doc *AsepriteFile, raw []byte, off, fi, defaultSpeed int) (AsepriteFrame, int, error) {
	if off+aseFrameHdrSize > len(raw) {
		return AsepriteFrame{}, 0, domain.InvalidInputError(fmt.Sprintf("truncated aseprite frame %d header", fi), nil)
	}
	frameBytes := int(binary.LittleEndian.Uint32(raw[off : off+4]))
	fMagic := binary.LittleEndian.Uint16(raw[off+4 : off+6])
	if fMagic != aseFrameMagic {
		return AsepriteFrame{}, 0, domain.InvalidInputError(
			fmt.Sprintf("invalid aseprite frame %d magic 0x%04X", fi, fMagic), nil)
	}
	oldChunks := int(binary.LittleEndian.Uint16(raw[off+6 : off+8]))
	durMs := int(binary.LittleEndian.Uint16(raw[off+8 : off+10]))
	newChunks := int(binary.LittleEndian.Uint32(raw[off+12 : off+16]))
	if durMs <= 0 {
		durMs = max(1, defaultSpeed)
	}
	chunkCount := newChunks
	if chunkCount == 0 {
		chunkCount = oldChunks
	}
	frameEnd := off + frameBytes
	if frameBytes < aseFrameHdrSize || frameEnd > len(raw) {
		return AsepriteFrame{}, 0, domain.InvalidInputError(fmt.Sprintf("invalid aseprite frame %d size %d", fi, frameBytes), nil)
	}

	frame := AsepriteFrame{Index: fi, DurationMs: durMs}
	cOff := off + aseFrameHdrSize
	for ci := range chunkCount {
		if cOff+aseChunkHdrSize > frameEnd {
			return AsepriteFrame{}, 0, domain.InvalidInputError(fmt.Sprintf("truncated aseprite chunk %d in frame %d", ci, fi), nil)
		}
		cSize := int(binary.LittleEndian.Uint32(raw[cOff : cOff+4]))
		cType := binary.LittleEndian.Uint16(raw[cOff+4 : cOff+6])
		if cSize < aseChunkHdrSize || cOff+cSize > frameEnd {
			return AsepriteFrame{}, 0, domain.InvalidInputError(fmt.Sprintf("invalid aseprite chunk %d size %d in frame %d", ci, cSize, fi), nil)
		}
		cData := raw[cOff+aseChunkHdrSize : cOff+cSize]
		if err := parseAseChunk(doc, &frame, cType, cData); err != nil {
			return AsepriteFrame{}, 0, err
		}
		cOff += cSize
	}
	return frame, frameEnd, nil
}

func validateAseHeader(numFrames, width, height int, depth uint16) error {
	if numFrames <= 0 || numFrames > aseMaxFrames {
		return domain.InvalidInputError(fmt.Sprintf("invalid aseprite frame count %d", numFrames), nil)
	}
	if width <= 0 || height <= 0 || width > aseMaxDim || height > aseMaxDim || width*height > aseMaxPixels {
		return domain.InvalidInputError(fmt.Sprintf("invalid aseprite dimensions %dx%d", width, height), nil)
	}
	if depth != 32 && depth != 16 && depth != 8 {
		return domain.InvalidInputError(fmt.Sprintf("unsupported aseprite color depth %d (expected 32, 16, or 8)", depth), nil)
	}
	return nil
}

func parseAseChunk(doc *AsepriteFile, frame *AsepriteFrame, cType uint16, data []byte) error {
	switch cType {
	case aseChunkLayer:
		layer, err := parseAseLayerChunk(len(doc.Layers), data)
		if err != nil {
			return err
		}
		doc.Layers = append(doc.Layers, layer)
	case aseChunkCel:
		cel, err := parseAseCelChunk(data, doc.ColorDepth)
		if err != nil {
			return err
		}
		frame.Cels = append(frame.Cels, cel)
	case aseChunkTags:
		tags, err := parseAseTagsChunk(data)
		if err != nil {
			return err
		}
		doc.Tags = append(doc.Tags, tags...)
	case aseChunkPalette:
		parseAsePaletteChunk(doc, data)
	case aseChunkOldPal:
		if len(doc.Palette) == 0 {
			parseAseOldPaletteChunk(doc, data)
		}
	case aseChunkSlice:
		if sl, err := parseAseSliceChunk(data); err == nil {
			doc.Slices = append(doc.Slices, sl)
		}
	}
	return nil
}

func parseAseLayerChunk(idx int, data []byte) (AsepriteLayer, error) {
	if len(data) < 18 {
		return AsepriteLayer{}, domain.InvalidInputError("truncated aseprite layer chunk", nil)
	}
	flags := binary.LittleEndian.Uint16(data[0:2])
	lType := binary.LittleEndian.Uint16(data[2:4])
	childLevel := binary.LittleEndian.Uint16(data[4:6])
	blend := binary.LittleEndian.Uint16(data[10:12])
	opacity := data[12]
	name, _ := readAseString(data, 16)
	return AsepriteLayer{
		Index:      idx,
		Name:       name,
		Flags:      flags,
		LayerType:  lType,
		ChildLevel: childLevel,
		BlendMode:  blend,
		Opacity:    opacity,
		Visible:    (flags & 0x01) != 0,
	}, nil
}

func parseAseCelChunk(data []byte, depth uint16) (AsepriteCel, error) {
	if len(data) < 16 {
		return AsepriteCel{}, domain.InvalidInputError("truncated aseprite cel chunk", nil)
	}
	cel := AsepriteCel{
		LayerIndex: int(binary.LittleEndian.Uint16(data[0:2])),
		X:          int(readSigned16LE(data[2:4])),
		Y:          int(readSigned16LE(data[4:6])),
		Opacity:    data[6],
		CelType:    binary.LittleEndian.Uint16(data[7:9]),
		ZIndex:     readSigned16LE(data[9:11]),
	}
	payload := data[16:]
	bpp := int(depth / 8)
	switch cel.CelType {
	case 0: // Raw image data
		if len(payload) < 4 {
			return AsepriteCel{}, domain.InvalidInputError("truncated raw aseprite cel header", nil)
		}
		cel.Width = int(binary.LittleEndian.Uint16(payload[0:2]))
		cel.Height = int(binary.LittleEndian.Uint16(payload[2:4]))
		need := cel.Width * cel.Height * bpp
		if cel.Width <= 0 || cel.Height <= 0 || cel.Width > aseMaxDim || cel.Height > aseMaxDim || len(payload)-4 < need {
			return AsepriteCel{}, domain.InvalidInputError("invalid raw aseprite cel dimensions or pixel buffer", nil)
		}
		cel.RawPixels = append([]byte(nil), payload[4:4+need]...)
	case 1: // Linked cel
		if len(payload) < 2 {
			return AsepriteCel{}, domain.InvalidInputError("truncated linked aseprite cel", nil)
		}
		cel.LinkedTo = int(binary.LittleEndian.Uint16(payload[0:2]))
	case 2: // Compressed image (zlib)
		if len(payload) < 4 {
			return AsepriteCel{}, domain.InvalidInputError("truncated compressed aseprite cel header", nil)
		}
		cel.Width = int(binary.LittleEndian.Uint16(payload[0:2]))
		cel.Height = int(binary.LittleEndian.Uint16(payload[2:4]))
		if cel.Width <= 0 || cel.Height <= 0 || cel.Width > aseMaxDim || cel.Height > aseMaxDim || cel.Width*cel.Height > aseMaxPixels {
			return AsepriteCel{}, domain.InvalidInputError("invalid compressed aseprite cel dimensions", nil)
		}
		need := int64(cel.Width) * int64(cel.Height) * int64(bpp)
		zr, err := zlib.NewReader(bytes.NewReader(payload[4:]))
		if err != nil {
			return AsepriteCel{}, domain.InvalidInputError(fmt.Sprintf("invalid aseprite zlib stream: %v", err), nil)
		}
		defer func() { _ = zr.Close() }()
		dec, err := io.ReadAll(io.LimitReader(zr, need+1))
		if err != nil {
			return AsepriteCel{}, domain.InvalidInputError(fmt.Sprintf("decompress aseprite cel: %v", err), nil)
		}
		if int64(len(dec)) < need || int64(len(dec)) > need {
			return AsepriteCel{}, domain.InvalidInputError(
				fmt.Sprintf("decompressed aseprite cel size %d != expected %d", len(dec), need), nil)
		}
		cel.RawPixels = dec
	}
	return cel, nil
}

func parseAseTagsChunk(data []byte) ([]AsepriteTag, error) {
	if len(data) < 10 {
		return nil, domain.InvalidInputError("truncated aseprite tags chunk", nil)
	}
	count := int(binary.LittleEndian.Uint16(data[0:2]))
	off := 10
	out := make([]AsepriteTag, 0, count)
	for range count {
		if off+19 > len(data) {
			break
		}
		from := int(binary.LittleEndian.Uint16(data[off : off+2]))
		to := int(binary.LittleEndian.Uint16(data[off+2 : off+4]))
		dirCode := data[off+4]
		repeat := int(binary.LittleEndian.Uint16(data[off+5 : off+7]))
		name, nextOff := readAseString(data, off+17)
		out = append(out, AsepriteTag{
			Name:      strings.TrimSpace(name),
			From:      from,
			To:        to,
			Direction: aseLoopDirection(dirCode),
			Repeat:    repeat,
		})
		off = nextOff
	}
	return out, nil
}

func aseLoopDirection(code uint8) string {
	switch code {
	case 1:
		return "reverse"
	case 2:
		return "pingpong"
	case 3:
		return "pingpong_reverse"
	default:
		return "forward"
	}
}

func parseAsePaletteChunk(doc *AsepriteFile, data []byte) {
	if len(data) < 20 {
		return
	}
	newSize := int(binary.LittleEndian.Uint32(data[0:4]))
	first := int(binary.LittleEndian.Uint32(data[4:8]))
	last := int(binary.LittleEndian.Uint32(data[8:12]))
	if newSize > 65536 {
		return
	}
	if len(doc.Palette) < newSize {
		grown := make([]color.NRGBA, newSize)
		copy(grown, doc.Palette)
		doc.Palette = grown
	}
	off := 20
	for i := first; i <= last && i < len(doc.Palette); i++ {
		if off+6 > len(data) {
			break
		}
		flags := binary.LittleEndian.Uint16(data[off : off+2])
		doc.Palette[i] = color.NRGBA{R: data[off+2], G: data[off+3], B: data[off+4], A: data[off+5]}
		off += 6
		if (flags & 0x01) != 0 {
			_, off = readAseString(data, off)
		}
	}
}

func parseAseOldPaletteChunk(doc *AsepriteFile, data []byte) {
	if len(data) < 2 {
		return
	}
	packets := int(binary.LittleEndian.Uint16(data[0:2]))
	off := 2
	idx := 0
	for range packets {
		if off+2 > len(data) {
			break
		}
		idx += int(data[off])
		cnt := int(data[off+1])
		if cnt == 0 {
			cnt = 256
		}
		off += 2
		for range cnt {
			if off+3 > len(data) {
				return
			}
			for len(doc.Palette) <= idx {
				doc.Palette = append(doc.Palette, color.NRGBA{})
			}
			doc.Palette[idx] = color.NRGBA{R: data[off], G: data[off+1], B: data[off+2], A: 255}
			idx++
			off += 3
		}
	}
}

func parseAseSliceChunk(data []byte) (AsepriteSlice, error) {
	if len(data) < 14 {
		return AsepriteSlice{}, domain.InvalidInputError("truncated aseprite slice chunk", nil)
	}
	numKeys := int(binary.LittleEndian.Uint32(data[0:4]))
	flags := binary.LittleEndian.Uint32(data[4:8])
	name, off := readAseString(data, 12)
	keys := make([]AsepriteSliceKey, 0, min(numKeys, 1024))
	for range numKeys {
		if off+20 > len(data) {
			break
		}
		k := AsepriteSliceKey{
			Frame: int(binary.LittleEndian.Uint32(data[off : off+4])),
			X:     int(readSigned32LE(data[off+4 : off+8])),
			Y:     int(readSigned32LE(data[off+8 : off+12])),
			W:     int(binary.LittleEndian.Uint32(data[off+12 : off+16])),
			H:     int(binary.LittleEndian.Uint32(data[off+16 : off+20])),
		}
		off += 20
		if (flags & 0x01) != 0 { // 9-patch center
			if off+16 > len(data) {
				break
			}
			off += 16
		}
		if (flags & 0x02) != 0 { // pivot
			if off+8 > len(data) {
				break
			}
			k.HasPivot = true
			k.PivotX = int(readSigned32LE(data[off : off+4]))
			k.PivotY = int(readSigned32LE(data[off+4 : off+8]))
			off += 8
		}
		keys = append(keys, k)
	}
	return AsepriteSlice{Name: strings.TrimSpace(name), Keys: keys}, nil
}

func readAseString(data []byte, off int) (string, int) {
	if off+2 > len(data) {
		return "", len(data)
	}
	n := int(binary.LittleEndian.Uint16(data[off : off+2]))
	off += 2
	if off+n > len(data) {
		return string(data[off:]), len(data)
	}
	return string(data[off : off+n]), off + n
}

func readSigned16LE(b []byte) int16 {
	var v int16
	_ = binary.Read(bytes.NewReader(b[:2]), binary.LittleEndian, &v)
	return v
}

func readSigned32LE(b []byte) int32 {
	var v int32
	_ = binary.Read(bytes.NewReader(b[:4]), binary.LittleEndian, &v)
	return v
}
