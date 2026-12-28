---
name: gforge-sprite
description: Process 2D sprites and spritesheets with chroma-keying, despill, alpha bleed, double-background matting, valley slicing, row splicing/mirroring, declarative recipes, and S1-S5 layer integrity plus bipedal walk-gait audits via GForge CLI, MCP, and Studio Sprite Sandbox.
---

# GForge Sprite Sandbox

Use `gforge sprite` (CLI `--json`) or MCP `gf_sprite_*` tools to turn raw generated or hand-drawn sprites into clean, game-ready sheets with quantitative layer and animation audits in Studio (`/w/<slug>/sprites`).

## Core Capabilities

- **Matting & Cleanup**:
  - `green` / `magenta` chroma-keying with despill, isolated corner watermark cleanup, and iterative alpha bleed to eliminate dark transparent border halos.
  - Exact two-pass **Double-Background Matting** (`--black` + `--white` renders) for semi-transparent VFX, hair, and glowing edges.
- **Spritesheet Assembly & Editing**:
  - Valley-based grid slicing with `foot` or `center` anchoring and uniform standing-height normalization.
  - Row splicing (`splice-row`), horizontal/vertical row mirroring (`mirror-row`), and per-cell `[dx, dy]` nudges or frame exclusions (`adjust`).
  - **Declarative JSON Recipes** (`run-recipe`): Chain `chroma_key`, `double_bg_matte`, `spritesheet`, `splice_row`, `mirror_row`, `audit_layers`, and `audit_walk` steps reproducibly.
- **Layer Integrity Gates (`S1–S5`)**:
  - `S1`: Black-core pixel leakage (standalone or `--reference` comparison, default max `0`).
  - `S2`: Orphan floating speck pixels (default max `40 px` across components `< 24 px`).
  - `S3`: Interior straight-cut artifacts (default min cut length `>= 28 px`).
  - `S4`: Spill/watermark boundary cleanliness (enforced by despill + corner watermark removal).
  - `S5`: Dark transparent border halo (`--check-dark-halo`, resolved by `--bleed >= 2`).
- **Bipedal Walk-Gait Audit (`audit-walk`)**: Checks `torso_jitter_px <= 3.0`, `head_bob_range_px <= 10.0`, `leg_span_range_px >= 25`, `mean_adj_leg_diff >= 0.40`, `leg_lum_sign_flips <= 2`, and wide/narrow stride alternation.

## Workflow (CLI & MCP Parity)

1. **Import or scaffold into a workspace**:
   - CLI: `gforge sprite import ./raw_sheet.png --workspace <slug> --id hero-sheet --mode spritesheet --cols 4 --rows 4 --target-height 144 --anchor-mode foot --key-color green --bleed 2 --deliver --json`
   - Double-background import: `gforge sprite import --workspace <slug> --id spirit --mode double_bg_matte --black ./black.png --white ./white.png --json`
   - MCP: `gf_sprite_list`, `gf_sprite_import`, `gf_sprite_get`
2. **Refine frame alignment & mirror directional rows**:
   - CLI: `gforge sprite adjust hero-sheet --workspace <slug> --offsets '{"1:2":[0,-2]}' --exclude '3:3' --json` (MCP: `gf_sprite_adjust`)
   - CLI: `gforge sprite mirror-row hero-sheet --workspace <slug> --source-row 1 --target-name walk_left --flip horizontal --json` (MCP: `gf_sprite_mirror_row`)
3. **Audit layers (`S1–S5`) and walk gait**:
   - Workspace: `gforge sprite audit hero-sheet --workspace <slug> --check-dark-halo --walk-row 1 --json` (MCP: `gf_sprite_audit`)
   - Standalone CLI commands (no workspace required):
     - `gforge sprite process <in.png> <out.png> --key-color green --bleed 2 --json`
     - `gforge sprite spritesheet <in.png> <out.png> --cols 4 --rows 4 --json`
     - `gforge sprite double-bg-matte --black <b.png> --white <w.png> --output <out.png> --json`
     - `gforge sprite splice-row --base <sheet.png> --strip <row.png> --output <out.png> --row-index 1 --json`
     - `gforge sprite audit-layers <sheet.png> --check-dark-halo --json`
     - `gforge sprite audit-walk <sheet.png> --row-index 1 --json`
     - `gforge sprite run-recipe <recipe.json> --output-dir ./out --json`
4. **Deliver to Studio**:
   - Share `http://127.0.0.1:4173/w/<slug>/sprites/<id>` for live animation playback, onion-skinning, and review feedback.
