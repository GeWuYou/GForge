---
name: gforge-ui-chrome
description: Procedurally bake deterministic 4x-supersampled 9-slice UI chrome plates linked to GForge palette ramps, audit UIB001-UIB005 border and margin gates on workspace specs or standalone PNGs, and export Godot .png.import and .tres themes via GForge CLI, MCP, and Studio UI Chrome Lab.
---

# GForge UI Chrome Lab

Use `gforge ui` (CLI `--json`) or MCP `gf_ui_*` tools to bake crisp procedural 9-slice UI plates, verify border/margin hygiene (`UIB001–UIB005`), and export ready-to-import Godot assets with live inspection in Studio (`/w/<slug>/ui-chrome`).

## Core Capabilities

- **Deterministic 4× Supersampled Baking**: Renders chamfered corners, layered bevel lighting, exact horizontal mirror symmetry, and seeded micro-grain at 4× resolution before Lanczos-3 downsampling.
- **Cross-Domain Palette Linking**: Bind `paletteRef: { "paletteId": "...", "biomeId": "..." }` to consume a biome's `uiSurface` 7-stop Hue-Shifted Ramp automatically instead of hardcoding hex stops.
- **Plate Kinds & Interactive States**: `panel_recessed`, `panel_elevated`, `button`, `tab`, `card`, `slot` across `normal`, `hover`, `pressed`, and `disabled` states.
- **Quantitative Gates (`UIB001–UIB005`)**:
  - `UIB001`: 4-edge visibility (mean RGB delta `>= 8.0` against backdrop) and horizontal edge symmetry (`diff <= 8.0`).
  - `UIB002`: Interactive state & semantic consistency (non-empty unique states, non-negative margins, buttons cannot use `panel_recessed`).
  - `UIB003`: Top/bottom vertical edge closure (`>= 90%` opaque pixel coverage — catches open or clipped borders).
  - `UIB004`: Scroll/viewport clipping hygiene when embedding plates inside scrollable containers.
  - `UIB005`: 9-slice margin bounds (`left + right < width`, `top + bottom < height`, non-negative).
- **Godot Exports**: Baked `.png`, matching `.png.import` (`fix_alpha_border=true`, `mipmaps/generate=false`), per-state `StyleBoxTexture` `.tres`, and a unified `Theme` `.tres`.

## Workflow (CLI & MCP Parity)

1. **Scaffold or author a UI Chrome spec**:
   - CLI: `gforge ui sample --workspace <slug> --id forged-hud --palette-id world-biomes --biome-id highland --json`
   - CLI: `gforge ui save <chrome-spec.json> --workspace <slug> --json`
   - MCP: `gf_ui_list`, `gf_ui_get`, `gf_ui_save`
2. **Run quantitative audit (`UIB001–UIB005`)**:
   - Workspace spec: `gforge ui audit forged-hud --workspace <slug> --json` (MCP: `gf_ui_audit`)
   - Standalone PNG or directory (no workspace needed):
     ```sh
     gforge ui audit ./ui-textures/ --bg-rgb 21,23,28 --margins 12,12,12,12 --json
     ```
3. **Export Godot assets & deliver Studio link**:
   - CLI: `gforge ui export forged-hud --workspace <slug> --targets all --deliver --json` (targets: `png`, `godot`, `all`)
   - MCP: `gf_ui_export`
   - Share the returned `studioUrl` (`http://127.0.0.1:4173/w/<slug>/ui-chrome/forged-hud`) and inspect review notes via `gforge review list --workspace <slug> --json` (MCP: `gf_list_reviews`).
