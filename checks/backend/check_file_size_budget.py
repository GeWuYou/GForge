#!/usr/bin/env python3
"""Enforce <= 500 physical lines on non-generated backend Go source files."""

from __future__ import annotations

import pathlib
import sys

MAX_LINES = 500
MAX_TEST_LINES = 800


def main() -> int:
    root = pathlib.Path(__file__).resolve().parents[2]
    backend_dir = root / "backend"
    violations: list[tuple[str, int, int]] = []

    for go_file in sorted(backend_dir.rglob("*.go")):
        rel = go_file.relative_to(root).as_posix()
        if "/generated/" in rel or rel.endswith(".gen.go"):
            continue
        lines = len(go_file.read_text(encoding="utf-8").splitlines())
        limit = MAX_TEST_LINES if rel.endswith("_test.go") else MAX_LINES
        if lines > limit:
            violations.append((rel, lines, limit))

    if violations:
        for rel, lines, limit in violations:
            print(f"[FAIL] {rel}: {lines} lines exceeds limit of {limit}", file=sys.stderr)
        return 1

    print("Backend Go file-size budget PASSED.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
