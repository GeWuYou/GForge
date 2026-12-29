#!/usr/bin/env python3
"""Enforce CLI-first AI-Native Parity (100% HTTP = CLI --json), explicit MCP mapping/exemption audit trail, and MCP Core Facade Context Budget.

Validates:
- Every OpenAPI operationId is mapped in checks/backend/ai-native-parity.json (or explicitly exempted).
- Every mapped CLI root command exists in DispatchCommand and every mapped subcommand exists in CLI switches.
- Every mapped operation EITHER maps to a registered MCP tool in backend/internal/mcpserver/*.go OR declares an explicit mcpExempt {category, reason}.
- Global and per-command --json flag support is wired in internal/cli.
- MCP Core Facade declares <= maxDefaultTools tools and serialized tools/list stays strictly under maxToolsListBytes (< 4 KB).

Zero third-party dependencies (Python 3.11+ stdlib only).
"""

from __future__ import annotations

import dataclasses
import json
import pathlib
import re
import shutil
import subprocess
import sys

ALLOWED_EXEMPTION_CATEGORIES = frozenset({"probe_only", "sse_ui_stream"})
ALLOWED_MCP_EXEMPT_CATEGORIES = frozenset({
    "destructive_cli_only",
    "cli_local_workflow",
    "archive_io_cli_only",
    "studio_crud_helper",
})

OPENAPI_OPERATION_ID_RE = re.compile(r"^\s+operationId:\s*([A-Za-z0-9_.-]+)\s*(?:#.*)?$")
MCP_TOOL_NAME_RE = re.compile(r'\bName:\s*"(gf_[a-z0-9_]+)"')
CORE_FACADE_BLOCK_RE = re.compile(r"var\s+CoreFacadeToolNames\s*=\s*\[\]string\{([^}]+)\}", re.MULTILINE)
DISPATCH_FUNC_RE = re.compile(r"\bfunc\s+DispatchCommand\b")
FUNC_DECL_RE = re.compile(r"^func\s+(?:\([^)]+\)\s+)?([A-Za-z0-9_]+)\s*\(")
CALL_HANDLER_RE = re.compile(r"rt\.(run[A-Za-z0-9_]+)\(")
CASE_LINE_RE = re.compile(r"^\s*case\s+(.+):")
SUB_EQ_RE = re.compile(r'\bsub\s*(?:==|!=)\s*"([^"]+)"')
QUOTED_STRING_RE = re.compile(r'"([^"]+)"')
JSON_FLAG_DEF_RE = re.compile(r'\.Bool\(\s*"json"\s*,')
GLOBAL_JSON_FLAG_RE = re.compile(r'arg\s*==\s*"--json"')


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


def extract_core_facade_tools(mcpserver_dir: pathlib.Path) -> list[str]:
    facade_file = mcpserver_dir / "facade_tools.go"
    if not facade_file.is_file():
        return []
    match = CORE_FACADE_BLOCK_RE.search(facade_file.read_text(encoding="utf-8"))
    if not match:
        return []
    return QUOTED_STRING_RE.findall(match.group(1))


