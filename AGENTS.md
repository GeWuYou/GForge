# AGENTS.md

Contributor and AI agent guide for `GForge` (`github.com/GeWuYou/GForge`), an AI-native offline game development toolchain, Studio workbench, CLI, and MCP server.

## Architecture Boundaries

- **Single Static Binary (`gforge`)**: Go 1.26, strictly `CGO_ENABLED=0`, serving four surfaces from one process:
  1. `gforge <domain> <action> --json` (CLI-first, English-first; supports `--server <url>`, `--token <tok>`, `--review-store <uri>`, `--preview-store <uri>`)
  2. `gforge mcp [--profile <csv>] [--all-tools]` (zero-dependency JSON-RPC 2.0 MCP server over stdio & `POST /mcp`; defaults to the lean 6-tool Core Facade `< 4 KB` schema budget with opt-in domain profiles)
  3. `gforge daemon` / `gforge studio` (local `127.0.0.1` HTTP + binary `/blobs/` ETag/Range streaming + scoped 120ms coalescing SSE + `//go:embed` React 19 SPA)
  4. `gforge-<name>` external plugin protocol (JSON manifest handshake + stdin/stdout delegation for external/ML tools)
- **OpenAPI & JSON Schemas (Single Source of Truth)**:
  - `openapi/openapi.yaml` governs `/api/v1/*`. Run `just generate-api` to regenerate `backend/internal/api/generated/api.gen.go` and `frontend/src/api/generated/schema.d.ts`. Never hand-edit generated files.
  - `schemas/*.schema.json` governs disk-persisted project configs (`gforge.toml` v1/v2 with read-only `mode = "observe"` and pluggable `ReviewStore`/`BlobStore` URIs, `biome-theme.v1`, `palette-feedback.v1`, `plugin-manifest.v1`).
- **Backend Layers (`backend/`)**:
  - `backend/cmd/gforge/`: entry point and explicit constructor assembly (`assemble.go`). Zero `init()` side effects.
  - `backend/internal/domain/`: pure Go domain math, OKLCH color science, Hue-Shifted Ramp synthesis, `PAL001–PAL004` gates, Brettel CVD simulation, and deterministic exporters. MUST NOT import Gin, generated DTOs, `database/sql`, `os/exec`, or `fsnotify`.
  - `backend/internal/workspace/`: symlink-safe workspace path jail, `gforge.toml`, atomic file writes, schema validation, and SHA-256 provenance updates.
  - `backend/internal/store/`: persistence ports and pure-Go SQLite (`modernc.org/sqlite`, WAL mode, `MaxOpenConns(1)`, forward-only embedded SQL migrations) for local daemon state (registered workspaces, delivery URLs, feedback history, audit runs, update cache).
  - `backend/internal/adapters/` & `backend/internal/plugin/`: external CLI probes (`godot`, `aseprite`, `blender`, `ffmpeg`, `resvg`, `python3`, `dotnet`) and `gforge-<name>` external plugin runner.
  - `backend/internal/realtime/`: 120ms coalescing SSE topic broker and Hybrid Watcher (`fsnotify` + WSL2 DrvFS/9p polling fallback). Close broker and stop watcher before `http.Server.Shutdown`.
  - `backend/internal/selfupdate/` & `backend/internal/daemon/`: GitHub Releases SemVer updater (`SHA256SUMS.txt` + staged smoke check + atomic swap) and daemon lifecycle/systemd unit helpers.
  - `backend/internal/app/`: unified application services shared directly in-process by HTTP handlers, CLI commands, and MCP tools.
  - `backend/internal/handler/` & `backend/internal/router/`: OpenAPI strict handlers (always unwrap `*gin.Context` to `c.Request.Context()` before SQLite calls), `127.0.0.1` `Host` & same-origin `Origin` local security middleware, `/api/v1/stream`, `/mcp`, and embedded SPA fallback.
  - `backend/internal/webui/`: `//go:embed all:dist` SPA handler. Keep the tracked placeholder `backend/internal/webui/dist/index.html` clean in Git.
