---
name: gforge-audio
description: Synthesize deterministic procedural and CC0 sample-layered game SFX and seamless loops (PolyBLEP, FM, Modal, Noise, Pluck, Sample), audit observed audio banks, run acoustic QA gates, and stage/export WAV variants via GForge CLI-first workflow, lean MCP facade, and Studio Audio Lab.
---

# GForge Audio Lab

Prefer `gforge audio`, `gforge observe`, `gforge stage`, and `gforge review` (CLI `--json`) for audio authoring, acoustic QA, and candidate staging. Use the lean 6-tool MCP Core Facade (`gf_context`, `gf_inbox`, `gf_feedback`, `gf_audit`, `gf_deliver`, `gf_schema`) in shell-less clients (or opt into `--profile audio`). Audition waveforms in Studio (`/w/<slug>/audio`).

## Core Capabilities

- **Pure-Go Synthesis + CC0 Sample Layering** (`schemas/audio-recipes.v1.schema.json`): `osc` (PolyBLEP), `fm`, `modal`, `noise`, `pluck`, and `sample` (WAV / zip / FFmpeg-decoded OGG/MP3/FLAC) with biquad filters, ADSR/exponential envelopes, seamless loop wrapping, and deterministic multi-variant seeding.
- **Acoustic QA Gates**: DC offset `<= 0.01`, peak ceiling `<= -0.95 dBFS` (non-silent `>= 0.005`), category RMS bands (`explosion`, `impact`, `skill`, `ui`, `loop`, `ambient`), click/loop seam continuity `<= 0.08`, and optional VFX beat sync `<= 25 ms`.
- **Observed Audio Banks & Pluggable Staging**: Inspect existing repository `audio_manifest.json` banks read-only (`mode = "observe"`) or stage scratch WAV/OGG candidates from any directory via `--preview-store` without hardcoding asset paths.

## Workflow (CLI-First + Lean MCP)

1. **Check project context & observed audio**:
   - CLI: `gforge context --json` and `gforge observe --domain audio --json`
   - MCP Core: `gf_context`, `gf_inbox` (`mode: "observed"`, `domain: "audio"`)
2. **Author or audit an Audio Recipe Pack**:
   - CLI: `gforge audio sample --workspace <slug> --id starter-sfx --json`
   - CLI: `gforge audio save <pack.json> --workspace <slug> --json`
   - CLI: `gforge audio audit starter-sfx --workspace <slug> --json`
   - MCP Core: `gf_audit` (`domain: "audio"`, `id: "starter-sfx"`) (opt-in `--profile audio`: `gf_audio_list`, `gf_audio_get`, `gf_audio_save`, `gf_audio_audit`, `gf_audio_export`)
3. **Stage candidate audio or export + deliver**:
   - Stage scratch takes: `gforge stage ./tmp/*.wav --domain audio --title "Combat SFX v2" --preview-store cas://local --json` (MCP Core: `gf_deliver` with `action: "stage"`)
   - Export managed pack: `gforge audio export starter-sfx --workspace <slug> --deliver --json`
   - Read human review notes: `gforge review inbox --domain audio --status revise --json` (MCP Core: `gf_inbox`)
