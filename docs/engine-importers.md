# Companion Engine Importer Kits & Loopback Hot-Reload Bridge

GForge bundles lightweight, zero-dependency companion importer kits for **Godot 4**, **Unity**, and **Unreal Engine** directly inside the `gforge` binary (`backend/internal/enginekits/files/`). Each kit consumes GForge's deterministic engine exports (`.tres`, `.meta`, `.sheet.json`, `.ruletile.json`, `.asset.json`, `DT_*.json`) and optionally listens on a **loopback-only** HTTP endpoint so exports refresh immediately inside the open game editor.

See [Architecture, Cross-Domain Asset Graph & Ecosystem Boundaries](architecture.md) for how engine exports fit into the workspace pipeline.

## Embedded Kits

| Engine | Default Bridge Port | Exported Files | Capabilities |
| --- | --- | --- | --- |
| `godot` | `18742` | `addons/gforge_bridge/plugin.cfg`, `addons/gforge_bridge/gforge_bridge.gd` | Godot 4 `EditorPlugin` loopback TCP HTTP server triggering `EditorInterface.get_resource_filesystem().scan()` on `POST /reload`. |
| `unity` | `18743` | `Editor/GForgeAssetPostprocessor.cs` | Unity `AssetPostprocessor` applying `*.sheet.json` (including hitboxes, hurtboxes, colliders, and frame slicing), `*.ruletile.json`, and `*.asset.json` sidecars plus a main-thread `AssetDatabase.Refresh()` loopback bridge. |
| `unreal` | N/A (Editor Python) | `Content/Python/gforge_import.py` | Unreal Editor Python script importing `DT_*.json` DataTables (`unreal.DataTableFactory`) and PNG textures via `unreal.AssetImportTask`. |

## Setup Per Engine

### Godot 4 (`addons/gforge_bridge`)

1. Export the Godot kit into your Godot project root so `addons/gforge_bridge/` sits next to `project.godot`.
2. Open **Project -> Project Settings -> Plugins** and enable **GForge Bridge**.
3. The plugin binds strictly to `127.0.0.1:18742` (override via environment variable `GFORGE_BRIDGE_PORT` or ProjectSetting `gforge/bridge/port`).
4. On `POST http://127.0.0.1:18742/reload`, the plugin invokes `EditorInterface.get_resource_filesystem().scan()` so newly written `.png`, `.tres`, `.wav`, `.fnt`, and `.import` files appear immediately.

### Unity (`Editor/GForgeAssetPostprocessor.cs`)

1. Export the Unity kit into your Unity project's `Assets/` folder (`Assets/Editor/GForgeAssetPostprocessor.cs`).
2. `GForgeAssetPostprocessor` automatically configures imported textures that have companion `*.sheet.json`, `*.atlas.json`, `*.ruletile.json`, or `*.asset.json` sidecars for crisp point-filtered sprite slicing, preserving hitbox/hurtbox/collider metadata in `TextureImporter.userData`.
3. `GForgeHotReloadBridge` (`[InitializeOnLoad]`) binds strictly to `http://127.0.0.1:18743/` (configurable via `EditorPrefs` key `GForge.BridgePort`), sets an atomic refresh flag on `POST /reload`, and executes `AssetDatabase.Refresh()` safely on Unity's main thread inside `EditorApplication.update`.

### Unreal Engine (`Content/Python/gforge_import.py`)

1. Export the Unreal kit into your Unreal project root (`Content/Python/gforge_import.py`) with the Unreal **Python Editor Script Plugin** enabled.
2. Execute inside Unreal Editor's Python console or startup automation:

```python
import gforge_import
gforge_import.import_directory("/path/to/gforge/exports", dest_root="/Game/GForge")
```

`DT_*.json` files (such as audio cue tables) are imported via `unreal.DataTableFactory` and PNG textures are imported alongside any companion `*.sheet.json` metadata.

## Loopback Hot-Reload Bridge Protocol

### Security Invariant (SSRF Protection)

`enginekits.ValidateBridgeURL` and `enginekits.NotifyHotReload` enforce a **strict loopback-only policy**:

- Allowed schemes: `http` or `https` only.
- Allowed hosts: `127.0.0.1`, `localhost`, or `[::1]` only.
- Embedded URL credentials (`user:pass@`), non-loopback LAN/cloud metadata IPs (`192.168.x.x`, `169.254.169.254`, `0.0.0.0`), and HTTP redirects are unconditionally rejected before any socket is dialed.

### HTTP Payload (`POST /reload`)

```json
{
  "workspaceSlug": "starter-workspace",
  "event": "export.completed",
  "artifacts": [
    "sprites/hero/hero.png",
    "sprites/hero/hero_frames.tres"
  ],
  "timestamp": "2026-12-29T12:00:00Z"
}
```

Healthy bridges respond with HTTP `200 OK` and `{"status":"reloading"}`. A read-only `GET /health` endpoint returns `{"status":"ok"}`.
