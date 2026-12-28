---
name: gforge-media-qa
description: Audit 2D VFX specimen craft PNGs (VFX001-VFX005 + golden SHA-256), game trailer deliverables/raw captures (TRL001-TRL005, 20 MB chat cap, loudness, Lanczos contact-sheet), and staged candidate batches via GForge CLI-first workflow, lean MCP facade, and Studio Media & VFX QA Lab.
---

# GForge Media & VFX QA

Prefer the `gforge` CLI (`--json`) for authoring, staging, and auditing; use the lean 6-tool MCP Core Facade (`gf_context`, `gf_inbox`, `gf_feedback`, `gf_audit`, `gf_deliver`, `gf_schema`) when running in a shell-less MCP client (or opt into `--profile mediaqa`). Inspect results in Studio (`/w/<slug>/media-qa`).

## Core Capabilities

- **VFX Specimen Craft Auditing (`VFX001–VFX005` + `VFX_GOLDEN`)** (`schemas/vfx-preview.v1.schema.json`):
  - `VFX001` (Coverage): Foreground pixel ratio within `[0.015, 0.94]`.
  - `VFX002` (Edge Margin): Non-VFX categories (`unit`, `structure`, `icon`) require `edgeMarginPx >= 1` (advisory `< 4 px`).
  - `VFX003` (Background Contrast): `P85(foreground luma) - background luma >= 0.08`.
  - `VFX004` (Luma Spread): `P90(foreground luma) - P10(foreground luma) >= 0.06`.
  - `VFX005` (Bright Accent Cap): Non-VFX categories keep bright pixel share (`luma >= 0.72`) `<= 0.65`.
  - `VFX_GOLDEN`: Optional SHA-256 regression check against `goldenSha256`.
- **Trailer Deliverable & Raw Capture QA (`TRL001–TRL005`)** (`schemas/trailer-manifest.v1.schema.json`, requires `ffprobe`/`ffmpeg`):
  - `TRL001`–`TRL005`: Codec/dimensions/FPS, duration tolerance, 20 MB chat size cap, AAC 48 kHz stereo + `volumedetect` loudness, and raw capture `shot_meta.json` + SFX WAV verification.
- **Pluggable Candidate Staging**: Stage screenshots, capture sheets, or trailer cuts from any local worktree, harness scratch dir, or merged repo into a configurable `--preview-store` (`cas://local`, `repo://...`, `dir://...`).

## Workflow (CLI-First + Lean MCP)

1. **Inspect workspace context & observed media**:
   - CLI: `gforge context --json` and `gforge observe --domain mediaqa --json`
   - MCP Core: `gf_context`, `gf_inbox` (`mode: "observed"`, `domain: "mediaqa"`)
2. **VFX Specimen Craft QA**:
   - CLI: `gforge vfx list --workspace <slug> --json`
   - CLI: `gforge vfx sample --workspace <slug> --id starter-vfx-preview --json`
   - CLI: `gforge vfx show starter-vfx-preview --workspace <slug> --json`
   - CLI: `gforge vfx audit starter-vfx-preview --workspace <slug> --json`
   - MCP Core: `gf_audit` (`domain: "vfx"`, `id: "starter-vfx-preview"`) (opt-in `--profile mediaqa`: `gf_mediaqa_list`, `gf_mediaqa_vfx_get`, `gf_mediaqa_vfx_audit`, `gf_mediaqa_vfx_sample`)
3. **Trailer Deliverables & Contact-Sheet QA**:
   - CLI: `gforge doctor --json` (MCP Core: `gf_schema` with `topic: "doctor"`)
   - CLI: `gforge trailer show starter-trailer --workspace <slug> --json`
   - CLI: `gforge trailer audit starter-trailer --workspace <slug> --json`
   - CLI: `gforge trailer contact-sheet <trailer.mp4> --out ./contact_sheet.png --cols 4 --rows 3 --json`
   - MCP Core: `gf_audit` (`domain: "trailer"`, `id: "starter-trailer"`) (opt-in `--profile mediaqa`: `gf_mediaqa_trailer_get`, `gf_mediaqa_trailer_audit`)
4. **Stage candidates or deliver to Studio**:
   - Stage files: `gforge stage ./captures/*.png --domain mediaqa --title "Gate review" --json` (MCP Core: `gf_deliver` with `action: "stage"`)
   - Deliver link: `gforge delivery create --workspace <slug> --domain mediaqa --target <id> --json` (MCP Core: `gf_deliver`)
   - Read feedback: `gforge review inbox --domain mediaqa --json` (MCP Core: `gf_inbox`)
