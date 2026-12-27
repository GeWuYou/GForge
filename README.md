# GForge

**AI-native offline game development toolchain, local Studio workbench, CLI, and MCP server.**

Single static binary (`CGO_ENABLED=0`, Go 1.26 + embedded React 19 SPA) designed for human-AI co-driving game asset pipelines without runtime coupling to any game engine.

## Features (v0.1 — Phase 0 + Phase 1)

- **Four-in-One Static Binary (`gforge`)**:
  - **CLI**: `gforge <domain> <action> --json` (English-first, deterministic exit codes)
  - **MCP Server**: `gforge mcp` (stdio) & `POST /mcp` (Streamable HTTP, JSON-RPC 2.0 `2025-06-18`)
  - **Local Daemon & Studio**: `gforge daemon start` + `gforge studio` (`127.0.0.1:4173`, pure-Go SQLite persistence, 120ms coalescing SSE, Hybrid `fsnotify` + WSL2 polling watcher)
  - **External Plugins**: `gforge-<name>` discovery & JSON manifest protocol for heavy ML/external tools
- **Clickable Agent Delivery Links**: `gforge delivery create` returns deep-links (`http://127.0.0.1:4173/w/<slug>/palette/<id>`) so AI agents can hand off reviewable assets directly to the browser Studio for live inspection, tweaking, or feedback.
- **Palette Lab (`gforge palette`)**:
  - Reference screenshot OKLCH extraction (deterministic K-Means++, luminance key profile, semantic anchor suggestions)
  - 3/5/7/9-stop Hue-Shifted Material Ramp synthesis
  - Quantitative gates `PAL001–PAL004` (figure-ground ΔL, APCA/WCAG UI contrast, Brettel 1997 3-type colorblind simulation, chroma/area budget)
  - Deterministic exports: `32×32×32` Godot 4 3D LUT PNG, 1D/2D Palette Ramp PNG, Godot `.tres`, Aseprite `.gpl`, GFramework YAML, and SHA-256 provenance
- **Self-Update**: `gforge update check|apply` (and Studio Update Dialog) verifies GitHub Releases + `SHA256SUMS.txt` + staged binary smoke test before atomic replacement.

## Quick Start

```bash
just setup
just generate-api
just check
just install

# Start background daemon & open Studio
gforge daemon start
gforge studio --workspace /path/to/your-game

# CLI palette workflow
gforge doctor --json
gforge palette extract ./meadow.png --workspace /path/to/your-game --json
gforge palette audit world-biomes --workspace /path/to/your-game --json
gforge palette export world-biomes --targets lut,ramp,godot,aseprite,gframework --workspace /path/to/your-game --json
gforge delivery create --workspace /path/to/your-game --domain palette --target world-biomes --json
```

## License

Apache-2.0
