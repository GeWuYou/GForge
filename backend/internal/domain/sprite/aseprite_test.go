// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image/color"
	"strings"
	"testing"
)

func buildTestAseChunk(cType uint16, payload []byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint32(aseChunkHdrSize+len(payload)))
	_ = binary.Write(&buf, binary.LittleEndian, cType)
	buf.Write(payload)
	return buf.Bytes()
}

func buildAseString(s string) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(s)))
	buf.WriteString(s)
	return buf.Bytes()
}

func buildTestAseLayer(flags, lType, childLvl uint16, opacity uint8, name string) []byte {
	var p bytes.Buffer
	_ = binary.Write(&p, binary.LittleEndian, flags)
	_ = binary.Write(&p, binary.LittleEndian, lType)
	_ = binary.Write(&p, binary.LittleEndian, childLvl)
	_ = binary.Write(&p, binary.LittleEndian, uint16(0)) // default w
	_ = binary.Write(&p, binary.LittleEndian, uint16(0)) // default h
	_ = binary.Write(&p, binary.LittleEndian, uint16(0)) // blend normal
	p.WriteByte(opacity)
	p.Write([]byte{0, 0, 0})
	p.Write(buildAseString(name))
	return buildTestAseChunk(aseChunkLayer, p.Bytes())
}

func buildTestAseCelCompressed(layerIdx uint16, x, y int16, opacity uint8, w, h uint16, rawPixels []byte) []byte {
	var p bytes.Buffer
	_ = binary.Write(&p, binary.LittleEndian, layerIdx)
	_ = binary.Write(&p, binary.LittleEndian, x)
	_ = binary.Write(&p, binary.LittleEndian, y)
	p.WriteByte(opacity)
	_ = binary.Write(&p, binary.LittleEndian, uint16(2)) // compressed
	_ = binary.Write(&p, binary.LittleEndian, int16(0))  // z-index
	p.Write([]byte{0, 0, 0, 0, 0})
	_ = binary.Write(&p, binary.LittleEndian, w)
	_ = binary.Write(&p, binary.LittleEndian, h)
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write(rawPixels)
	_ = zw.Close()
	p.Write(zbuf.Bytes())
	return buildTestAseChunk(aseChunkCel, p.Bytes())
}

func buildTestAseCelLinked(layerIdx uint16, opacity uint8, linkedFrame uint16) []byte {
	var p bytes.Buffer
	_ = binary.Write(&p, binary.LittleEndian, layerIdx)
	_ = binary.Write(&p, binary.LittleEndian, int16(0))
	_ = binary.Write(&p, binary.LittleEndian, int16(0))
	p.WriteByte(opacity)
	_ = binary.Write(&p, binary.LittleEndian, uint16(1)) // linked
	_ = binary.Write(&p, binary.LittleEndian, int16(0))
	p.Write([]byte{0, 0, 0, 0, 0})
	_ = binary.Write(&p, binary.LittleEndian, linkedFrame)
	return buildTestAseChunk(aseChunkCel, p.Bytes())
}

func buildTestAseTags(tags []AsepriteTag) []byte {
	var p bytes.Buffer
	_ = binary.Write(&p, binary.LittleEndian, uint16(len(tags)))
	p.Write(make([]byte, 8))
	for _, tg := range tags {
		_ = binary.Write(&p, binary.LittleEndian, uint16(tg.From))
		_ = binary.Write(&p, binary.LittleEndian, uint16(tg.To))
		p.WriteByte(0) // forward
		_ = binary.Write(&p, binary.LittleEndian, uint16(0))
		p.Write(make([]byte, 6))
		p.Write([]byte{255, 0, 0, 0})
		p.Write(buildAseString(tg.Name))
	}
	return buildTestAseChunk(aseChunkTags, p.Bytes())
}

func buildTestAseSlice(name string, frame, x, y, w, h, pivX, pivY int) []byte {
	var p bytes.Buffer
	_ = binary.Write(&p, binary.LittleEndian, uint32(1)) // 1 key
	_ = binary.Write(&p, binary.LittleEndian, uint32(2)) // has pivot
	_ = binary.Write(&p, binary.LittleEndian, uint32(0))
	p.Write(buildAseString(name))
	_ = binary.Write(&p, binary.LittleEndian, uint32(frame))
	_ = binary.Write(&p, binary.LittleEndian, int32(x))
	_ = binary.Write(&p, binary.LittleEndian, int32(y))
	_ = binary.Write(&p, binary.LittleEndian, uint32(w))
	_ = binary.Write(&p, binary.LittleEndian, uint32(h))
	_ = binary.Write(&p, binary.LittleEndian, int32(pivX))
	_ = binary.Write(&p, binary.LittleEndian, int32(pivY))
	return buildTestAseChunk(aseChunkSlice, p.Bytes())
}