- **Frontend (`frontend/`)**: React 19, TypeScript, Vite, Tailwind CSS v4, `@gewuyou/gkit-ui` v0.13.0 (Radix UI Primitives, `<WorkbenchProviders>`, `createAppearanceController` (`faviconHref`) + `viteAppearanceBootstrapPlugin`, `createLocaleRegistry`, `<AppSplitWorkbenchShell>`, `<AppCompareLightbox>`, `<MediaViewportCanvas>`, `<AppSavedViewsBar>` / `useSavedViews`, `<AppAnsiLogViewer>`, `<AppDraftToolbar>`, `<ActivityQueueDrawer>`, `<AppMeter>`, `<AppDropzone>`, `<AppCodeEditor>`, `<AppTextDiff>`, `useEventStreamInvalidation`, `useReleaseUpdateController`, paginated data table, `@gewuyou/gkit-ui/format`, shared calibrated D65 design/media tokens, and lockfile-pinned `gkit api` / `gkit ai sync` / `gkit mcp` discovery), TanStack Query, React Router v7, Zustand, Lucide React, Vitest, managed with Bun.
  - Base tokens, workbench styles, and calibrated D65 media backdrop tokens are inherited from `@gewuyou/gkit-ui/tokens.css`, `@gewuyou/gkit-ui/styles.css`, and `@gewuyou/gkit-ui/media/styles.css`, with minimal Studio layout geometry overrides in `frontend/src/styles/tokens.css`. Pure-canvas/color-math preview files are narrowly exempted in `frontend/gkit.checks.json`.
  - Local Studio adapters are indexed in `registries/frontend-shared-assets.json`; discover upstream `@gewuyou/gkit-ui` exports via the synced `GKit AI Index` below, `.agents/skills/gkit-*`, or `bun --cwd frontend x gkit api search|show`. Import standard primitives (`Button`, `Badge`, `Card`, `AppErrorBoundary`, `AppErrorFeedback`, `cn`) directly from `@gewuyou/gkit-ui`, and check existing capabilities before adding new shared primitives or table/tab chrome.
  - Frontend governance is enforced in CI via `bun run check:all` (`frontend/scripts/check-all.ts`), running `gkit-check --preset pre-build --config ./gkit.checks.json` (`bun run gkit:check:pre`: scrollbar, select-layout, skeleton, ui, theme-tokens, a11y, design-tokens with `ruleExemptFiles`, boundaries, file-size, i18n, mock-exclusion, interaction, button-layout, dialog-feedback, identifiers, browser-capability, native-overlay, utility-extraction, component-adoption, ai-sync) alongside `typecheck`, `lint`, `format:check`, and `stylelint`, followed by `vitest`, `vite build`, and `gkit-check --preset post-build --config ./gkit.checks.json` (`bun run gkit:check:post`: `performance-budget` and `mock-exclusion` with `scanDist: true`).
  - Web UI is bilingual (`zh-CN` / `en`); CLI and MCP responses stay English-first.

## AI-Native Parity (Hard Invariant)

GForge is **CLI-first with a lean MCP Core Facade**:
- Every operational `/api/v1/*` endpoint in `openapi/openapi.yaml` MUST be exposed in the `gforge` CLI (`backend/internal/cli/`, `--json` output) unless explicitly exempted (`probe_only` or `sse_ui_stream`) in `checks/backend/ai-native-parity.json`.
- Default `gforge mcp` exposes the 6-tool Core Facade (`gf_context`, `gf_inbox`, `gf_feedback`, `gf_audit`, `gf_deliver`, `gf_schema`, `<= 8` tools, `< 4 KB` `tools/list` schema budget, zero inline base64 payloads). Domain-specific MCP tools remain opt-in via `--profile <csv>` or `--all-tools`. Enforced by `just check-ai-native-parity`.

## Quality & Public Neutrality Rules

- Keep every non-generated Go source file `<= 500` physical lines (`just check-backend-size`) and frontend source files `<= 500` lines.
- Include `// Copyright (c) 2026 GeWuYou` and `// SPDX-License-Identifier: Apache-2.0` headers on repository-owned Go source files.
- Keep all code, docs, tests, issues, and commits strictly product-neutral: never reference private or downstream game titles or repositories.
- Use Conventional Commits (`<type>(<scope>): <summary>`).

- **Validation**:

