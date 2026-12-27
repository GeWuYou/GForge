---
name: gforge-palette
description: Extract, synthesize, audit (PAL001-PAL004), export (3D LUT, Ramp PNG, Godot .tres, Aseprite .gpl, GFramework YAML), and deliver multi-biome game color themes via the GForge CLI/MCP and Studio Palette Lab.
---

# GForge Palette Lab Workflow

Use `gforge` (CLI `--json` or MCP `gf_*` tools) to build perception-uniform, accessible multi-biome color themes from reference screenshots and hand off a live interactive Studio URL for human inspection or tweaking.

## End-to-End Workflow

1. **Ensure daemon & workspace registration**:
   - `gforge daemon status --json` (or start with `gforge daemon start`)
   - `gforge workspace register --path <game-root> --init --json` (MCP: `gf_register_workspace`)
2. **Extract OKLCH clusters from reference screenshots**:
   - `gforge palette extract <img1.png> <img2.png> --workspace <slug> --palette-id world-biomes --json` (MCP: `gf_extract_palette`)
   - Review the extracted `keyProfile`, `clusters`, and `suggestedSpec`, then refine semantic anchors (`ground`, `foliage`, `structural`, `interactive`, `hazard`, `uiSurface`, `uiText`) and atmosphere parameters.
3. **Save & verify quantitative gates (`PAL001–PAL004`)**:
   - `gforge palette save <spec.json> --workspace <slug> --json` (MCP: `gf_save_palette`)
   - `gforge palette audit world-biomes --workspace <slug> --json` (MCP: `gf_audit_palette`)
   - Fix any failing `PAL001` (figure-ground ΔL), `PAL002` (UI APCA/WCAG), `PAL003` (Brettel 3-CVD separation), or `PAL004` (chroma/area budget) before export.
4. **Compile deterministic engine assets**:
   - `gforge palette export world-biomes --workspace <slug> --targets lut,ramp,godot,aseprite,gframework --deliver --json` (MCP: `gf_export_palette`)
5. **Hand off clickable Studio review link & read human feedback**:
   - Share the returned `studioUrl` (`http://127.0.0.1:4173/w/<slug>/palette/world-biomes?delivery=<id>`) with the user.
   - On follow-up, read structured human review annotations via `gforge palette feedback-get world-biomes --workspace <slug> --json` (MCP: `gf_get_palette_feedback`).