func buildTestAseFrame(durationMs uint16, chunks ...[]byte) []byte {
	var body bytes.Buffer
	for _, c := range chunks {
		body.Write(c)
	}
	var hdr bytes.Buffer
	_ = binary.Write(&hdr, binary.LittleEndian, uint32(aseFrameHdrSize+body.Len()))
	_ = binary.Write(&hdr, binary.LittleEndian, uint16(aseFrameMagic))
	_ = binary.Write(&hdr, binary.LittleEndian, uint16(len(chunks)))
	_ = binary.Write(&hdr, binary.LittleEndian, durationMs)
	hdr.Write([]byte{0, 0})
	_ = binary.Write(&hdr, binary.LittleEndian, uint32(len(chunks)))
	hdr.Write(body.Bytes())
	return hdr.Bytes()
}

func buildTestAseFile(w, h, depth uint16, transIdx uint8, frames ...[]byte) []byte {
	var body bytes.Buffer
	for _, f := range frames {
		body.Write(f)
	}
	hdr := make([]byte, aseHeaderSize)
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(aseHeaderSize+body.Len()))
	binary.LittleEndian.PutUint16(hdr[4:6], aseFileMagic)
	binary.LittleEndian.PutUint16(hdr[6:8], uint16(len(frames)))
	binary.LittleEndian.PutUint16(hdr[8:10], w)
	binary.LittleEndian.PutUint16(hdr[10:12], h)
	binary.LittleEndian.PutUint16(hdr[12:14], depth)
	hdr[28] = transIdx
	return append(hdr, body.Bytes()...)
}

func TestParseAsepriteRGBATagsSlicesAndExportTiming(t *testing.T) {
	// 2x2 red pixel cel (zlib compressed) on visible layer 0, green pixel on hidden layer 1.
	redPix := []byte{
		200, 30, 30, 255, 200, 30, 30, 255,
		200, 30, 30, 255, 200, 30, 30, 255,
	}
	bluePix := []byte{
		30, 60, 220, 255, 30, 60, 220, 255,
		30, 60, 220, 255, 30, 60, 220, 255,
	}
	hiddenPix := []byte{
		0, 255, 0, 255, 0, 255, 0, 255,
		0, 255, 0, 255, 0, 255, 0, 255,
	}

	frame0 := buildTestAseFrame(120,
		buildTestAseLayer(0x01, 0, 0, 255, "body"),
		buildTestAseLayer(0x00, 0, 0, 255, "hidden_guide"),
		buildTestAseTags([]AsepriteTag{
			{Name: "idle", From: 0, To: 1},
			{Name: "attack", From: 2, To: 2},
		}),
		buildTestAseSlice("hitbox_sword", 2, 1, 0, 3, 2, 2, 4),
		buildTestAseCelCompressed(0, 1, 1, 255, 2, 2, redPix),
		buildTestAseCelCompressed(1, 1, 1, 255, 2, 2, hiddenPix),
	)
	frame1 := buildTestAseFrame(240,
		buildTestAseCelLinked(0, 255, 0),
	)
	frame2 := buildTestAseFrame(80,
		buildTestAseCelCompressed(0, 0, 0, 255, 2, 2, bluePix),
	)

	raw := buildTestAseFile(4, 4, 32, 0, frame0, frame1, frame2)
	doc, err := ParseAseprite(raw)
	if err != nil {
		t.Fatalf("ParseAseprite: %v", err)
	}
	if len(doc.Frames) != 3 || len(doc.Layers) != 2 || len(doc.Tags) != 2 || len(doc.Slices) != 1 {
		t.Fatalf("unexpected parsed aseprite structure: frames=%d layers=%d tags=%d slices=%d",
			len(doc.Frames), len(doc.Layers), len(doc.Tags), len(doc.Slices))
	}
	// Hidden layer should NOT overwrite visible red pixel at (1,1).
	wantRed := color.NRGBA{R: 200, G: 30, B: 30, A: 255}
	if got := doc.Frames[0].Image.NRGBAAt(1, 1); got != wantRed {
		t.Fatalf("frame0 (1,1) = %+v, want %+v", got, wantRed)
	}
	// Linked cel in frame1 should match frame0!
	if got := doc.Frames[1].Image.NRGBAAt(1, 1); got != wantRed {
		t.Fatalf("frame1 linked cel (1,1) = %+v, want %+v", got, wantRed)
	}

	sheet, meta, err := AsepriteToSpriteSheet(doc, AsepriteImportOptions{BleedPx: 0})
	if err != nil {
		t.Fatalf("AsepriteToSpriteSheet: %v", err)
	}
	if sheet.Bounds().Dx() != 8 || sheet.Bounds().Dy() != 8 || meta.Cols != 2 || meta.Rows != 2 {
		t.Fatalf("unexpected sheet geometry: bounds=%v meta=%+v", sheet.Bounds(), meta)
	}
	if meta.FrameDurationsMs["0:0"] != 120 || meta.FrameDurationsMs["0:1"] != 240 || meta.FrameDurationsMs["1:0"] != 80 {
		t.Fatalf("unexpected frame durations: %+v", meta.FrameDurationsMs)
	}
	if len(meta.Hitboxes) != 1 || meta.Hitboxes[0].Name != "hitbox_sword" || meta.Hitboxes[0].Frame != "1:0" {
		t.Fatalf("expected slice hitbox mapped to row 1 col 0, got %+v", meta.Hitboxes)
	}

	// Verify frame events and per-frame durations export to Godot, Unity, and TexturePacker!
	meta.FrameEvents = []FrameEvent{{Frame: "1:0", Name: "hit_start", Tag: "attack", Payload: map[string]any{"damage": 12}}}
	pngBytes, err := EncodePNG(sheet)
	if err != nil {
		t.Fatal(err)
	}
	arts, err := CompileExports("knight", pngBytes, meta, []string{"all"}, ExportOptions{})
	if err != nil {
		t.Fatalf("CompileExports: %v", err)
	}
	var hasGodotEvents, hasUnityEvents, hasTPDuration bool
	for _, a := range arts {
		if strings.HasSuffix(a.RelPath, "_events.json") && strings.Contains(string(a.Data), `"hit_start"`) {
			hasGodotEvents = true
		}
		if strings.HasSuffix(a.RelPath, ".events.json") && strings.Contains(string(a.Data), `"frameDurationsMs"`) {
			hasUnityEvents = true
		}
		if strings.HasSuffix(a.RelPath, ".atlas.json") && strings.Contains(string(a.Data), `"duration": 240`) && strings.Contains(string(a.Data), `"hit_start"`) {
			hasTPDuration = true
		}
	}
	if !hasGodotEvents || !hasUnityEvents || !hasTPDuration {
		t.Fatalf("missing timing/events in exports: godot=%v unity=%v tp=%v", hasGodotEvents, hasUnityEvents, hasTPDuration)
	}
}

