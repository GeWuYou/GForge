#!/usr/bin/env python3
"""Enforce 100% AI-Native Parity between OpenAPI operations, gforge CLI, and MCP tools.

Zero third-party dependencies (Python 3.11+ stdlib only).
"""

from __future__ import annotations

import dataclasses
import json
import pathlib
import re
import sys

ALLOWED_EXEMPTION_CATEGORIES = frozenset({"probe_only", "sse_ui_stream"})

OPENAPI_OPERATION_ID_RE = re.compile(r"^\s+operationId:\s*([A-Za-z0-9_.-]+)\s*(?:#.*)?$")
MCP_TOOL_NAME_RE = re.compile(r'\bName:\s*"(gf_[a-z0-9_]+)"')
DISPATCH_FUNC_RE = re.compile(r"\bfunc\s+DispatchCommand\b")
CASE_LINE_RE = re.compile(r"^\s*case\s+(.+):")
QUOTED_STRING_RE = re.compile(r'"([^"]+)"')


@dataclasses.dataclass(frozen=True)
class Violation:
    code: str
    target: str
    message: str


def repo_root_default() -> pathlib.Path:
    return pathlib.Path(__file__).resolve().parents[2]


def extract_openapi_operation_ids(openapi_path: pathlib.Path) -> set[str]:
    op_ids: set[str] = set()
    in_paths = False
    for raw_line in openapi_path.read_text(encoding="utf-8").splitlines():
        if raw_line and not raw_line[0].isspace():
            if raw_line.startswith("paths:"):
                in_paths = True
            elif in_paths and not raw_line.startswith("#"):
                in_paths = False
            continue
        if not in_paths:
            continue
        match = OPENAPI_OPERATION_ID_RE.match(raw_line)
        if match:
            op_ids.add(match.group(1))
    return op_ids


def extract_mcp_tool_names(mcpserver_dir: pathlib.Path) -> set[str]:
    tools: set[str] = set()
    for go_file in sorted(mcpserver_dir.glob("*.go")):
        if go_file.name.endswith("_test.go"):
            continue
        content = go_file.read_text(encoding="utf-8")
        for match in MCP_TOOL_NAME_RE.finditer(content):
            tools.add(match.group(1))
    return tools


def extract_cli_root_commands(cli_dir: pathlib.Path) -> set[str]:
    commands: set[str] = set()
    for go_file in sorted(cli_dir.glob("*.go")):
        if go_file.name.endswith("_test.go"):
            continue
        lines = go_file.read_text(encoding="utf-8").splitlines()
        in_dispatch = False
        brace_depth = 0
        seen_open = False
        for line in lines:
            if not in_dispatch:
                if DISPATCH_FUNC_RE.search(line):
                    in_dispatch = True
                    brace_depth = 0
                    seen_open = False
                else:
                    continue
            code = line.split("//", 1)[0]
            if "{" in code:
                seen_open = True
            brace_depth += code.count("{") - code.count("}")
            case_match = CASE_LINE_RE.match(code)
            if case_match:
                for cmd in QUOTED_STRING_RE.findall(case_match.group(1)):
                    commands.add(cmd)
            if seen_open and brace_depth <= 0:
                in_dispatch = False
    return commands


def check_parity(repo_root: pathlib.Path) -> list[Violation]:
    violations: list[Violation] = []
    openapi_file = repo_root / "openapi" / "openapi.yaml"
    manifest_file = repo_root / "checks" / "backend" / "ai-native-parity.json"
    mcp_dir = repo_root / "backend" / "internal" / "mcpserver"
    cli_dir = repo_root / "backend" / "internal" / "cli"

    for label, path, is_dir in [
        ("openapi", openapi_file, False),
        ("manifest", manifest_file, False),
        ("mcpserver", mcp_dir, True),
        ("cli", cli_dir, True),
    ]:
        if (is_dir and not path.is_dir()) or (not is_dir and not path.is_file()):
            return [Violation(f"{label}-missing", str(path), f"required {label} path missing")]

    manifest = json.loads(manifest_file.read_text(encoding="utf-8"))
    operations: dict[str, dict[str, str]] = manifest.get("operations", {})
    exemptions: dict[str, dict[str, str]] = manifest.get("exemptions", {})

    openapi_ops = extract_openapi_operation_ids(openapi_file)
    mcp_tools = extract_mcp_tool_names(mcp_dir)
    cli_roots = extract_cli_root_commands(cli_dir)

    op_keys = set(operations.keys())
    ex_keys = set(exemptions.keys())

    for dup in sorted(op_keys & ex_keys):
        violations.append(Violation("overlap", dup, "operation listed in both operations and exemptions"))

    covered = op_keys | ex_keys
    for missing in sorted(openapi_ops - covered):
        violations.append(Violation("missing-parity", missing, "OpenAPI operationId missing from parity manifest"))
    for stale in sorted(covered - openapi_ops):
        violations.append(Violation("stale-entry", stale, "manifest entry not found in openapi/openapi.yaml"))

    for op_id, ex in sorted(exemptions.items()):
        cat = ex.get("category", "")
        reason = ex.get("reason", "").strip()
        if cat not in ALLOWED_EXEMPTION_CATEGORIES:
            violations.append(Violation("bad-exemption-category", op_id, f"unsupported exemption category {cat!r}"))
        if not reason:
            violations.append(Violation("empty-exemption-reason", op_id, "exemption reason must be non-empty"))

    for op_id, mapping in sorted(operations.items()):
        cli_cmd = mapping.get("cli", "").strip()
        mcp_tool = mapping.get("mcp", "").strip()
        if not cli_cmd:
            violations.append(Violation("missing-cli", op_id, "mapped cli command is empty"))
        else:
            root = cli_cmd.split()[0]
            if root not in cli_roots:
                violations.append(Violation("unknown-cli-root", op_id, f"CLI root {root!r} not in DispatchCommand"))
        if not mcp_tool:
            violations.append(Violation("missing-mcp", op_id, "mapped mcp tool is empty"))
        elif mcp_tool not in mcp_tools:
            violations.append(Violation("unknown-mcp-tool", op_id, f"MCP tool {mcp_tool!r} not registered in mcpserver"))

    return violations


def main() -> int:
    root = repo_root_default()
    violations = check_parity(root)
    if violations:
        for v in violations:
            print(f"[FAIL] {v.code}: {v.target} — {v.message}", file=sys.stderr)
        return 1
    print("AI-Native Parity check PASSED (100% HTTP = CLI = MCP coverage).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
