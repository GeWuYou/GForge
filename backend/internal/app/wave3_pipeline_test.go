// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/texture"
	"golang.org/x/image/webp"
)

func buildMinimalAsepriteBytes(w, h uint16) []byte {
	writeChunk := func(cType uint16, payload []byte) []byte {
		var b bytes.Buffer
		_ = binary.Write(&b, binary.LittleEndian, uint32(6+len(payload)))
		_ = binary.Write(&b, binary.LittleEndian, cType)
		b.Write(payload)
		return b.Bytes()
	}
	writeStr := func(s string) []byte {
		var b bytes.Buffer
		_ = binary.Write(&b, binary.LittleEndian, uint16(len(s)))
		b.WriteString(s)
		return b.Bytes()
	}

	var layer bytes.Buffer
	_ = binary.Write(&layer, binary.LittleEndian, uint16(1)) // visible
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0)) // normal
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0)) // child level
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0))
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0))
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0))
	layer.WriteByte(255)
	layer.Write([]byte{0, 0, 0})
	layer.Write(writeStr("base"))

	var tags bytes.Buffer
	_ = binary.Write(&tags, binary.LittleEndian, uint16(1))
	tags.Write(make([]byte, 8))
	_ = binary.Write(&tags, binary.LittleEndian, uint16(0))
	_ = binary.Write(&tags, binary.LittleEndian, uint16(1))
	tags.WriteByte(0)
	_ = binary.Write(&tags, binary.LittleEndian, uint16(0))
	tags.Write(make([]byte, 6))
	tags.Write([]byte{255, 0, 0, 0})
	tags.Write(writeStr("idle"))

	makeCel := func(r, g, b uint8) []byte {
		raw := make([]byte, int(w)*int(h)*4)
		for i := 0; i < len(raw); i += 4 {
			raw[i], raw[i+1], raw[i+2], raw[i+3] = r, g, b, 255
		}
		var zbuf bytes.Buffer
		zw := zlib.NewWriter(&zbuf)
		_, _ = zw.Write(raw)
		_ = zw.Close()

		var cel bytes.Buffer
		_ = binary.Write(&cel, binary.LittleEndian, uint16(0))
		_ = binary.Write(&cel, binary.LittleEndian, int16(0))
		_ = binary.Write(&cel, binary.LittleEndian, int16(0))
		cel.WriteByte(255)
		_ = binary.Write(&cel, binary.LittleEndian, uint16(2))
		_ = binary.Write(&cel, binary.LittleEndian, int16(0))
		cel.Write([]byte{0, 0, 0, 0, 0})
		_ = binary.Write(&cel, binary.LittleEndian, w)
		_ = binary.Write(&cel, binary.LittleEndian, h)
		cel.Write(zbuf.Bytes())
		return writeChunk(0x2005, cel.Bytes())
	}

	makeFrame := func(dur uint16, chunks ...[]byte) []byte {
		var body bytes.Buffer
		for _, c := range chunks {
			body.Write(c)
		}
		var f bytes.Buffer
		_ = binary.Write(&f, binary.LittleEndian, uint32(16+body.Len()))
		_ = binary.Write(&f, binary.LittleEndian, uint16(0xF1FA))
		_ = binary.Write(&f, binary.LittleEndian, uint16(len(chunks)))
		_ = binary.Write(&f, binary.LittleEndian, dur)
		f.Write([]byte{0, 0})
		_ = binary.Write(&f, binary.LittleEndian, uint32(len(chunks)))
		f.Write(body.Bytes())
		return f.Bytes()
	}

	f0 := makeFrame(110, writeChunk(0x2004, layer.Bytes()), writeChunk(0x2018, tags.Bytes()), makeCel(220, 40, 60))
	f1 := makeFrame(190, makeCel(40, 180, 220))
	hdr := make([]byte, 128)
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(128+len(f0)+len(f1)))
	binary.LittleEndian.PutUint16(hdr[4:6], 0xA5E0)
	binary.LittleEndian.PutUint16(hdr[6:8], 2)
	binary.LittleEndian.PutUint16(hdr[8:10], w)
	binary.LittleEndian.PutUint16(hdr[10:12], h)
	binary.LittleEndian.PutUint16(hdr[12:14], 32)
	return append(append(hdr, f0...), f1...)
}