Run `just check` before committing:
- `just check-api-generated`
- `just check-openapi`
- `just check-ai-native-parity`
- `just check-backend-size`
- `just check-sql-migrations`
- `just check-doc-links`
- `just test-release-scripts`
- `just lint-backend`
- `just test-backend`
- `just check-frontend`
- `just build` (and `just build-windows` for cross-compile verification)

Optional contributor hooks: `just install-git-hooks light` (or `standard`).

After `just build` or `just build-web`, restore the clean tracked placeholder before staging:
`just clean-web-embed`

<!-- gkit:ai-index:start -->
## GKit AI Index (v0.13.0)
- Package: `@gewuyou/gkit-ui` (v0.13.0, 20 subpaths)
- Mandatory discovery rule: Before hand-rolling UI components, dialogs, tables, filters, date pickers, tokens, or hooks, run `bunx gkit api search <query>`, `bunx gkit api show <Symbol>`, `bunx gkit api tokens <query>`, or `bunx gkit api recipe <id>` (or use `gkit mcp`).

| Need | Entrypoints (Subpath) | Never Hand-Roll |
| :--- | :--- | :--- |
| Responsive remote/client data tables with… | `AppDataTable, AppListPanel` (./data) | Raw <table> markup or duplicate desktop-tab… |
| Container-aware adaptive filter toolbars,… | `AppAdaptiveFilterToolbar, AppListFilterToolbar` (.… | Unbounded flex-1 search bars and ad-hoc fil… |
| Accessible server-numbered pagination foo… | `AppPagination, AppInfiniteScroll` (./primitives) | Custom prevPage/nextPage pagination buttons… |
| Toasts, inline error diagnostics, full-pa… | `ToastProvider, useToastActions` (./primitives) | Custom toast queues, ad-hoc animate-pulse p… |
| Bounded selects, searchable comboboxes, d… | `FormField, AppSelect` (./forms) | Custom calendar popovers, datetime range pr… |
| Unified application provider stack, local… | `WorkbenchProviders, WorkbenchUiProvider` (./provid… | Manual stacking of TooltipProvider, Shortcu… |
| Deterministic action menus, right-click a… | `AppActionMenu, AppContextMenu` (./primitives) | Custom pointer-position context menus or ma… |
| Accessible modal dialogs, form/paged dial… | `Dialog, DialogContent` (./overlays) | Custom fixed inset-0 backdrop modals or dra… |
| Scoped keyboard shortcuts, draft/unsaved-… | `ShortcutProvider, useCommandBindings` (./platform) | Ad-hoc keydown listeners without modal shor… |
| Zero-dependency Fetch SSE client with rec… | `connectEventStream, createEventStream` (./realtime) | Raw EventSource loops without backoff/watch… |
| Bounded viewport workbench shells, split-… | `AppWorkbenchShell, AppSplitWorkbenchShell` (./shel… | Ad-hoc sidebar/header/mobile-drawer layouts… |
| Three-layer CSS design tokens, WCAG AA/1.… | `auditThemeContrast, contrastRatio` (./theme) | Parallel color token tables outside tokens.… |
| Zoomable/pannable media canvas, split-cur… | `MediaViewportCanvas, SplitCurtainCompare` (./media) | Custom wheel-zoom/pan canvas listeners or H… |
| Accessible ECharts SVG wrapper with token… | `AppEChart, useChartPalette` (./charts) | Direct echarts.init() wrappers lacking Resi… |

### Synced GKit Skills
- `gkit-data-workbench`: `/home/gewuyou/project/GForge/.worktrees/01/.agents/skills/gkit-data-workbench/SKILL.md`
- `gkit-forms-and-overlays`: `/home/gewuyou/project/GForge/.worktrees/01/.agents/skills/gkit-forms-and-overlays/SKILL.md`
- `gkit-foundation-and-shell`: `/home/gewuyou/project/GForge/.worktrees/01/.agents/skills/gkit-foundation-and-shell/SKILL.md`
- `gkit-media-charts-and-qa`: `/home/gewuyou/project/GForge/.worktrees/01/.agents/skills/gkit-media-charts-and-qa/SKILL.md`
<!-- gkit:ai-index:end -->
