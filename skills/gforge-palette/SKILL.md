---
name: gforge-palette
description: Extract OKLCH color clusters, synthesize 3/5/7/9-stop Hue-Shifted Material Ramps, audit PAL001-PAL004 gates, export 3D LUT / Ramp / Godot / Aseprite / GFramework assets, and deliver reviewable multi-biome themes via GForge CLI, MCP, and Studio Palette Lab.
---

# GForge Palette Lab

Use `gforge palette` (CLI `--json`) or MCP `gf_*_palette*` tools to author perceptually uniform, colorblind-safe multi-biome color themes and hand off live Studio review links (`/w/<slug>/palette`).

## Core Capabilities

- **OKLCH Extraction**: Deterministic K-Means++ clustering in OKLab/OKLCH from reference PNG/JPEG/WebP screenshots with luminance key profile (`P10`/`P50`/`P90`) and candidate semantic anchors (`ground`, `foliage`, `structural`, `interactive`, `hazard`, `uiSurface`, `uiText`).
- **Hue-Shifted Material Ramps**: Synthesize 3, 5, 7, or 9 stops per anchor with cool shadow hue-shift (`255°`), warm highlight hue-shift (`85°`), and smooth highlight chroma roll-off. Ramps also feed downstream UI Chrome baking (`paletteRef`).
- **Quantitative Gates (`PAL001–PAL004`)**:
  - `PAL001`: Figure-ground lightness (`|ΔL|`) and OKLab separation between gameplay anchors and terrain.
  - `PAL002`: UI text readability via APCA-W3 (`Lc`) and WCAG 2.1 contrast ratio (`uiText` on `uiSurface`).
  - `PAL003`: Brettel 1997 / Viénot 1999 3-type colorblind simulation (Deuteranopia, Protanopia, Tritanopia).
  - `PAL004`: Background surface chroma and area-budget ceilings.
- **Deterministic Compilers**: `32×32×32` Godot 4 3D LUT PNG, 1D/2D Ramp PNG, Godot `.tres`, Aseprite `.gpl`, GFramework YAML, and SHA-256 provenance.

## Workflow (CLI & MCP Parity)

1. **Ensure daemon & workspace**:
   - CLI: `gforge daemon status --json` and `gforge workspace register --path <game-root> --init --json`
   - MCP: `gf_daemon_status`, `gf_register_workspace`
2. **Extract or scaffold a theme**:
   - CLI: `gforge palette extract <ref1.png> <ref2.png> --workspace <slug> --palette-id world-biomes --json` (or `gforge palette sample --workspace <slug> --json`)
   - MCP: `gf_extract_palette`
3. **Save & audit (`PAL001–PAL004`)**:
   - CLI: `gforge palette save <spec.json> --workspace <slug> --json`
   - CLI: `gforge palette audit world-biomes --workspace <slug> --json`
   - MCP: `gf_save_palette`, `gf_audit_palette`, `gf_list_palettes`, `gf_get_palette`
   - Resolve any failing `PAL001–PAL004` findings before export.
4. **Export & deliver Studio link**:
   - CLI: `gforge palette export world-biomes --workspace <slug> --targets lut,ramp,godot,aseprite,gframework --deliver --json`
   - MCP: `gf_export_palette`
   - Share the returned `studioUrl` (`http://127.0.0.1:4173/w/<slug>/palette/world-biomes`) for live inspection.
5. **Read structured human feedback**:
   - CLI: `gforge palette feedback-get world-biomes --workspace <slug> --json` (or `gforge review list --workspace <slug> --json`)
   - MCP: `gf_get_palette_feedback`, `gf_save_palette_feedback`, `gf_list_reviews`
