#!/usr/bin/env bash
# Fix the Nix pnpmDeps hash in flake.nix after an npm dependency update.
# Runs as a Renovate postUpgradeTask. Self-hosted Renovate only.
# The command must match an allowedCommands pattern in the global config.
set -euo pipefail

if nix build --no-link . 2>/tmp/nix-build.log; then
  echo "nix build passed, pnpmDeps hash is current"
  exit 0
fi

hash="$(grep -E 'got:[[:space:]]+sha256-' /tmp/nix-build.log | tail -1 | sed -E 's/.*got:[[:space:]]+(sha256-[A-Za-z0-9+\/=]+).*/\1/')"
if [ -z "$hash" ]; then
  echo "nix build failed and no pnpmDeps hash found in output" >&2
  cat /tmp/nix-build.log >&2
  exit 1
fi

sed -i -E "s|(^[[:space:]]*hash = )\"sha256-[^\"]*\"|\1\"$hash\"|" flake.nix
echo "pnpmDeps hash set to $hash"
nix build --no-link .
