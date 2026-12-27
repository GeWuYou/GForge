#!/bin/sh
set -eu

# Native GForge installer for Linux, macOS, and WSL2.
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh -s -- --service
# Environment overrides:
#   GFORGE_REPO           GitHub owner/repo (default: GeWuYou/GForge)
#   GFORGE_VERSION        Release tag (e.g. v0.1.0) or "latest" (default: latest)
#   GFORGE_INSTALL_DIR    Installation directory (default: $HOME/.local/bin)
#   GFORGE_SETUP_SERVICE  "yes" | "no" | "auto" (default: no; --service sets yes)
#   GITHUB_TOKEN / GH_TOKEN Optional token to avoid GitHub API rate limits

REPO="${GFORGE_REPO:-GeWuYou/GForge}"
VERSION="${GFORGE_VERSION:-latest}"
INSTALL_DIR="${GFORGE_INSTALL_DIR:-$HOME/.local/bin}"
SETUP_SERVICE="${GFORGE_SETUP_SERVICE:-no}"
TOKEN="${GITHUB_TOKEN:-${GH_TOKEN:-}}"

for arg in "$@"; do
  case "$arg" in
    --service) SETUP_SERVICE="yes" ;;
    --no-service) SETUP_SERVICE="no" ;;
    -h|--help)
      echo "Usage: install.sh [--service | --no-service]"
      exit 0
      ;;
    *)
      echo "error: unknown option '$arg'" >&2
      exit 2
      ;;
  esac
done

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "error: required command '$1' not found" >&2
    exit 1
  fi
}

need_cmd curl
need_cmd tar

OS_RAW="$(uname -s)"
case "$OS_RAW" in
  Linux)  GOOS="linux" ;;
  Darwin) GOOS="darwin" ;;
  *)
    echo "error: unsupported OS '$OS_RAW' (supported: Linux, Darwin; on Windows use install.ps1)" >&2
    exit 1
    ;;
esac

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64)  GOARCH="amd64" ;;
  aarch64|arm64) GOARCH="arm64" ;;
  *)
    echo "error: unsupported architecture '$ARCH_RAW' (supported: amd64, arm64)" >&2
    exit 1
    ;;
esac

fetch() {
  url="$1"
  out="$2"
  if [ -n "$TOKEN" ]; then
    curl -fsSL --proto '=https' --tlsv1.2 \
      -H "Authorization: Bearer $TOKEN" \
      -H "User-Agent: gforge-installer" \
      -o "$out" "$url"
  else
    curl -fsSL --proto '=https' --tlsv1.2 \
      -H "User-Agent: gforge-installer" \
      -o "$out" "$url"
  fi
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    echo "error: neither sha256sum nor shasum found; refusing unverified install" >&2
    exit 1
  fi
}

TMPDIR_WORK="$(mktemp -d)"
trap 'rm -rf "$TMPDIR_WORK"' EXIT INT TERM

if [ "$VERSION" = "latest" ]; then
  API_URL="https://api.github.com/repos/${REPO}/releases/latest"
  META_FILE="$TMPDIR_WORK/release.json"
  fetch "$API_URL" "$META_FILE"
  TAG="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$META_FILE" | head -n 1)"
  if [ -z "$TAG" ]; then
    echo "error: could not determine latest release tag from $API_URL" >&2
    exit 1
  fi
else
  case "$VERSION" in
    v*) TAG="$VERSION" ;;
    *)  TAG="v$VERSION" ;;
  esac
fi

ASSET="gforge_${TAG}_${GOOS}_${GOARCH}.tar.gz"
BASE_DL="https://github.com/${REPO}/releases/download/${TAG}"
ARCHIVE_FILE="$TMPDIR_WORK/$ASSET"
SUMS_FILE="$TMPDIR_WORK/SHA256SUMS.txt"
MANIFEST_FILE="$TMPDIR_WORK/release-manifest.json"
MANIFEST_SHA_FILE="$TMPDIR_WORK/release-manifest.json.sha256"

echo "Installing gforge ${TAG} (${GOOS}/${GOARCH}) from ${REPO}..." >&2

