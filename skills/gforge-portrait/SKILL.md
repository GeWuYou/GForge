---
name: gforge-portrait
description: Author and quantitatively audit zero-SDK 2D layered mesh live portrait rigs (portrait_rig.json) against hard Gates A, B, C, F, U, S6 and advisory Gate G via GForge CLI, MCP, and Studio Portrait Rig Lab.
---

# GForge Portrait Rig Lab

Use `gforge portrait` (CLI `--json`) or MCP `gf_portrait_*` tools to validate zero-SDK 2D layered mesh live portrait rigs (`portrait_rig.json`, `schemas/portrait-rig.v1.schema.json`) and inspect live mesh deformation in Studio (`/w/<slug>/portraits`).

## Core Capabilities

- **Pure-Go Deterministic Mesh Evaluator**: Evaluates normalized UV grid meshes across full animation cycles with `rigid`, `linear`, `strand_flow`, and `spline_flow` sway modes, pin anchors (`fixedRadius` / `influenceRadius`), `chestBounce` Gaussian breathing, `motion` pendulum/float, `parentPivot` inheritance, and `blink` eye-ellipse overlays.
- **Hard QA Gates (`A`, `B`, `C`, `F`, `U`, `S6`)**:
  - **Gate A (Mesh Fold & Stretch)**: `0` flipped triangles across evaluated phases, edge stretch ratio within `[0.65, 1.35]`, and `spline_flow` stability `|amplitude| * 2π * |waveFreq| < 0.30`.
  - **Gate B (Seamless Loop)**: Positive integer `periodMult` on all periodic blocks (`sway`, `motion`, `chestBounce`, `parentPivot`, `pulse`) and wrap discontinuity `<= 1e-5 px` between `t = 0` and `t = 1`.
  - **Gate C (Blink Lock)**: Blink layers must use `sway.mode = "rigid"` (`amplitude = 0`), non-empty `eyeEllipses`, `blinkDurationSec ∈ [0.08, 0.30]`, and exact pin/motion/parentPivot parity with their target head layer.
  - **Gate F (Chest Breath Isolation)**: `breathSwell = 0`, `rx ∈ (0, 0.040]`, `ry ∈ (0, 0.038]`, and every `qa.protectedPoints` anchor displaces `< 0.2 px`.
  - **Gate U (Underlap Budget)**: Every layer with `occludedBy` must declare `underlapPx >= 1.5 × max upper-layer displacement`.
  - **Gate S6 (Accessory Host Parity)**: Every `qa.accessoryPairs` entry must match its host layer's pin root, `motion`, and `parentPivot`.
- **Advisory Gate G (Stability)**: Warns if global `camera.enabled` is true, non-background layers exceed `24`, `floatEnabled` is active on core roles (`body`/`head`/`weapon`), or head `|pendulumDeg| > 1.5°`.

## Workflow (CLI & MCP Parity)

1. **Scaffold or save a portrait rig**:
   - CLI: `gforge portrait sample --workspace <slug> --id starter-portrait --json`
   - CLI: `gforge portrait save <portrait_rig.json> --workspace <slug> --json`
   - MCP: `gf_portrait_list`, `gf_portrait_get`, `gf_portrait_save`
2. **Run full gate audit (`A/B/C/F/U/S6` + `G`)**:
   - Workspace rig: `gforge portrait audit starter-portrait --workspace <slug> --json`
   - Standalone JSON file: `gforge portrait audit ./portrait_rig.json --phases 12 --grid 12 --json`
   - MCP: `gf_portrait_audit`
   - Fix all hard gate failures and review Gate G advisories before engine export.
3. **Deliver clickable Studio inspection link**:
   - CLI: `gforge delivery create --workspace <slug> --domain portrait --target starter-portrait --json`
   - MCP: `gf_create_delivery`
   - Share `http://127.0.0.1:4173/w/<slug>/portraits/starter-portrait` for visual mesh/gate review.
