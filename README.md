# GForge

[中文文档 (README.zh-CN.md)](README.zh-CN.md)

**AI-native offline game development toolchain, local Studio workbench, CLI, and MCP server.**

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
gforge daemon status
gforge studio --workspace /path/to/your-game
```

See [docs/self-update.md](docs/self-update.md) for managed `systemd --user` service details, one-click Studio self-updates, shell completion (`gforge completion bash|zsh|fish|powershell`), and rollback instructions.

## Key Capabilities

- **Four-in-One Static Binary (`gforge`)**:
  - **CLI**: `gforge <domain> <action> --json` (English-first, deterministic exit codes, shell completions, 24h passive update notifier)
  - **MCP Server**: `gforge mcp` (stdio) & `POST /mcp` (Streamable HTTP, JSON-RPC 2.0 `2025-06-18`) — 100% parity with HTTP API & CLI
  - **Managed Local Studio Daemon**: `gforge daemon install-service` / `gforge studio` (`127.0.0.1:4173`, pure-Go SQLite persistence, 120ms coalescing SSE, Hybrid `fsnotify` + WSL2 polling watcher)
  - **External Plugins**: `gforge-<name>` discovery & JSON manifest protocol for heavy ML/external tools
- **Clickable Agent Delivery Links**: `gforge delivery create` returns deep-links (`http://127.0.0.1:4173/w/<slug>/palette/<id>`) so AI agents can hand off reviewable assets directly to the browser Studio for live inspection, tweaking, or feedback.
- **Palette Lab (`gforge palette`)**:
  - Reference screenshot OKLCH extraction (deterministic K-Means++, luminance key profile, semantic anchor suggestions)
  - 3/5/7/9-stop Hue-Shifted Material Ramp synthesis
  - Quantitative gates `PAL001–PAL004` (figure-ground ΔL, APCA/WCAG UI contrast, Brettel 1997 3-type colorblind simulation, chroma/area budget)
  - Deterministic exports: `32×32×32` Godot 4 3D LUT PNG, 1D/2D Palette Ramp PNG, Godot `.tres`, Aseprite `.gpl`, GFramework YAML, and SHA-256 provenance
- **Studio UX**: Bilingual (`简体中文` / `English`), Light & Dark modes with 4 curated accent presets (*Cobalt*, *Sakura*, *Astral*, *Emerald*), zero-flicker themed favicons, `⌘K` Command Palette, live SSE status indicator, and one-click verified Self-Update Dialog with release notes and automatic daemon restart.

## Palette Workflow Example

```sh
gforge doctor --json
gforge palette extract ./meadow.png --workspace /path/to/your-game --json
gforge palette audit world-biomes --workspace /path/to/your-game --json
gforge palette export world-biomes --targets lut,ramp,godot,aseprite,gframework --workspace /path/to/your-game --json
gforge delivery create --workspace /path/to/your-game --domain palette --target world-biomes --json
```

## Build from Source (Contributors)

```sh
just setup
just install-git-hooks light
just generate-api
just check
just install
```

See [docs/README.md](docs/README.md) for architecture, palette pipeline, self-update, and plugin protocol guides.

## License

Apache-2.0
