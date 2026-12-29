// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"encoding/json"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
)

func makeBorderedSprite(w, h, pad int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := pad; y < h-pad; y++ {
		for x := pad; x < w-pad; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestPackAtlasMaxRectsTrimExtrudeAndPOT(t *testing.T) {
	red := color.NRGBA{R: 220, G: 40, B: 40, A: 255}
	green := color.NRGBA{R: 40, G: 210, B: 60, A: 255}
	blue := color.NRGBA{R: 50, G: 90, B: 230, A: 255}

	frames := []PackInputFrame{
		{Name: "hero_idle_00", Img: makeBorderedSprite(32, 32, 4, red)},
		{Name: "hero_idle_01", Img: makeBorderedSprite(32, 24, 2, green)},
		{Name: "hero_attack_00", Img: makeBorderedSprite(48, 32, 6, blue)},
	}

	opts := DefaultPackAtlasOptions()
	opts.PaddingPx = 2
	opts.ExtrudePx = 1
	opts.TrimAlpha = true
	opts.PowerOfTwo = true

	atlas, err := PackAtlasMaxRects("hero-pack", frames, opts)
	if err != nil {
		t.Fatalf("PackAtlasMaxRects: %v", err)
	}
	if atlas.Width&(atlas.Width-1) != 0 || atlas.Height&(atlas.Height-1) != 0 {
		t.Fatalf("expected power-of-two atlas dimensions, got %dx%d", atlas.Width, atlas.Height)
	}
	if len(atlas.Frames) != 3 || len(atlas.PNGBytes) == 0 || atlas.SHA256 == "" {
		t.Fatalf("unexpected packed atlas summary: frames=%d png=%d sha=%q", len(atlas.Frames), len(atlas.PNGBytes), atlas.SHA256)
	}

	// Verify alpha trimming recorded exact source offsets & sizes.
	f0 := atlas.Frames[0]
	if !f0.Trimmed || f0.SourceX != 4 || f0.SourceY != 4 || f0.W != 24 || f0.H != 24 || f0.SourceW != 32 || f0.SourceH != 32 {
		t.Fatalf("unexpected trim metadata for frame 0: %+v", f0)
	}

	// Verify 1px edge extrusion copied border pixel color into adjacent border & corner.
	if got := atlas.Image.NRGBAAt(f0.X-1, f0.Y); got != red {
		t.Fatalf("left extrusion pixel = %+v, want %+v", got, red)
	}
	if got := atlas.Image.NRGBAAt(f0.X-1, f0.Y-1); got != red {
		t.Fatalf("top-left corner extrusion pixel = %+v, want %+v", got, red)
	}

	// Verify non-overlapping extruded rectangles with >= PaddingPx gap.
	for i := range atlas.Frames {
		a := atlas.Frames[i]
		ra := image.Rect(a.X-opts.ExtrudePx, a.Y-opts.ExtrudePx, a.X+a.W+opts.ExtrudePx, a.Y+a.H+opts.ExtrudePx)
		for j := i + 1; j < len(atlas.Frames); j++ {
			b := atlas.Frames[j]
			rb := image.Rect(b.X-opts.ExtrudePx, b.Y-opts.ExtrudePx, b.X+b.W+opts.ExtrudePx, b.Y+b.H+opts.ExtrudePx)
			if ra.Overlaps(rb) {
				t.Fatalf("packed frames %s and %s overlap: %v vs %v", a.Name, b.Name, ra, rb)
			}
		}
	}

	// Verify determinism.
	atlas2, err := PackAtlasMaxRects("hero-pack", frames, opts)
	if err != nil {
		t.Fatalf("PackAtlasMaxRects second run: %v", err)
	}
	if atlas.SHA256 != atlas2.SHA256 {
		t.Fatalf("non-deterministic packed atlas SHA256: %s vs %s", atlas.SHA256, atlas2.SHA256)
	}

	// Verify multi-engine exports ("all" -> atlas PNG + json + godot + unity).
	arts, err := CompilePackedAtlasExports(atlas, []string{"all"}, "res://assets/atlases")
	if err != nil {
		t.Fatalf("CompilePackedAtlasExports: %v", err)
	}
	if len(arts) != 4 {
		t.Fatalf("expected 4 artifacts (png+json+godot+unity), got %d", len(arts))
	}
	if arts[0].RelPath != "hero-pack/hero-pack_atlas.png" {
		t.Fatalf("unexpected atlas png relpath: %s", arts[0].RelPath)
	}
	if !strings.Contains(string(arts[2].Data), `type="SpriteFrames"`) || !strings.Contains(string(arts[2].Data), "margin = Rect2(") {
		t.Fatalf("unexpected godot atlas output:\n%s", string(arts[2].Data))
	}
	if !strings.Contains(string(arts[3].Data), "TextureImporter:") || !strings.Contains(string(arts[3].Data), "hero_idle_00") {
		t.Fatalf("unexpected unity atlas output:\n%s", string(arts[3].Data))
	}
}

func TestExtractSheetFramesAndSheetMetaBoxes(t *testing.T) {
	sheet := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := 4; y < 28; y++ {
		for x := 4; x < 28; x++ {
			sheet.SetNRGBA(x, y, color.NRGBA{R: 180, G: 120, B: 60, A: 255})
			sheet.SetNRGBA(x+32, y, color.NRGBA{R: 60, G: 120, B: 180, A: 255})
		}
	}
	meta := SheetMeta{
		Cols:           2,
		Rows:           1,
		CellWidth:      32,
		CellHeight:     32,
		Animations:     map[string]int{"walk": 0},
		ExcludedFrames: []string{"0:1"},
		Hitboxes:       []BoxRegion{{Name: "sword", Kind: "hitbox", X: 18, Y: 8, W: 12, H: 14, Frame: "0:0"}},
		Hurtboxes:      []BoxRegion{{Name: "body", Kind: "hurtbox", X: 6, Y: 4, W: 14, H: 24}},
		Colliders:      []BoxRegion{{Name: "feet", Kind: "collider", X: 8, Y: 24, W: 12, H: 6}},
		Provenance:     &domain.ProvenanceMeta{LicenseSPDX: "CC0-1.0", Origin: domain.OriginProcedural},
	}

	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal SheetMeta: %v", err)
	}
	var roundTrip SheetMeta
	if err := json.Unmarshal(raw, &roundTrip); err != nil {
		t.Fatalf("unmarshal SheetMeta: %v", err)
	}
	if len(roundTrip.Hitboxes) != 1 || len(roundTrip.Hurtboxes) != 1 || len(roundTrip.Colliders) != 1 || roundTrip.Provenance == nil {
		t.Fatalf("expected hitboxes/hurtboxes/colliders/provenance round-trip, got %+v", roundTrip)
	}

	extracted := ExtractSheetFrames(sheet, meta, "knight")
	if len(extracted) != 1 || extracted[0].Name != "knight_walk_00" {
		t.Fatalf("expected 1 extracted frame (0:1 excluded), got %+v", extracted)
	}

	// Non-POT tight pack succeeds too.
	opts := PackAtlasOptions{MaxWidth: 256, MaxHeight: 256, PaddingPx: 1, ExtrudePx: 0, TrimAlpha: true, PowerOfTwo: false}
	atlas, err := PackAtlasMaxRects("knight-tight", extracted, opts)
	if err != nil {
		t.Fatalf("tight pack failed: %v", err)
	}
	if atlas.Width != 24 || atlas.Height != 24 {
		t.Fatalf("expected tight 24x24 atlas, got %dx%d", atlas.Width, atlas.Height)
	}
}

func TestPackAtlasMultiPageOverflowAndSyncedChannels(t *testing.T) {
	red := color.NRGBA{R: 220, G: 40, B: 40, A: 255}
	normColor := color.NRGBA{R: 150, G: 110, B: 255, A: 255}
	emitColor := color.NRGBA{R: 255, G: 200, B: 20, A: 255}

	makeFrame := func(name string) PackInputFrame {
		return PackInputFrame{
			Name: name,
			Anim: "run",
			FPS:  12,
			Img:  makeBorderedSprite(36, 36, 4, red), // trims to 28x28 (+2 extrude +2 pad = 32 slot -> 4 per 64x64 page)
			Channels: map[string]*image.NRGBA{
				ChannelNormal:   makeBorderedSprite(36, 36, 4, normColor),
				ChannelEmission: makeBorderedSprite(36, 36, 4, emitColor),
			},
		}
	}

	frames := []PackInputFrame{
		makeFrame("f0"), makeFrame("f1"), makeFrame("f2"), makeFrame("f3"), makeFrame("f4"),
	}
	opts := DefaultPackAtlasOptions()
	opts.MaxWidth = 64
	opts.MaxHeight = 64
	opts.MaxPages = 4
	opts.PaddingPx = 2
	opts.ExtrudePx = 1
	opts.TrimAlpha = true
	opts.PowerOfTwo = true
	opts.Channels = []string{ChannelNormal, ChannelEmission}

	atlas, err := PackAtlasMaxRects("hero-pbr", frames, opts)
	if err != nil {
		t.Fatalf("PackAtlasMaxRects multi-page: %v", err)
	}
	if len(atlas.Pages) < 2 {
		t.Fatalf("expected multi-page overflow (>=2 pages), got %d", len(atlas.Pages))
	}
	if atlas.Pages[0].Filename != "hero-pbr_atlas_p0.png" || atlas.Pages[1].Filename != "hero-pbr_atlas_p1.png" {
		t.Fatalf("unexpected multi-page filenames: %s, %s", atlas.Pages[0].Filename, atlas.Pages[1].Filename)
	}
	// Verify synced normal & emission channels match exact frame placement & 1px extrusion!
	f0 := atlas.Frames[0]
	p0 := atlas.Pages[f0.Page]
	if got := p0.Channels[ChannelNormal].NRGBAAt(f0.X, f0.Y); got != normColor {
		t.Fatalf("normal channel pixel at (%d,%d) = %+v, want %+v", f0.X, f0.Y, got, normColor)
	}
	if got := p0.Channels[ChannelNormal].NRGBAAt(f0.X-1, f0.Y); got != normColor {
		t.Fatalf("normal channel extruded pixel at (%d,%d) = %+v, want %+v", f0.X-1, f0.Y, got, normColor)
	}
	if got := p0.Channels[ChannelEmission].NRGBAAt(f0.X, f0.Y); got != emitColor {
		t.Fatalf("emission channel pixel at (%d,%d) = %+v, want %+v", f0.X, f0.Y, got, emitColor)
	}

	arts, err := CompilePackedAtlasExports(atlas, []string{"all"}, "res://atlases")
	if err != nil {
		t.Fatalf("CompilePackedAtlasExports multi-page: %v", err)
	}
	var hasCanvasTex, hasUnitySecondary, hasNormalMeta, hasMultiPageJSON bool
	for _, a := range arts {
		body := string(a.Data)
		if strings.HasSuffix(a.RelPath, "_atlas.tres") && strings.Contains(body, `type="CanvasTexture"`) && strings.Contains(body, "normal_texture = ExtResource") {
			hasCanvasTex = true
		}
		if strings.HasSuffix(a.RelPath, "_atlas_p0.png.meta") && strings.Contains(body, "secondarySpriteTextures:") && strings.Contains(body, "_NormalMap") && strings.Contains(body, "_EmissionMap") {
			hasUnitySecondary = true
		}
		if strings.HasSuffix(a.RelPath, "_atlas_p0_normal.png.meta") && strings.Contains(body, "textureType: 1") {
			hasNormalMeta = true
		}
		if strings.HasSuffix(a.RelPath, "_atlas.json") && strings.Contains(body, `"pages"`) && strings.Contains(body, `hero-pbr_atlas_p1_normal.png`) {
			hasMultiPageJSON = true
		}
	}
	if !hasCanvasTex || !hasUnitySecondary || !hasNormalMeta || !hasMultiPageJSON {
		t.Fatalf("missing multi-channel/multi-page engine metadata: godotCanvas=%v unitySec=%v normalMeta=%v json=%v",
			hasCanvasTex, hasUnitySecondary, hasNormalMeta, hasMultiPageJSON)
	}
}
