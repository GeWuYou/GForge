---
name: gforge-palette
description: Extract OKLCH color clusters, synthesize 3/5/7/9-stop Hue-Shifted Material Ramps, audit PAL001-PAL004 gates, export 3D LUT / Ramp / Godot / Aseprite / GFramework assets, and deliver reviewable multi-biome themes via GForge CLI-first workflow, lean MCP facade, and Studio Palette Lab.
---

# GForge Palette Lab

Prefer `gforge palette` (CLI `--json`) for extraction, authoring, auditing, and export; use the lean 6-tool MCP Core Facade (`gf_context`, `gf_inbox`, `gf_feedback`, `gf_audit`, `gf_deliver`, `gf_schema`) in shell-less clients (or opt into `--profile palette`). Review themes live in Studio (`/w/<slug>/palette`).

## Core Capabilities

- **OKLCH Extraction & Hue-Shifted Ramps**: Deterministic OKLab/OKLCH K-Means++ clustering and 3/5/7/9-stop cool-shadow / warm-highlight material ramps feeding downstream UI Chrome (`paletteRef`).
- **Quantitative Gates (`PAL001–PAL004`)**: Figure-ground OKLab separation, APCA-W3 / WCAG 2.1 UI contrast, Brettel 3-type CVD simulation, and background chroma/area ceilings.
- **Deterministic Compilers**: `32×32×32` Godot 4 3D LUT PNG, 1D/2D Ramp PNG, Godot `.tres`, Aseprite `.gpl`, GFramework YAML, and SHA-256 provenance.

## Workflow (CLI-First + Lean MCP)

1. **Inspect workspace context & daemon**:
   - CLI: `gforge context --json` (auto-discovers nearest `gforge.toml`) or `gforge register --init --json`
   - MCP Core: `gf_context`
2. **Extract, save, and audit (`PAL001–PAL004`)**:
   - CLI: `gforge palette extract <ref1.png> <ref2.png> --workspace <slug> --palette-id world-biomes --json`
   - CLI: `gforge palette save <spec.json> --workspace <slug> --json`
   - CLI: `gforge palette audit world-biomes --workspace <slug> --json`
   - MCP Core: `gf_audit` (`domain: "palette"`, `id: "world-biomes"`) (opt-in `--profile palette`: `gf_list_palettes`, `gf_get_palette`, `gf_extract_palette`, `gf_save_palette`, `gf_audit_palette`, `gf_export_palette`)
3. **Export, deliver, and read feedback**:
   - CLI: `gforge palette export world-biomes --workspace <slug> --targets lut,ramp,godot,aseprite,gframework --deliver --json`
   - CLI: `gforge review inbox --domain palette --json` (MCP Core: `gf_inbox`, `gf_feedback`, `gf_deliver`)
