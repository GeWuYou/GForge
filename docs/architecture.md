# GForge Architecture & Ecosystem Boundaries

## Four-Pillar Game Development Ecosystem

1. **Runtime Framework**: Pure runtime libraries and thin engine rendering consumers (zero offline authoring dependencies).
2. **Project Template & Build DevOps**: Project skeleton, locked dependencies, localization, export smoke, and zero-dependency static checks.
3. **GForge (This Repository)**: Standalone offline AI-native game creation toolchain (`CGO_ENABLED=0` Go 1.26 single binary + embedded React 19 Studio + pure-Go SQLite daemon state + CLI + MCP + external plugin protocol).
4. **Orchestration & Skills**: Lightweight methodology, aesthetic gates, and multi-repository delivery workflows.

## Internal Dependency Flow

- `internal/domain/` is strictly pure Go (zero Gin, SQL, `os/exec`, `fsnotify`, or generated OpenAPI DTOs).
- `internal/app/` orchestrates `domain`, `workspace` (atomic file I/O + JSON Schema validation), `store` (pure-Go SQLite WAL), `adapters`, `plugin`, `selfupdate`, and `realtime`.
- HTTP (`internal/handler`), CLI (`internal/cli`), and MCP (`internal/mcpserver`) all call `internal/app` directly in-process and stay 100% aligned via `checks/backend/check_ai_native_parity.py`.
- Local HTTP daemon binds strictly to `127.0.0.1` with `Host` anti-DNS-rebinding checks, same-origin mutation validation, and symlink-aware workspace root confinement.
