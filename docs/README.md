# GForge Documentation

## Core Guides

- [Architecture, Cross-Domain Asset Graph & Ecosystem Boundaries](architecture.md)
- [Palette Pipeline & Color Science (`PAL001–PAL004`)](palette-pipeline.md)
- [Release Installation, Managed Daemon & Self-Update](self-update.md)
- [Companion Engine Importer Kits & Loopback Hot-Reload Bridge](engine-importers.md)
- [External Plugin Protocol (`gforge-<name>`)](plugin-protocol.md)

## Standalone Agent Skills (`skills/`)

Product-neutral `SKILL.md` guides for external AI coding agents working with GForge CLI, MCP, and Studio:

- [Palette Lab (`gforge-palette`)](../skills/gforge-palette/SKILL.md) — OKLCH extraction, 3/5/7/9-stop ramps, `PAL001–PAL004`, multi-engine exports
- [UI Chrome Lab (`gforge-ui-chrome`)](../skills/gforge-ui-chrome/SKILL.md) — 4× supersampled 9-slice baking, `UIB001–UIB005`, Godot `.tres` exports
- [Sprite Sandbox (`gforge-sprite`)](../skills/gforge-sprite/SKILL.md) — chroma-key/double-bg matting, valley slicing, recipes, `S1–S5` & walk-gait QA
- [Audio Lab (`gforge-audio`)](../skills/gforge-audio/SKILL.md) — PolyBLEP/FM/Modal/Noise/Pluck + CC0 layering, acoustic QA, WAV + manifest export
- [Portrait Rig Lab (`gforge-portrait`)](../skills/gforge-portrait/SKILL.md) — zero-SDK layered mesh live portraits (`portrait_rig.json`), Gates `A/B/C/F/U/S6` & `G`
- [Media & VFX QA (`gforge-media-qa`)](../skills/gforge-media-qa/SKILL.md) — VFX craft gates (`VFX001–VFX005`) & trailer QA (`TRL001–TRL005`, contact-sheet)
