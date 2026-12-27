# External Plugin Protocol (`gforge-<name>`)

GForge stays a single `CGO_ENABLED=0` static binary by delegating heavy external or ML workflows to standalone `gforge-<name>` executables.

## Discovery Order

1. `<workspace>/.gforge/plugins/gforge-<name>` (highest priority)
2. `~/.config/gforge/plugins/gforge-<name>`
3. Any executable on `$PATH` matching `gforge-<name>` (or `gforge-<name>.exe` on Windows)

## Manifest Handshake

Every plugin must respond to `--gforge-manifest` within 3 seconds with JSON conforming to `schemas/plugin-manifest.v1.schema.json`:

```json
{
  "schemaVersion": 1,
  "name": "example",
  "version": "0.1.0",
  "license": "MIT",
  "description": "Example external GForge plugin",
  "commands": [
    { "name": "run", "summary": "Run example command" }
  ],
  "mcpTools": [
    { "name": "gf_plugin_example_run", "description": "Invoke example plugin" }
  ]
}
```

## Execution Contract

- `gforge <plugin> <command> [args...]` passes `--workspace <root>` when a workspace is active.
- Structured JSON input is sent over `stdin`; structured JSON output is written to `stdout`; human logs go strictly to `stderr`.
