# GForge

[中文文档 (README.zh-CN.md)](README.zh-CN.md)

**AI-native offline game asset production engine, 6-lab local Studio workbench, CLI, and MCP server.**

Single static binary (`CGO_ENABLED=0`, Go 1.26 + embedded React 19 SPA) designed for human-AI co-driving game asset pipelines without runtime coupling to any game engine.

## Quick Install (Verified GitHub Release)

### Linux / macOS / WSL2

```sh
# Install verified release binary into ~/.local/bin/gforge and enable systemd --user service (Linux)
curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh -s -- --service
```

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.ps1 | iex
```

Verify installation and open Studio:

```sh
gforge version
gforge doctor
gforge daemon status
gforge studio --workspace /path/to/your-game
```

See [docs/self-update.md](docs/self-update.md) for managed `systemd --user` service details, one-click Studio self-updates, shell completion (`gforge completion bash|zsh|fish|powershell`), and rollback instructions.

## One-Step AI Agent Onboarding (MCP + Standalone Skills)

Configure `gforge` as an MCP server for your AI coding client in one command:

```sh
gforge mcp install-config --client claude       # Claude Code / Claude Desktop
gforge mcp install-config --client cursor       # Cursor
gforge mcp install-config --client antigravity  # Antigravity
gforge mcp install-config --client codex        # Codex CLI
```

GForge ships 6 standalone, product-neutral agent skills under `skills/` that any AI agent can load directly:

| Lab / Domain | CLI Surface | MCP Prefix | Studio Route | Agent Skill |
| :--- | :--- | :--- | :--- | :--- |
| **Palette Lab** | `gforge palette ...` | `gf_*_palette*` | `/w/<slug>/palette` | [gforge-palette](skills/gforge-palette/SKILL.md) |
| **UI Chrome Lab** | `gforge ui ...` | `gf_ui_*` | `/w/<slug>/ui-chrome` | [gforge-ui-chrome](skills/gforge-ui-chrome/SKILL.md) |
| **Sprite Sandbox** | `gforge sprite ...` | `gf_sprite_*` | `/w/<slug>/sprites` | [gforge-sprite](skills/gforge-sprite/SKILL.md) |
| **Audio Lab** | `gforge audio ...` | `gf_audio_*` | `/w/<slug>/audio` | [gforge-audio](skills/gforge-audio/SKILL.md) |
| **Portrait Rig Lab** | `gforge portrait ...` | `gf_portrait_*` | `/w/<slug>/portraits` | [gforge-portrait](skills/gforge-portrait/SKILL.md) |
| **Media & VFX QA** | `gforge vfx ...` / `gforge trailer ...` | `gf_mediaqa_*` | `/w/<slug>/media-qa` | [gforge-media-qa](skills/gforge-media-qa/SKILL.md) |

## Six-Lab Studio & Core Capabilities

- **Four-in-One Static Binary (`gforge`)**:
  - **CLI**: `gforge <domain> <action> --json` (English-first, deterministic exit codes, shell completions, 24h passive update notifier)
  - **MCP Server**: `gforge mcp` (stdio), `gforge mcp install-config`, and `POST /mcp` (Streamable HTTP, JSON-RPC 2.0 `2025-06-18`) — 100% parity with HTTP API & CLI
  - **Managed Local Studio Daemon**: `gforge daemon install-service` / `gforge studio` (`127.0.0.1:4173`, pure-Go SQLite persistence, 120ms coalescing SSE, Hybrid `fsnotify` + WSL2 polling watcher)
  - **External Plugins**: `gforge-<name>` discovery & JSON manifest protocol for heavy ML/external tools
- **Six Integrated Asset Production Labs**:
  1. **Palette Lab (`gforge palette`)**: Reference screenshot OKLCH extraction, 3/5/7/9-stop Hue-Shifted Material Ramps, quantitative gates `PAL001–PAL004` (figure-ground ΔL, APCA/WCAG, Brettel 3-type CVD, chroma/area budget), and deterministic 3D LUT / Ramp / Godot `.tres` / Aseprite `.gpl` / GFramework YAML exports.
  2. **UI Chrome Lab (`gforge ui`)**: 4× supersampled deterministic 9-slice procedural baking (consuming linked Palette 7-stop ramps), Lanczos-3 downsampling, `UIB001–UIB005` border/symmetry/coverage/margin gates (workspace or standalone PNG/dir), and Godot `.png.import` + `StyleBoxTexture`/`Theme` `.tres` exports.
  3. **Sprite Sandbox (`gforge sprite`)**: Green/magenta chroma-key, despill, alpha bleed, double-background matting, valley spritesheet slicing, row splice & mirror, frame adjustments, declarative JSON recipes, and `S1–S5` layer integrity + bipedal walk-gait audits.
  4. **Audio Lab (`gforge audio`)**: Pure-Go procedural synthesis (PolyBLEP, FM, Modal, Noise, Karplus-Strong Pluck) + CC0 sample layering, seamless loop wrapping, acoustic QA gates (DC offset, peak ceiling, category RMS bands, loop seam, VFX beat sync), and deterministic 16-bit PCM WAV + `audio_manifest.json` export.
  5. **Portrait Rig Lab (`gforge portrait`)**: Zero-SDK 2D layered mesh live portrait rig validation (`portrait_rig.json`) across hard Gates `A/B/C/F/U/S6` (mesh fold/stretch, seamless loop, blink lock, chest breath isolation, underlap budget, accessory host parity) and advisory Gate `G`.
  6. **Media & VFX QA (`gforge vfx`, `gforge trailer`)**: VFX specimen craft gates (`VFX001–VFX005` + golden SHA-256) and trailer deliverable QA (`TRL001–TRL005`, automatic 20 MB chat cap, loudness detection, raw shot verification, Lanczos contact-sheet generation).
- **Unified Review Inbox & Doctor**:
  - **Review Inbox (`/w/<slug>/reviews`) & Clickable Delivery Links**: `gforge delivery create` returns deep-links (`http://127.0.0.1:4173/w/<slug>/<lab>/<id>`) so AI agents hand off reviewable assets directly to Studio and read back structured human feedback via `gforge review list` (`gf_list_reviews`).
  - **Doctor (`/doctor`)**: `gforge doctor` probes installed external tools (such as `ffmpeg`/`ffprobe`), daemon health, workspaces, and `gforge-<name>` plugins.
