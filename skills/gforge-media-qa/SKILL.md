---
name: gforge-media-qa
description: Audit 2D VFX specimen craft PNGs (VFX001-VFX005 + golden SHA-256) and game trailer deliverables/raw captures (TRL001-TRL005, 20 MB chat cap, loudness, Lanczos contact-sheet) via GForge CLI, MCP, and Studio Media & VFX QA Lab.
---

# GForge Media & VFX QA

Use `gforge vfx` / `gforge trailer` (CLI `--json`) or MCP `gf_mediaqa_*` tools to enforce objective visual craft gates on VFX specimen previews and media/loudness gates on trailer deliverables, with unified inspection in Studio (`/w/<slug>/media-qa`).

## Core Capabilities

- **VFX Specimen Craft Auditing (`VFX001–VFX005` + `VFX_GOLDEN`)** (`schemas/vfx-preview.v1.schema.json`):
  - `VFX001` (Coverage): Foreground pixel ratio within `[0.015, 0.94]` (catches invisible renders and full-canvas floods).
  - `VFX002` (Edge Margin): Non-VFX categories (`unit`, `structure`, `icon`) require `edgeMarginPx >= 1` (advisory warning `< 4 px`); `vfx` category is exempt.
  - `VFX003` (Background Contrast): `P85(foreground luma) - background luma >= 0.08`.
  - `VFX004` (Luma Spread): `P90(foreground luma) - P10(foreground luma) >= 0.06` (prevents flat/muddy shading).
  - `VFX005` (Bright Accent Cap): Non-VFX categories keep bright pixel share (`luma >= 0.72`) `<= 0.65`.
  - `VFX_GOLDEN`: Optional SHA-256 regression check against `goldenSha256`.
- **Trailer Deliverable & Raw Capture QA (`TRL001–TRL005`)** (`schemas/trailer-manifest.v1.schema.json`, requires `ffprobe`/`ffmpeg` via `internal/adapters`):
  - `TRL001` (Video Stream): `h264`, `yuv420p`, exact declared width/height, FPS within `±0.5`.
  - `TRL002` (Duration): Positive duration within `±0.25 s` of target.
  - `TRL003` (File Size): Non-empty and `<= maxMb` (automatic `20.0 MB` cap for `wechat`/`chat`/`mobile` variants).
  - `TRL004` (Audio Stream & Loudness): `aac`, `48000 Hz`, stereo (`>= 2ch`), `volumedetect` mean in `[-28.0, -10.0] dB`, peak `<= -0.1 dB`.
  - `TRL005` (Raw Capture Shots): Verifies `shot_meta.json` frame count (`captured_png_count >= target_frames`) and non-silent `48000 Hz` raw SFX WAV (`wav_peak >= 0.005`).
  - **Contact-Sheet Generation**: Extracts evenly spaced frames into a Lanczos-scaled grid PNG for rapid visual review.

## Workflow (CLI & MCP Parity)

1. **VFX Specimen Craft QA**:
   - CLI: `gforge vfx sample --workspace <slug> --id starter-vfx-preview --json`
   - CLI: `gforge vfx save <vfx-manifest.json> --workspace <slug> --json`
   - CLI: `gforge vfx audit starter-vfx-preview --workspace <slug> --json`
   - MCP: `gf_mediaqa_vfx_list`, `gf_mediaqa_vfx_get`, `gf_mediaqa_vfx_save`, `gf_mediaqa_vfx_audit`
2. **Trailer Deliverables & Contact-Sheet QA**:
   - Verify `ffmpeg` / `ffprobe` availability first: `gforge doctor --json` (MCP: `gf_doctor`).
   - CLI: `gforge trailer sample --workspace <slug> --id starter-trailer --json`
   - CLI: `gforge trailer save <trailer-manifest.json> --workspace <slug> --json`
   - CLI: `gforge trailer audit starter-trailer --workspace <slug> --json`
   - CLI: `gforge trailer contact-sheet <trailer.mp4> --out ./contact_sheet.png --cols 4 --rows 3 --json`
   - MCP: `gf_mediaqa_trailer_list`, `gf_mediaqa_trailer_get`, `gf_mediaqa_trailer_save`, `gf_mediaqa_trailer_audit`, `gf_mediaqa_trailer_contact_sheet`
3. **Deliver to Studio**:
   - Create a delivery link (`gforge delivery create --workspace <slug> --domain media-qa --target <id> --json`) and open `http://127.0.0.1:4173/w/<slug>/media-qa`.
