---
name: gforge-sprite
description: Process 2D sprites and spritesheets (chroma-key, despill, alpha bleed, double-background matting, valley slicing, row mirroring, recipes), audit S1-S5 layer integrity and walk gait, and observe nested sprite catalogs via GForge CLI-first workflow, lean MCP facade, and Studio Sprite Sandbox.
---

# GForge Sprite Sandbox

Prefer `gforge sprite`, `gforge observe`, and `gforge stage` (CLI `--json`) for sprite processing, auditing, and staging; use the lean 6-tool MCP Core Facade (`gf_context`, `gf_inbox`, `gf_feedback`, `gf_audit`, `gf_deliver`, `gf_schema`) in shell-less clients (or opt into `--profile sprite`). Inspect animations and diff vs `git HEAD` in Studio (`/w/<slug>/sprites`).

## Core Capabilities

- **Matting, Assembly & Recipes**: Chroma-keying (`green`/`magenta`) + despill + alpha bleed, two-pass Double-Background Matting, valley slicing, row splicing/mirroring, per-cell nudges, and declarative JSON `run-recipe` pipelines.
- **Layer Integrity (`S1–S5`) & Walk-Gait Audits**: Black-core leak, orphan specks, straight-cut artifacts, boundary cleanliness, dark halo check, and bipedal gait cadence.
- **Read-Only Observed Sprite Catalogs**: Observe nested sprite directories and `.aseprite` source links via `gforge.toml` v2 (`mode = "observe"`) without writing sidecar `.sheet.json` files into repository asset folders.

## Workflow (CLI-First + Lean MCP)

1. **Inspect workspace context & observed sprites**:
   - CLI: `gforge context --json` and `gforge observe --domain sprite --json`
   - MCP Core: `gf_context`, `gf_inbox` (`mode: "observed"`, `domain: "sprite"`)
2. **Process, import, adjust, or audit**:
   - CLI: `gforge sprite import ./raw_sheet.png --workspace <slug> --id hero-sheet --mode spritesheet --cols 4 --rows 4 --bleed 2 --deliver --json`
   - CLI: `gforge sprite adjust hero-sheet --workspace <slug> --offsets '{"1:2":[0,-2]}' --json`
   - CLI: `gforge sprite mirror-row hero-sheet --workspace <slug> --source-row 1 --target-name walk_left --flip horizontal --json`
   - CLI: `gforge sprite audit hero-sheet --workspace <slug> --check-dark-halo --walk-row 1 --json`
   - Standalone CLI: `process`, `spritesheet`, `double-bg-matte`, `splice-row`, `audit-layers`, `audit-walk`, `run-recipe`
   - MCP Core: `gf_audit` (`domain: "sprite"`, `id: "hero-sheet"`) (opt-in `--profile sprite`: `gf_sprite_list`, `gf_sprite_import`, `gf_sprite_get`, `gf_sprite_adjust`, `gf_sprite_mirror_row`, `gf_sprite_audit`)
3. **Stage candidates & read review feedback**:
   - CLI: `gforge stage ./out/*.png --domain sprite --title "Sprite batch" --json`
   - CLI: `gforge review inbox --domain sprite --changed --json` (MCP Core: `gf_deliver`, `gf_inbox`, `gf_feedback`)