func writeSolidPNG(t *testing.T, absPath string, w, h int, c color.NRGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(absPath), 0o750); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 2; y < h-2; y++ {
		for x := 2; x < w-2; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	raw, err := sprite.EncodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWave3PipelineMultiChannelAtlasAsepriteTextureAndBaseline(t *testing.T) {
	ctx := context.Background()
	application, slug, wsDir := newWave3TestApp(t)

	// 1. Multi-channel synced + multi-page atlas packing with WebP transcoding!
	t.Setenv("PATH", "") // Force pure-Go WebP fallback & verify KTX2 estimateOnly/tool_missing.
	spritesDir := filepath.Join(wsDir, "raw_sprites")
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		writeSolidPNG(t, filepath.Join(spritesDir, name+".png"), 32, 32, color.NRGBA{R: 200, G: 60, B: 60, A: 255})
		writeSolidPNG(t, filepath.Join(spritesDir, name+"_n.png"), 32, 32, color.NRGBA{R: 130, G: 130, B: 255, A: 255})
		writeSolidPNG(t, filepath.Join(spritesDir, name+"_emission.png"), 32, 32, color.NRGBA{R: 255, G: 210, B: 30, A: 255})
	}

	packed, err := application.PackSpriteAtlas(ctx, slug, PackSpriteAtlasInput{
		AtlasID:       "pbr-pack",
		InputPaths:    []string{"raw_sprites/a.png", "raw_sprites/b.png", "raw_sprites/c.png", "raw_sprites/d.png", "raw_sprites/e.png"},
		MaxWidth:      64,
		MaxHeight:     64,
		MaxPages:      4,
		Channels:      []string{"normal", "emission"},
		Targets:       []string{"all"},
		TextureFormat: texture.FormatWebP,
	})
	if err != nil {
		t.Fatalf("PackSpriteAtlas multi-channel/multi-page: %v", err)
	}
	if len(packed.Pages) < 2 || len(packed.Channels) != 2 || len(packed.TextureEstimates) == 0 {
		t.Fatalf("expected multi-page + 2 channels + webp estimates, got pages=%d ch=%v est=%d",
			len(packed.Pages), packed.Channels, len(packed.TextureEstimates))
	}

	// Verify path escape rejected in ChannelPaths!
	if _, escErr := application.PackSpriteAtlas(ctx, slug, PackSpriteAtlasInput{
		AtlasID:    "esc-pack",
		InputPaths: []string{"raw_sprites/a.png"},
		Channels:   []string{"normal"},
		ChannelPaths: map[string]map[string]string{
			"a": {"normal": "../../etc/passwd"},
		},
	}); escErr == nil {
		t.Fatal("expected path escape error on ChannelPaths")
	}

	// 2. Native pure-Go .aseprite binary ingestion + UpdateSpriteMeta + WebP sprite export!
	asePath := filepath.Join(wsDir, "hero.aseprite")
	if err := os.WriteFile(asePath, buildMinimalAsepriteBytes(16, 16), 0o600); err != nil {
		t.Fatal(err)
	}
	aseDetail, err := application.ImportAsepriteSprite(ctx, slug, ImportAsepriteInput{
		ID:   "ase-knight",
		Path: "hero.aseprite",
	})
	if err != nil {
		t.Fatalf("ImportAsepriteSprite: %v", err)
	}
	if aseDetail.Meta.Cols != 2 || aseDetail.Meta.FrameDurationsMs["0:0"] != 110 || aseDetail.Meta.FrameDurationsMs["0:1"] != 190 {
		t.Fatalf("unexpected aseprite imported meta: %+v", aseDetail.Meta)
	}

	ax, bp, fps := 0.45, 0.12, 12.0
	events := []sprite.FrameEvent{{Frame: "0:1", Name: "hit_start", Tag: "idle", Payload: map[string]any{"damage": 10}}}
	hitboxes := []sprite.BoxRegion{{Name: "slash", Kind: "hitbox", X: 4, Y: 2, W: 10, H: 10, Frame: "0:1"}}
	updated, err := application.UpdateSpriteMeta(ctx, slug, "ase-knight", UpdateSpriteMetaInput{
		AnchorXRatio:   &ax,
		BottomPadRatio: &bp,
		FPS:            &fps,
		FrameEvents:    &events,
		Hitboxes:       &hitboxes,
	})
	if err != nil {
		t.Fatalf("UpdateSpriteMeta: %v", err)
	}
	if len(updated.Meta.FrameEvents) != 1 || len(updated.Meta.Hitboxes) != 1 || updated.Meta.AnchorXRatio != 0.45 {
		t.Fatalf("unexpected updated sprite meta: %+v", updated.Meta)
	}

	expRes, err := application.ExportSprite(ctx, slug, "ase-knight", ExportSpriteInput{
		Targets:       []string{"godot", "unity", "texturepacker"},
		TextureFormat: texture.FormatWebP,
	})
	if err != nil {
		t.Fatalf("ExportSprite with webp: %v", err)
	}
	if expRes.TextureFormat != texture.FormatWebP || expRes.TextureEstimate == nil {
		t.Fatalf("expected webp texture estimate on ExportSprite, got %+v", expRes)
	}

	// 3. ExportTexture (WebP fallback + KTX2 estimateOnly + KTX2 tool_missing).
	webpRes, err := application.ExportTexture(ctx, slug, ExportTextureInput{
		SpriteID: "ase-knight",
		Format:   texture.FormatWebP,
		Lossless: true,
	})
	if err != nil {
		t.Fatalf("ExportTexture webp: %v", err)
	}
	if webpRes.ToolUsed != "pure-go-vp8l" || webpRes.Artifact == nil {
		t.Fatalf("unexpected webp export result: %+v", webpRes)
	}
	webpRaw, err := os.ReadFile(filepath.Join(wsDir, filepath.FromSlash(webpRes.Artifact.Path)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := webp.Decode(bytes.NewReader(webpRaw)); err != nil {
		t.Fatalf("exported WebP file failed webp.Decode: %v", err)
	}

	ktxEst, err := application.ExportTexture(ctx, slug, ExportTextureInput{
		SpriteID:     "ase-knight",
		Format:       texture.FormatKTX2,
		KTX2Mode:     texture.KTX2ModeETC1S,
		EstimateOnly: true,
	})
	if err != nil || !ktxEst.EstimateOnly || ktxEst.Estimate.VRAMSavingsPct < 75.0 {
		t.Fatalf("unexpected KTX2 estimate-only result: %+v err=%v", ktxEst, err)
	}
	_, ktxErr := application.ExportTexture(ctx, slug, ExportTextureInput{
		SpriteID: "ase-knight",
		Format:   texture.FormatKTX2,
	})
	var appErr *domain.AppError
	if !errors.As(ktxErr, &appErr) || appErr.Code != "tool_missing" {
		t.Fatalf("expected tool_missing AppError for KTX2 without toktx/basisu, got %v", ktxErr)
	}

	// 4. CI Baseline Lockfile + Regression Detection + PR Comment Markdown!
	ci1, err := application.RunWorkspaceCI(ctx, slug, CIOptions{
		WriteBaselinePath: "gforge.baseline.json",
		IncludePRComment:  true,
	})
	if err != nil {
		t.Fatalf("RunWorkspaceCI write baseline: %v", err)
	}
	if ci1.BaselineWrittenPath != "gforge.baseline.json" || !strings.Contains(ci1.PRCommentMarkdown, "## GForge Asset CI Summary") {
		t.Fatalf("unexpected baseline write CI report: written=%q md=%q", ci1.BaselineWrittenPath, ci1.PRCommentMarkdown)
	}

	// Add a large sprite to trigger >10% VRAM regression against baseline!
	bigImg := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	for y := range 512 {
		for x := range 512 {
			bigImg.SetNRGBA(x, y, color.NRGBA{R: 120, G: 180, B: 220, A: 255})
		}
	}
	bigPNG, _ := sprite.EncodePNG(bigImg)
	if _, err := application.ImportSprite(ctx, slug, ImportSpriteInput{
		ID:   "boss-huge",
		Mode: SpriteImportRaw,
		Path: func() string {
			p := filepath.Join(wsDir, "boss_huge.png")
			_ = os.WriteFile(p, bigPNG, 0o600)
			return "boss_huge.png"
		}(),
	}); err != nil {
		t.Fatal(err)
	}

	ci2, err := application.RunWorkspaceCI(ctx, slug, CIOptions{
		BaselinePath:      "gforge.baseline.json",
		IncludePRComment:  true,
		VramRegressionPct: 5.0,
	})
	if err != nil {
		t.Fatalf("RunWorkspaceCI baseline compare: %v", err)
	}
	if ci2.BaselineDiff == nil || !ci2.BaselineDiff.Regressed || ci2.Passed {
		t.Fatalf("expected VRAM baseline regression failure, got passed=%v diff=%+v", ci2.Passed, ci2.BaselineDiff)
	}
	if !strings.Contains(ci2.PRCommentMarkdown, "REGRESSED") || !strings.Contains(ci2.PRCommentMarkdown, RuleCIBaselineVRAM) {
		t.Fatalf("expected PR comment to report REGRESSED & %s:\n%s", RuleCIBaselineVRAM, ci2.PRCommentMarkdown)
	}

	// 5. Batch tags (replace -> add -> remove) & browser multipart staged upload!
	col := "act1"
	r1, err := application.BatchSetAssetTags(ctx, slug, BatchSetAssetTagsInput{
		Mode:       BatchTagModeReplace,
		Tags:       []string{"hero", "combat"},
		Collection: &col,
		Items: []BatchTagItem{
			{Domain: DomainSprite, TargetID: "ase-knight"},
			{Domain: DomainSprite, TargetID: "boss-huge"},
		},
	})
	if err != nil || len(r1) != 2 || len(r1[0].Tags) != 2 || r1[0].Collection != "act1" {
		t.Fatalf("unexpected batch replace tags: %+v err=%v", r1, err)
	}
	r2, err := application.BatchSetAssetTags(ctx, slug, BatchSetAssetTagsInput{
		Mode:  BatchTagModeAdd,
		Tags:  []string{"boss"},
		Items: []BatchTagItem{{Domain: DomainSprite, TargetID: "boss-huge"}},
	})
	if err != nil || len(r2) != 1 || len(r2[0].Tags) != 3 {
		t.Fatalf("unexpected batch add tags: %+v err=%v", r2, err)
	}
	r3, err := application.BatchSetAssetTags(ctx, slug, BatchSetAssetTagsInput{
		Mode:  BatchTagModeRemove,
		Tags:  []string{"hero"},
		Items: []BatchTagItem{{Domain: DomainSprite, TargetID: "boss-huge"}},
	})
	if err != nil || len(r3) != 1 || len(r3[0].Tags) != 2 {
		t.Fatalf("unexpected batch remove tags: %+v err=%v", r3, err)
	}

	staged, err := application.StageUploadedAssets(ctx, slug, StageUploadedFilesInput{
		Domain: DomainAudio,
		Title:  "Uploaded SFX",
		Files: []UploadedStagedFile{
			{Filename: "hit.wav", MIMEType: "audio/wav", Data: []byte("RIFF0000WAVE")},
		},
	})
	if err != nil || len(staged.Items) != 1 || staged.Items[0].Name != "hit.wav" {
		t.Fatalf("unexpected StageUploadedAssets result: %+v err=%v", staged, err)
	}
}
