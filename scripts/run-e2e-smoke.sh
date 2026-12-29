#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_PATH="${GFORGE_BIN:-${ROOT_DIR}/backend/bin/gforge}"

if [[ ! -x "${BIN_PATH}" ]]; then
  echo "gforge binary not found at ${BIN_PATH}; run 'just build' first." >&2
  exit 1
fi

TMP_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/gforge-e2e.XXXXXX")"
DATA_DIR="${TMP_ROOT}/data"
STATE_DIR="${TMP_ROOT}/state"
WS_DIR="${TMP_ROOT}/fixture-workspace"
mkdir -p "${DATA_DIR}" "${STATE_DIR}" "${WS_DIR}"

PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
BASE_URL="http://127.0.0.1:${PORT}"
SERVER_PID=""

cleanup() {
  if [[ -n "${SERVER_PID}" ]] && kill -0 "${SERVER_PID}" 2>/dev/null; then
    kill "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
  rm -rf "${TMP_ROOT}"
}
trap cleanup EXIT

export XDG_DATA_HOME="${DATA_DIR}"
export XDG_STATE_HOME="${STATE_DIR}"

"${BIN_PATH}" daemon run --foreground --port "${PORT}" >"${TMP_ROOT}/daemon.log" 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 40); do
  if curl -fsS "${BASE_URL}/api/v1/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

if ! curl -fsS "${BASE_URL}/api/v1/health" >/dev/null 2>&1; then
  echo "Timed out waiting for gforge daemon at ${BASE_URL}" >&2
  cat "${TMP_ROOT}/daemon.log" >&2 || true
  exit 1
fi

curl -fsS -X POST "${BASE_URL}/api/v1/workspaces" \
  -H "Content-Type: application/json" \
  -H "X-GForge-Client: studio" \
  -d "{\"path\":\"${WS_DIR}\",\"slug\":\"e2e-fixture\",\"name\":\"E2E Fixture Workspace\",\"engine\":\"godot4\",\"initIfMissing\":true}" >/dev/null

curl -fsS -X POST "${BASE_URL}/api/v1/workspaces/e2e-fixture/sprites/import" \
  -H "Content-Type: application/json" \
  -H "X-GForge-Client: studio" \
  -d '{"mode":"sample","id":"e2e-hero"}' >/dev/null

cd "${ROOT_DIR}/frontend"
GFORGE_E2E_URL="${BASE_URL}" GFORGE_E2E_WORKSPACE="e2e-fixture" bunx playwright test