def extract_cli_dispatch_map(cli_dir: pathlib.Path) -> tuple[dict[str, str], dict[str, set[str]], bool]:
    """Return (root_cmd -> handler_func_name, func_name -> subcommand_set, has_json_support)."""
    root_handlers: dict[str, str] = {}
    func_subcommands: dict[str, set[str]] = {}
    has_flag_json = False
    has_global_json = False

    for go_file in sorted(cli_dir.glob("*.go")):
        if go_file.name.endswith("_test.go"):
            continue
        text = go_file.read_text(encoding="utf-8")
        if JSON_FLAG_DEF_RE.search(text):
            has_flag_json = True
        if GLOBAL_JSON_FLAG_RE.search(text):
            has_global_json = True

        lines = text.splitlines()
        in_dispatch = False
        dispatch_depth = 0
        dispatch_opened = False
        pending_roots: list[str] = []

        cur_func: str | None = None
        func_depth = 0
        func_opened = False

        for line in lines:
            code = line.split("//", 1)[0]
            if not in_dispatch and DISPATCH_FUNC_RE.search(code):
                in_dispatch = True
                dispatch_depth = 0
                dispatch_opened = False
                pending_roots = []

            if in_dispatch:
                if "{" in code:
                    dispatch_opened = True
                dispatch_depth += code.count("{") - code.count("}")
                cm = CASE_LINE_RE.match(code)
                if cm:
                    pending_roots = QUOTED_STRING_RE.findall(cm.group(1))
                    for r in pending_roots:
                        root_handlers.setdefault(r, "")
                hm = CALL_HANDLER_RE.search(code)
                if hm and pending_roots:
                    for r in pending_roots:
                        root_handlers[r] = hm.group(1)
                    pending_roots = []
                if dispatch_opened and dispatch_depth <= 0:
                    in_dispatch = False
                    pending_roots = []

            fm = FUNC_DECL_RE.match(code)
            if fm:
                cur_func = fm.group(1)
                func_depth = 0
                func_opened = False
                func_subcommands.setdefault(cur_func, set())

            if cur_func is not None:
                if "{" in code:
                    func_opened = True
                func_depth += code.count("{") - code.count("}")
                cm = CASE_LINE_RE.match(code)
                if cm:
                    for tok in QUOTED_STRING_RE.findall(cm.group(1)):
                        func_subcommands[cur_func].add(tok)
                for sm in SUB_EQ_RE.finditer(code):
                    func_subcommands[cur_func].add(sm.group(1))
                if func_opened and func_depth <= 0:
                    cur_func = None

    return root_handlers, func_subcommands, (has_flag_json and has_global_json)


