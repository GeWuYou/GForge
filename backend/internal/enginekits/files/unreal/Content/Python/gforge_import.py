# Copyright (c) 2026 GeWuYou
# SPDX-License-Identifier: Apache-2.0
"""Unreal Editor Python importer for GForge DataTables (DT_*.json) and texture assets."""

from __future__ import annotations

import json
import pathlib
import sys
from typing import Any

try:
    import unreal
except ImportError:  # pragma: no cover - executed inside Unreal Editor Python runtime
    unreal = None  # type: ignore[assignment]


def _make_import_task(filename: str, dest_path: str, dest_name: str, factory: Any = None) -> Any:
    task = unreal.AssetImportTask()
    task.filename = filename
    task.destination_path = dest_path
    task.destination_name = dest_name
    task.replace_existing = True
    task.automated = True
    task.save = True
    if factory is not None:
        task.factory = factory
    return task


def _resolve_row_struct(json_path: pathlib.Path, default_struct_path: str) -> Any:
    struct_obj = unreal.load_object(None, default_struct_path) if default_struct_path else None
    if struct_obj is not None:
        return struct_obj
    # Fall back to Engine TableRowBase when a custom project RowStruct is not registered.
    return unreal.load_object(None, "/Script/Engine.TableRowBase")


def import_directory(
    source_dir: str,
    dest_root: str = "/Game/GForge",
    row_struct_path: str = "",
) -> dict[str, list[str]]:
    """Import GForge DT_*.json DataTables and PNG textures with companion JSON metadata."""
    if unreal is None:
        raise RuntimeError("gforge_import.py must be executed inside Unreal Editor Python.")

    root = pathlib.Path(source_dir).resolve()
    if not root.exists():
        raise FileNotFoundError(f"GForge export directory not found: {root}")

    tasks: list[Any] = []
    imported_tables: list[str] = []
    imported_textures: list[str] = []

    for dt_file in sorted(root.rglob("DT_*.json")):
        factory = unreal.DataTableFactory()
        factory.struct = _resolve_row_struct(dt_file, row_struct_path)
        rel_parent = dt_file.parent.relative_to(root).as_posix()
        dest_path = dest_root if rel_parent == "." else f"{dest_root}/{rel_parent}"
        tasks.append(_make_import_task(str(dt_file), dest_path, dt_file.stem, factory=factory))
        imported_tables.append(f"{dest_path}/{dt_file.stem}")

    for tex_file in sorted(root.rglob("*.png")):
        rel_parent = tex_file.parent.relative_to(root).as_posix()
        dest_path = dest_root if rel_parent == "." else f"{dest_root}/{rel_parent}"
        tasks.append(_make_import_task(str(tex_file), dest_path, tex_file.stem))
        imported_textures.append(f"{dest_path}/{tex_file.stem}")

        # Log companion GForge metadata sidecar if present for custom post-import scripting.
        meta_file = tex_file.with_suffix(".sheet.json")
        if meta_file.exists():
            try:
                meta = json.loads(meta_file.read_text(encoding="utf-8"))
                unreal.log(f"[GForge] Loaded sheet metadata for {tex_file.name}: {meta.get('cols')}x{meta.get('rows')}")
            except Exception as exc:  # noqa: BLE001
                unreal.log_warning(f"[GForge] Failed to parse {meta_file.name}: {exc}")

    if tasks:
        unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks(tasks)

    unreal.log(
        f"[GForge] Imported {len(imported_tables)} DataTable(s) and {len(imported_textures)} texture(s) into {dest_root}"
    )
    return {
        "datatables": imported_tables,
        "textures": imported_textures,
    }


if __name__ == "__main__":
    if len(sys.argv) < 2:
        print("Usage: gforge_import.py <gforge_export_dir> [dest_root] [row_struct_path]")
        sys.exit(2)
    src = sys.argv[1]
    dest = sys.argv[2] if len(sys.argv) > 2 else "/Game/GForge"
    row_struct = sys.argv[3] if len(sys.argv) > 3 else ""
    import_directory(src, dest_root=dest, row_struct_path=row_struct)
