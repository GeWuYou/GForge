# GForge Architecture & Ecosystem Boundaries

## Four-Pillar Game Development Ecosystem

1. **Runtime Framework**: Pure runtime libraries and thin engine rendering consumers (zero offline authoring dependencies).
2. **Project Template & Build DevOps**: Project skeleton, locked dependencies, localization, export smoke, and zero-dependency static checks.
3. **GForge (This Repository)**: Standalone offline AI-native game asset production engine (`CGO_ENABLED=0` Go 1.26 single binary + embedded React 19 Studio with 6 integrated labs + pure-Go SQLite daemon state + CLI + MCP + external plugin protocol).
4. **Orchestration & Skills**: Lightweight methodology, aesthetic gates, and multi-repository delivery workflows (external agents can consume the standalone skills in `skills/` directly via `gforge mcp install-config`).

## Six-Lab Studio & Cross-Domain Asset Graph

GForge models game asset pipelines as a connected workspace graph rather than isolated single-purpose scripts:

```mermaid
flowchart LR
    Palette["Palette Lab\nOKLCH + Hue-Shifted Ramps\n(PAL001–PAL004)"]
    UIChrome["UI Chrome Lab\n4x 9-Slice Baking\n(UIB001–UIB005)"]
    Sprite["Sprite Sandbox\nMatting + Slicing + Recipes\n(S1–S5 + Walk Gait)"]
    VFX["Media & VFX QA\nSpecimens & Trailers\n(VFX001–005 / TRL001–005)"]
    Audio["Audio Lab\nProcedural + CC0 Layering\n(Acoustic QA + Beat Sync)"]
    Portrait["Portrait Rig Lab\n2D Layered Mesh Rigs\n(Gates A/B/C/F/U/S6/G)"]
    Review["Review Inbox & Delivery Links\n(/w/<slug>/reviews + SSE)"]

    Palette -->|"paletteRef -> 7-stop uiSurface ramp"| UIChrome
    Palette -->|"biome anchors & LUT references"| Sprite
    Palette -->|"backdrop & contrast targets"| VFX
    VFX -->|"VFX beat markers"| Audio
    Palette --> Review
    UIChrome --> Review
    Sprite --> Review
    Audio --> Review
    Portrait --> Review
    VFX --> Review
```

- **Palette -> UI Chrome**: `ChromeSpec.paletteRef` (`paletteId` + `biomeId`) resolves a biome's `uiSurface` anchor directly into a balanced 7-stop Hue-Shifted Ramp for deterministic 4× 9-slice baking.
- **Palette -> Sprite / VFX**: Workspace palettes provide consistent material ramps, backdrop anchors, and LUT references alongside sprite sheets and VFX specimen previews.
- **VFX -> Audio**: Audio acoustic QA optionally verifies transient peak alignment against declared VFX beat markers (`<= 25 ms`).
- **Unified Review & Delivery Layer**: Every lab emits clickable Studio delivery deep-links (`/w/<slug>/<lab>/<id>`), supports threaded spatial/timecode annotations (`review-thread.v1.schema.json`) with optional `blockApproveOnGateFail` policy gates, and shares the workspace **Review Inbox** (`/w/<slug>/reviews`) and **Doctor** (`/doctor`).
- **Async Job Runner, Asset Graph, CAS GC & Unified CI**:
  - `internal/jobs`: persistent SQLite-backed worker pool (`audio_render`, `ui_bake`, `trailer_probe`, `trailer_contact_sheet`, `plugin_exec`) with per-job timeouts, cancellation (`DELETE /api/v1/jobs/{id}`), and live `TopicJob` SSE streaming.
  - `internal/graph`: cross-domain dependency graph indexing `palette -> uichrome`, `aseprite -> sprite`, `sample -> audio_cue`, `vfx -> audio_beat`, `spec -> export -> SOURCE.md`, and `manifest -> media` with broken-ref, stale-export, and orphan detection, paired with `gforge gc` CAS blob pruning.
  - `gforge ci`: single-command workspace asset gate runner emitting JSON, SARIF 2.1, JUnit XML, or GitHub Actions annotations with deterministic exit code `2` on gate failure.
  - `internal/realtime`: `HybridWatcher` v2 parsing `gforge.toml` `[[sources]]`, caching `watchSpec`, watching recursive subdirectories with `ENOSPC` polling fallback, adaptive DrvFS/9p polling, and debounced per-slug scoped SSE invalidations.