# Verify release-manifest.json when published (defense in depth; fail closed on mismatch).
if fetch "${BASE_DL}/release-manifest.json" "$MANIFEST_FILE" 2>/dev/null && \
   fetch "${BASE_DL}/release-manifest.json.sha256" "$MANIFEST_SHA_FILE" 2>/dev/null; then
  EXPECTED_MANIFEST_SHA="$(awk '{print tolower($1); exit}' "$MANIFEST_SHA_FILE")"
  ACTUAL_MANIFEST_SHA="$(sha256_file "$MANIFEST_FILE" | tr '[:upper:]' '[:lower:]')"
  if [ "$ACTUAL_MANIFEST_SHA" != "$EXPECTED_MANIFEST_SHA" ]; then
    echo "error: release-manifest.json SHA-256 mismatch (expected ${EXPECTED_MANIFEST_SHA}, got ${ACTUAL_MANIFEST_SHA})" >&2
    exit 1
  fi
  if ! grep -q "\"release_tag\"[[:space:]]*:[[:space:]]*\"${TAG}\"" "$MANIFEST_FILE"; then
    echo "error: release-manifest.json tag mismatch (expected ${TAG})" >&2
    exit 1
  fi
  echo "Verified release-manifest.json (${TAG})." >&2
fi

fetch "${BASE_DL}/SHA256SUMS.txt" "$SUMS_FILE"
EXPECTED_SHA="$(awk -v name="$ASSET" '{f=$2; sub(/^\*/, "", f); sub(/^\.\//, "", f); if (f == name) {print tolower($1); exit}}' "$SUMS_FILE")"
if [ -z "$EXPECTED_SHA" ]; then
  echo "error: SHA256SUMS.txt for ${TAG} does not list ${ASSET}" >&2
  exit 1
fi

fetch "${BASE_DL}/${ASSET}" "$ARCHIVE_FILE"
ACTUAL_SHA="$(sha256_file "$ARCHIVE_FILE" | tr '[:upper:]' '[:lower:]')"
if [ "$ACTUAL_SHA" != "$EXPECTED_SHA" ]; then
  echo "error: SHA-256 mismatch for ${ASSET} (expected ${EXPECTED_SHA}, got ${ACTUAL_SHA})" >&2
  exit 1
fi

tar -xzf "$ARCHIVE_FILE" -C "$TMPDIR_WORK" gforge
if [ ! -f "$TMPDIR_WORK/gforge" ]; then
  echo "error: extracted archive did not contain gforge binary" >&2
  exit 1
fi
chmod 0755 "$TMPDIR_WORK/gforge"

if ! "$TMPDIR_WORK/gforge" version >/dev/null 2>&1; then
  echo "error: downloaded gforge binary failed version smoke check" >&2
  exit 1
fi

mkdir -p "$INSTALL_DIR"
STAGED="$INSTALL_DIR/.gforge.install.$$"
cp "$TMPDIR_WORK/gforge" "$STAGED"
chmod 0755 "$STAGED"
mv -f "$STAGED" "$INSTALL_DIR/gforge"

echo "Installed: $INSTALL_DIR/gforge"
"$INSTALL_DIR/gforge" version

if [ "$GOOS" = "linux" ]; then
  if [ "$SETUP_SERVICE" = "yes" ]; then
    "$INSTALL_DIR/gforge" daemon install-service
  elif command -v systemctl >/dev/null 2>&1 && systemctl --user is-active --quiet gforge.service 2>/dev/null; then
    echo "Restarting running gforge.service..." >&2
    systemctl --user restart gforge.service
  fi
fi

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    echo ""
    echo "Note: $INSTALL_DIR is not currently on your PATH. Add it to your shell profile:"
    echo "  export PATH=\"$INSTALL_DIR:\$PATH\""
    ;;
esac

echo ""
echo "Next steps:"
echo "  gforge daemon install-service    # Install & enable systemd --user service (Linux)"
echo "  gforge studio                    # Open GForge Studio at http://127.0.0.1:4173"
echo "  gforge update check              # Check for newer verified releases"
