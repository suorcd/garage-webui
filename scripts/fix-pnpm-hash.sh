#!/usr/bin/env bash
# Fix the Nix pnpm version and pnpmDeps hash in flake.nix after an npm dependency update.
# Runs as a Renovate postUpgradeTask. Self-hosted Renovate only.
# The command must match an allowedCommands pattern in the global config.
set -euo pipefail

pnpm_version="$(sed -nE 's/.*"packageManager"[[:space:]]*:[[:space:]]*"pnpm@([^"]+)".*/\1/p' package.json | head -1)"
flake_version="$(sed -nE '/# renovate: datasource=npm depName=pnpm/{n;s/.*version = "([^"]+)".*/\1/p;}' flake.nix | head -1)"
if [[ -n "$pnpm_version" && "$pnpm_version" != "$flake_version" ]]; then
  echo "pnpm version in flake.nix is $flake_version, updating to $pnpm_version"
  url="https://registry.npmjs.org/pnpm/-/pnpm-${pnpm_version}.tgz"
  pnpm_hash="$(nix store prefetch-file --json "$url" | sed -nE 's/.*"hash"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p')"
  if [[ -z "$pnpm_hash" ]]; then
    echo "could not get the pnpm tarball hash for $pnpm_version" >&2
    exit 1
  fi
  sed -i -E "s|(^[[:space:]]*pnpmHash = )\"[^\"]*\"|\1\"$pnpm_hash\"|" flake.nix
  sed -i -E "/# renovate: datasource=npm depName=pnpm/{n;s|(version = )\"[^\"]*\"|\1\"$pnpm_version\"|}" flake.nix
fi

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