## Pure-Go `internal/domain/` vs `internal/adapters/` Boundary

GForge enforces a strict hexagonal boundary inside `backend/internal/`:

- **`internal/domain/` (Strictly Pure Go)**:
  - Packages: `palette`, `uichrome`, `sprite`, `audio`, `portrait`, `mediaqa`.
  - Contains all mathematical synthesis, color science, image baking, matting, mesh deformation, and quantitative QA gate evaluators.
  - **Hard architectural constraint**: zero Gin, SQL/SQLite, `os/exec`, `fsnotify`, network, or generated OpenAPI DTO imports. Every domain algorithm is deterministic, unit-testable in memory, and cross-platform (`CGO_ENABLED=0`).
- **`internal/adapters/` (Host & External Tool Boundary)**:
  - Isolates all `os/exec` subprocess invocations and host environment probing (`doctor.go` for tool discovery, `media_probe.go` for `ffprobe` stream inspection, `ffmpeg` `volumedetect`, Lanczos contact-sheet rendering, and non-WAV audio decoding).
  - Domain evaluators (`mediaqa.EvaluateTrailerManifest`, `audio.RenderPack` via `SampleLoader`) accept pre-probed structs or callbacks so external tools remain cleanly decoupled from core rules.
- **`internal/app/` (Use-Case Orchestration)**:
  - Coordinates `domain`, `workspace` (atomic file I/O + JSON Schema validation against `schemas/*.v1.schema.json`), `store` (pure-Go SQLite WAL), `adapters`, `plugin`, `selfupdate`, and `realtime` (120ms coalescing SSE + hybrid `fsnotify`/WSL2 watcher).

## CLI-First HTTP Parity & Lean MCP Core Facade

- **Single In-Process Service Core**: HTTP handlers (`internal/handler`), CLI commands (`internal/cli`), and MCP tools (`internal/mcpserver`, over both `gforge mcp` stdio and `POST /mcp` Streamable HTTP) all invoke `internal/app` directly in-process with identical validation, domain gates, and structured error semantics (`{code, message, httpStatus}`).
- **CLI-First Parity & Lean MCP Core Facade**: Every non-exempt OpenAPI `/api/v1/*` operation MUST be exposed in `gforge` CLI (`--json`). Default `gforge mcp` advertises the lean 6-tool Core Facade (`gf_context`, `gf_inbox`, `gf_feedback`, `gf_audit`, `gf_deliver`, `gf_schema`, strictly `<= 8` tools and `< 4 KB` `tools/list` schema budget, zero inline base64 payloads), while domain-specific `gf_*` tools remain opt-in via `--profile <csv>` or `--all-tools`.
- **Automated Parity Gate & `mcpExempt` Audit Trail**: `checks/backend/check_ai_native_parity.py` verifies against `checks/backend/ai-native-parity.json` that every non-exempt OpenAPI operation has a registered CLI command (`--json`) and EITHER a registered MCP tool (`gf_*`) OR an explicit `mcpExempt` entry (`{category, reason}`) for destructive, local-archive, or CLI/Studio-only workflows — rejecting silent blank MCP mappings and enforcing the `< 4 KB` Core Facade budget.
- **External Plugin Extension**: Heavy ML or third-party workflows extend both CLI and MCP dynamically via the [External Plugin Protocol](plugin-protocol.md) without adding CGO or runtime bloat to the static binary.
- **Local Loopback & Remote Bearer Security**: The managed Studio daemon ([Self-Update & Daemon](self-update.md)) defaults to strict `127.0.0.1` loopback security (`Host` anti-DNS-rebinding + same-origin checks) and supports fail-closed remote `--security-mode bearer` (`--bearer-token`, `--allowed-origins`), cross-platform OS user services (`systemd`, macOS `launchd`, Windows Scheduled Task), and hardened `--server --token` CLI transport (requiring `https://` for non-loopback hosts, rejecting HTTPS-to-HTTP redirect downgrades, and stripping `Authorization` on cross-origin redirects).
- **Color Science Details**: See [Palette Pipeline & Color Science](palette-pipeline.md) for OKLCH/OKLab math and `PAL001–PAL004` derivations.
