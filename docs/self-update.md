# Release Installation, Managed Daemon & Verified Self-Update

`gforge` is distributed as a static zero-dependency binary (`CGO_ENABLED=0`) with the React 19 Studio SPA embedded inside the binary, across `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, and `windows/amd64`.

---

## 1. Native One-Line Release Installation

### Linux / macOS / WSL2

Install the latest verified GitHub Release into `~/.local/bin/gforge` (verifies `release-manifest.json` + `SHA256SUMS.txt` + pre-install version smoke check):

```sh
curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh
```

Install and automatically configure + start the managed `systemd --user` service (`gforge.service`) on Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh -s -- --service
```

Optional environment overrides:
- `GFORGE_VERSION=v0.1.0` — install a specific release tag (default: `latest`)
- `GFORGE_INSTALL_DIR=$HOME/.local/bin` — target installation directory
- `GFORGE_SETUP_SERVICE=yes` — run `gforge daemon install-service` after installing
- `GITHUB_TOKEN` / `GH_TOKEN` — optional token to avoid GitHub API rate limits

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.ps1 | iex
```

---

## 2. Managed Local Studio Daemon (`systemd --user` & Standalone)

GForge Studio binds strictly to `127.0.0.1:4173` (loopback only, protected against DNS rebinding and cross-origin mutations) so both AI agents and humans can open clickable delivery deep-links at any time.

### Linux (`systemd --user`, Recommended)

```sh
gforge daemon install-service     # Writes ~/.config/systemd/user/gforge.service, reloads, enables & starts
gforge daemon status              # Reports PID, URL, version, managedBy=systemd, watched workspaces
gforge daemon restart             # Delegates cleanly to systemctl --user restart gforge.service
gforge daemon uninstall-service   # Disables, stops, and removes gforge.service
```

The generated unit sets `Restart=on-failure`, `RestartForceExitStatus=42`, and `Environment=GFORGE_MANAGED_SERVICE=systemd` so one-click Studio self-updates cleanly exit with status `42` and let `systemd` immediately start the newly replaced binary.

### macOS / Windows / Non-systemd Environments

```sh
gforge daemon start
gforge studio --workspace /path/to/your-game
gforge daemon logs
gforge daemon stop
```

Outside `systemd`, in-daemon self-updates spawn a detached handoff child (`--wait-pid <old-pid>`) before graceful shutdown so the upgraded binary seamlessly rebinds `127.0.0.1:4173`.

---

## 3. Verified Self-Update (Studio UI, CLI & MCP)

Every GitHub Release attaches `SHA256SUMS.txt`, `release-manifest.json`, and `release-manifest.json.sha256`. Before replacing the executable, GForge verifies:

1. HTTPS transport with no cross-host credential forwarding.
2. `release-manifest.json` SHA-256 checksum, schema version, and tag/version consistency (fail-closed on mismatch).
3. Platform archive SHA-256 against `SHA256SUMS.txt` (constant-time compare).
4. Staged binary smoke check (`<staged> version`) before atomic rename.
5. Automatic daemon restart (`systemd` exit 42 or standalone handoff) and Studio `/api/v1/health` reconnection banner.

### CLI Usage

```sh
gforge update check                     # Check for updates (or: gforge update --check)
gforge update apply                     # Upgrade to latest stable release & restart daemon
gforge update apply --channel beta      # Opt into beta prereleases
gforge update apply --version v0.1.0    # Pin or roll back to an explicit tag
gforge update apply --force             # Replace a local dev build with an official release
```

Aliases `gforge upgrade` and `gforge self-update` are supported alongside `gforge update`.

### Background Update Notice & Shell Completion

- **24h Passive Update Notice**: Interactive TTY CLI commands check once every 24 hours (cached in `~/.local/state/gforge/update-check.json`) and print a quiet notice to `stderr` when a newer release exists. Automatically skipped for `mcp`, `daemon`, `--json`, `CI`, non-TTY `stderr`, and local `dev` builds. Disable anytime with `GFORGE_NO_UPDATE_NOTIFIER=1`.
- **Shell Completion**:
  ```sh
  source <(gforge completion bash)   # or: zsh, fish, powershell
  ```

---

## 4. Keyless OIDC Sigstore Build-Provenance Verification

Official release archives (`*.tar.gz`, `*.zip`) and `SHA256SUMS.txt` are attested using GitHub Actions keyless OIDC Sigstore provenance (`actions/attest-build-provenance`) with no long-lived signing secrets.

Verify any downloaded release archive with the GitHub CLI (`gh`):

```sh
gh attestation verify gforge_v0.12.0_linux_amd64.tar.gz --owner GeWuYou
gh attestation verify SHA256SUMS.txt --owner GeWuYou
```

This cryptographically binds the artifact SHA-256 digest to the immutable GitHub Actions release workflow run and commit SHA in the public Sigstore transparency log.