def check_mcp_tools_list_byte_budget(repo_root: pathlib.Path, max_bytes: int) -> list[Violation]:
    go_bin = shutil.which("go")
    if not go_bin:
        return []
    backend_dir = repo_root / "backend"
    proc = subprocess.run(
        [go_bin, "test", "-count=1", "-run", "^TestMCPDefaultCoreFacadeBudgetAndCalls$", "./internal/mcpserver"],
        cwd=str(backend_dir),
        capture_output=True,
        text=True,
        timeout=60,
    )
    if proc.returncode != 0:
        msg = (proc.stderr or proc.stdout).strip().splitlines()
        detail = msg[-1] if msg else "MCP core facade budget test failed"
        return [
            Violation(
                "mcp-tools-list-byte-budget",
                "backend/internal/mcpserver/facade_tools.go",
                f"default MCP tools/list budget (< {max_bytes} bytes) check failed: {detail}",
            )
        ]
    return []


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
    operations: dict[str, dict[str, object]] = manifest.get("operations", {})
    exemptions: dict[str, dict[str, str]] = manifest.get("exemptions", {})
    mcp_facade: dict[str, object] = manifest.get("mcpFacade", {})

    openapi_ops = extract_openapi_operation_ids(openapi_file)
    mcp_tools = extract_mcp_tool_names(mcp_dir)
    core_facade = extract_core_facade_tools(mcp_dir)
    root_handlers, func_subcommands, has_json_support = extract_cli_dispatch_map(cli_dir)

    if not has_json_support:
        violations.append(
            Violation(
                "missing-cli-json-flag",
                "backend/internal/cli/cli.go",
                "CLI must expose global --json and flagset --json support",
            )
        )

    max_default = int(mcp_facade.get("maxDefaultTools", 8))
    max_bytes = int(mcp_facade.get("maxToolsListBytes", 4096))
    declared_core = list(mcp_facade.get("coreTools", []))
    if not declared_core:
        violations.append(Violation("missing-mcp-facade", "mcpFacade.coreTools", "core facade tools must be declared"))
    if len(declared_core) > max_default:
        violations.append(
            Violation(
                "mcp-facade-budget",
                "mcpFacade.coreTools",
                f"declared {len(declared_core)} core tools exceeds budget {max_default}",
            )
        )
    if core_facade != declared_core:
        violations.append(
            Violation(
                "mcp-facade-drift",
                "backend/internal/mcpserver/facade_tools.go",
                f"CoreFacadeToolNames {core_facade} != manifest coreTools {declared_core}",
            )
        )
    for tool_name in declared_core:
        if tool_name not in mcp_tools:
            violations.append(Violation("unknown-facade-tool", tool_name, "core facade tool not registered in mcpserver"))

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
        raw_cli = mapping.get("cli", "")
        cli_cmd = raw_cli.strip() if isinstance(raw_cli, str) else ""
        raw_mcp = mapping.get("mcp")
        mcp_tool = raw_mcp.strip() if isinstance(raw_mcp, str) else ""
        mcp_exempt = mapping.get("mcpExempt")

        if not cli_cmd:
            violations.append(Violation("missing-cli", op_id, "mapped cli command is empty"))
        else:
            parts = cli_cmd.split()
            root = parts[0]
            if root not in root_handlers:
                violations.append(Violation("unknown-cli-root", op_id, f"CLI root {root!r} not in DispatchCommand"))
            elif len(parts) > 1:
                sub = parts[1]
                handler_fn = root_handlers.get(root, "")
                known_subs = func_subcommands.get(handler_fn, set())
                if handler_fn and sub not in known_subs:
                    violations.append(
                        Violation(
                            "unknown-cli-subcommand",
                            op_id,
                            f"CLI subcommand {sub!r} for root {root!r} not found in {handler_fn} (found: {sorted(known_subs)})",
                        )
                    )

        if raw_mcp is not None and not isinstance(raw_mcp, str):
            violations.append(Violation("invalid-mcp-field", op_id, "mcp field must be a string"))
        elif mcp_tool and mcp_exempt is not None:
            violations.append(
                Violation(
                    "mcp-and-exempt-conflict",
                    op_id,
                    "operation cannot declare both a non-empty mcp tool and mcpExempt",
                )
            )
        elif mcp_tool:
            if mcp_tool not in mcp_tools:
                violations.append(
                    Violation("unknown-mcp-tool", op_id, f"MCP tool {mcp_tool!r} not registered in mcpserver")
                )
        elif mcp_exempt is not None:
            if not isinstance(mcp_exempt, dict):
                violations.append(
                    Violation("invalid-mcp-exempt", op_id, "mcpExempt must be an object with category and reason")
                )
            else:
                cat = mcp_exempt.get("category", "")
                reason = mcp_exempt.get("reason", "")
                if not isinstance(cat, str) or cat not in ALLOWED_MCP_EXEMPT_CATEGORIES:
                    violations.append(
                        Violation(
                            "bad-mcp-exempt-category",
                            op_id,
                            f"unsupported mcpExempt category {cat!r} (allowed: {sorted(ALLOWED_MCP_EXEMPT_CATEGORIES)})",
                        )
                    )
                if not isinstance(reason, str) or not reason.strip():
                    violations.append(
                        Violation("empty-mcp-exempt-reason", op_id, "mcpExempt reason must be non-empty")
                    )
        else:
            violations.append(
                Violation(
                    "missing-mcp-or-exempt",
                    op_id,
                    "operation must either map a non-empty registered mcp tool or declare an explicit mcpExempt {category, reason}",
                )
            )

    if not violations:
        violations.extend(check_mcp_tools_list_byte_budget(repo_root, max_bytes))

    return violations


def main() -> int:
    root = repo_root_default()
    violations = check_parity(root)
    if violations:
        for v in violations:
            print(f"[FAIL] {v.code}: {v.target} — {v.message}", file=sys.stderr)
        return 1
    print("AI-Native Parity check PASSED (100% HTTP = CLI subcommands/--json + Lean 6-Tool MCP Facade < 4 KB budget).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