func TestParseAsepriteIndexedPalette(t *testing.T) {
	// Build 0x2019 palette chunk with 2 entries: idx 0 transparent, idx 1 orange.
	var pal bytes.Buffer
	_ = binary.Write(&pal, binary.LittleEndian, uint32(2))
	_ = binary.Write(&pal, binary.LittleEndian, uint32(0))
	_ = binary.Write(&pal, binary.LittleEndian, uint32(1))
	pal.Write(make([]byte, 8))
	_ = binary.Write(&pal, binary.LittleEndian, uint16(0))
	pal.Write([]byte{0, 0, 0, 0})
	_ = binary.Write(&pal, binary.LittleEndian, uint16(0))
	pal.Write([]byte{255, 140, 20, 255})

	// Raw cel (type 0) 2x1: [0, 1]
	var cel bytes.Buffer
	_ = binary.Write(&cel, binary.LittleEndian, uint16(0))
	_ = binary.Write(&cel, binary.LittleEndian, int16(0))
	_ = binary.Write(&cel, binary.LittleEndian, int16(0))
	cel.WriteByte(255)
	_ = binary.Write(&cel, binary.LittleEndian, uint16(0)) // raw
	_ = binary.Write(&cel, binary.LittleEndian, int16(0))
	cel.Write([]byte{0, 0, 0, 0, 0})
	_ = binary.Write(&cel, binary.LittleEndian, uint16(2))
	_ = binary.Write(&cel, binary.LittleEndian, uint16(1))
	cel.Write([]byte{0, 1})

	raw := buildTestAseFile(2, 1, 8, 0, buildTestAseFrame(100,
		buildTestAseChunk(aseChunkPalette, pal.Bytes()),
		buildTestAseLayer(0x01, 0, 0, 255, "idx"),
		buildTestAseChunk(aseChunkCel, cel.Bytes()),
	))
	doc, err := ParseAseprite(raw)
	if err != nil {
		t.Fatalf("ParseAseprite indexed: %v", err)
	}
	if doc.Frames[0].Image.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected transparent index 0 to remain alpha 0")
	}
	wantOrange := color.NRGBA{R: 255, G: 140, B: 20, A: 255}
	if got := doc.Frames[0].Image.NRGBAAt(1, 0); got != wantOrange {
		t.Fatalf("indexed pixel (1,0) = %+v, want %+v", got, wantOrange)
	}
}
