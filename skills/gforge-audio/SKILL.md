---
name: gforge-audio
description: Synthesize deterministic procedural and CC0 sample-layered game SFX and seamless loops (PolyBLEP, FM, Modal, Noise, Pluck, Sample), run acoustic QA gates, and export 16-bit PCM WAV variants with audio_manifest.json via GForge CLI, MCP, and Studio Audio Lab.
---

# GForge Audio Lab

Use `gforge audio` (CLI `--json`) or MCP `gf_audio_*` tools to author deterministic procedural and hybrid sample-layered game SFX/ambient packs, validate acoustic QA gates, and audition waveforms in Studio (`/w/<slug>/audio`).

## Core Capabilities

- **Pure-Go Synthesis + CC0 Sample Layering** (`schemas/audio-recipes.v1.schema.json`):
  - `osc`: Anti-aliased PolyBLEP oscillators (`sine`, `square`, `saw`, `triangle`) with `linear`, `sqrt`, or `exp` pitch sweeps.
  - `fm`: Carrier/modulator frequency modulation with decaying modulation index.
  - `modal`: Multi-partial resonant sine banks with per-partial decay, pitch drop, and delay.
  - `noise`: `white`, `pink`, and `crackle` generators with optional flutter modulation.
  - `pluck`: Karplus-Strong physical-modeling string/percussion pluck with damping and brightness.
  - `sample`: Layer CC0 `.wav` or `pack.zip::clip.wav` sources (plus `ffmpeg` decoding for `.ogg`/`.mp3`/`.flac` via `internal/adapters`).
  - Per-layer biquad filters (`lowpass`, `highpass`, `bandpass`), exponential/ADSR envelopes, and seeded multi-variant generation.
- **Seamless Loop Wrapping**: Setting `loop: true` extends tail synthesis and folds/crossfades loop boundaries for click-free ambient and engine loops.
- **Acoustic QA Gates**:
  - **DC Offset**: `<= 0.01`.
  - **Peak Ceiling & Presence**: Peak `<= -0.95 dBFS` (or pack ceiling + 0.05 dB) and non-silent (`>= 0.005` linear).
  - **Category RMS Bands (dBFS)**: `explosion` `[-24.5, -15.5]`, `impact` `[-28.5, -17.5]`, `skill` `[-29.5, -18.5]`, `ui` `[-32.5, -19.5]`, `loop` `[-34.5, -22.5]`, `ambient` `[-40.5, -25.5]`.
  - **Edge & Loop Seam Continuity**: One-shot start/end edges `<= 0.08`; looping clips wrap seam delta `<= 0.08`.
  - **Beat Sync (Optional)**: Peak impact time within `<= 25 ms` of declared VFX beat markers.
- **Deterministic Exports**: 16-bit PCM `.wav` variants + engine-facing `audio_manifest.json` (voice groups, priorities, `minIntervalMsec`, `maxConcurrentSameCue`, pitch/volume jitter, and bus routing).

## Workflow (CLI & MCP Parity)

1. **Create or save an Audio Recipe Pack**:
   - CLI: `gforge audio sample --workspace <slug> --id starter-sfx --json`
   - CLI: `gforge audio save <pack.json> --workspace <slug> --json`
   - MCP: `gf_audio_list`, `gf_audio_get`, `gf_audio_save`
2. **Audit acoustic QA gates**:
   - CLI: `gforge audio audit starter-sfx --workspace <slug> --json`
   - MCP: `gf_audio_audit`
   - Adjust layer gains, filters, envelopes, or `targetRmsDb` until `failCount == 0`.
3. **Export WAV variants + `audio_manifest.json` & deliver Studio link**:
   - CLI: `gforge audio export starter-sfx --workspace <slug> --deliver --json`
   - MCP: `gf_audio_export`
   - Share the returned `studioUrl` (`http://127.0.0.1:4173/w/<slug>/audio/starter-sfx`) for interactive waveform auditioning and review notes.