- **Studio UX**: Bilingual (`简体中文` / `English`), Light & Dark modes with 4 curated accent presets (*Cobalt*, *Sakura*, *Astral*, *Emerald*), zero-flicker themed favicons, `⌘K` Command Palette, live SSE status indicator, and one-click verified Self-Update Dialog.

## End-to-End Example

```sh
gforge doctor --json
gforge palette extract ./meadow.png --workspace /path/to/your-game --json
gforge palette audit world-biomes --workspace /path/to/your-game --json
gforge ui sample --workspace /path/to/your-game --id forged-hud --palette-id world-biomes --json
gforge ui export forged-hud --workspace /path/to/your-game --targets all --deliver --json
gforge sprite audit-layers ./hero_sheet.png --check-dark-halo --json
gforge audio sample --workspace /path/to/your-game --id starter-sfx --json
gforge portrait sample --workspace /path/to/your-game --id starter-portrait --json
gforge vfx sample --workspace /path/to/your-game --id starter-vfx-preview --json
```

## Build from Source (Contributors)

```sh
just setup
just install-git-hooks light
just generate-api
just check
just install
```

See [docs/README.md](docs/README.md) and [docs/architecture.md](docs/architecture.md) for architecture, cross-domain asset graph, palette science, self-update, plugin protocol, and agent skill guides.

## License

Apache-2.0
