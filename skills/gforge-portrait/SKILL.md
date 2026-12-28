---
name: gforge-portrait
description: Author and quantitatively audit zero-SDK 2D layered mesh live portrait rigs (portrait_rig.json) against Gates A, B, C, F, U, S6 and advisory Gate G, and inspect observed cel-strip portraits via GForge CLI-first workflow, lean MCP facade, and Studio Portrait Lab.
---

# GForge Portrait Lab

Prefer `gforge portrait` and `gforge observe` (CLI `--json`) for authoring and quantitative audits; use the lean 6-tool MCP Core Facade (`gf_context`, `gf_inbox`, `gf_feedback`, `gf_audit`, `gf_deliver`, `gf_schema`) in shell-less clients (or opt into `--profile portrait`). Inspect rigs and observed cel-strip portraits in Studio (`/w/<slug>/portraits`).

## Core Capabilities

- **Pure-Go Deterministic Mesh Evaluator**: Evaluates normalized UV grids across animation phases (`rigid`, `linear`, `strand_flow`, `spline_flow`, `chestBounce`, `motion`, `parentPivot`, `blink`).
- **Hard QA Gates (`A`, `B`, `C`, `F`, `U`, `S6`) + Advisory Gate `G`**: Fold/stretch, seamless loop wrap, blink lock, chest breath isolation, underlap budget (`>= 1.5×` displacement), and accessory host parity.
- **Observed Cel-Strip Portraits**: Read-only inspection of frame-based portrait strips (`portrait_anim.json` + `master_ref.png`) declared in `gforge.toml` v2 without imposing Live2D mesh rigs.

## Workflow (CLI-First + Lean MCP)

1. **Inspect workspace context & portraits**:
   - CLI: `gforge context --json` and `gforge observe --domain portrait --json`
   - MCP Core: `gf_context`, `gf_inbox` (`mode: "observed"`, `domain: "portrait"`)
2. **Author and audit a mesh rig (`A/B/C/F/U/S6` + `G`)**:
   - CLI: `gforge portrait sample --workspace <slug> --id starter-portrait --json`
   - CLI: `gforge portrait save <portrait_rig.json> --workspace <slug> --json`
   - CLI: `gforge portrait audit starter-portrait --workspace <slug> --json` (or standalone `./portrait_rig.json`)
   - MCP Core: `gf_audit` (`domain: "portrait"`, `id: "starter-portrait"`) (opt-in `--profile portrait`: `gf_portrait_list`, `gf_portrait_get`, `gf_portrait_save`, `gf_portrait_audit`)
3. **Deliver Studio link & read verdicts**:
   - CLI: `gforge delivery create --workspace <slug> --domain portrait --target starter-portrait --json`
   - CLI: `gforge review inbox --domain portrait --json` (MCP Core: `gf_deliver`, `gf_inbox`, `gf_feedback`)
