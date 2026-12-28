---
name: gforge-ui-chrome
description: Procedurally bake 4x-supersampled 9-slice UI chrome plates linked to palette ramps, audit UIB001-UIB005 border and margin gates, inspect observed 9-slice/theme assets, and export Godot .png.import and .tres themes via GForge CLI-first workflow, lean MCP facade, and Studio UI Chrome Lab.
---

# GForge UI Chrome Lab

Prefer `gforge ui` and `gforge observe` (CLI `--json`) for baking, auditing, and Godot export; use the lean 6-tool MCP Core Facade (`gf_context`, `gf_inbox`, `gf_feedback`, `gf_audit`, `gf_deliver`, `gf_schema`) in shell-less clients (or opt into `--profile uichrome`). Inspect 9-slice stretch states in Studio (`/w/<slug>/ui-chrome`).

## Core Capabilities

- **Deterministic 4× Supersampled Baking**: Chamfered corners, layered bevel lighting, horizontal mirror symmetry, seeded micro-grain, and cross-domain `paletteRef` ramp linking across `normal`, `hover`, `pressed`, and `disabled` states.
- **Quantitative Gates (`UIB001–UIB005`)**: 4-edge visibility and symmetry, interactive state consistency, vertical edge closure (`>= 90%`), scroll/viewport clipping hygiene, and 9-slice margin bounds.
- **Observed 9-Slice & Theme Inspection**: Inspect existing repository 9-slice PNGs, SVGs, and `.tres` themes read-only via `gforge.toml` v2 without mutating game files.

## Workflow (CLI-First + Lean MCP)

1. **Inspect context & observed UI chrome**:
   - CLI: `gforge context --json` and `gforge observe --domain uichrome --json`
   - MCP Core: `gf_context`, `gf_inbox` (`mode: "observed"`, `domain: "uichrome"`)
2. **Author & audit (`UIB001–UIB005`)**:
   - CLI: `gforge ui sample --workspace <slug> --id forged-hud --palette-id world-biomes --biome-id highland --json`
   - CLI: `gforge ui save <chrome-spec.json> --workspace <slug> --json`
   - CLI: `gforge ui audit forged-hud --workspace <slug> --json` (or standalone `gforge ui audit ./ui-textures/ --bg-rgb 21,23,28 --margins 12,12,12,12 --json`)
   - MCP Core: `gf_audit` (`domain: "uichrome"`, `id: "forged-hud"`) (opt-in `--profile uichrome`: `gf_ui_list`, `gf_ui_get`, `gf_ui_save`, `gf_ui_audit`, `gf_ui_export`)
3. **Export Godot assets, deliver & read feedback**:
   - CLI: `gforge ui export forged-hud --workspace <slug> --targets all --deliver --json`
   - CLI: `gforge review inbox --domain uichrome --json` (MCP Core: `gf_deliver`, `gf_inbox`, `gf_feedback`)
