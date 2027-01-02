#!/usr/bin/env bash
set -euo pipefail

export HOME="${HOME:-/home/coder}"
export DATA_DIR="${DATA_DIR:-/data}"

mkdir -p "$DATA_DIR/generations" "$HOME/.local/bin"

# First boot into a fresh persistent /nix volume: seed from baked-in single-user Nix store.
if [ ! -d /nix/store ] || [ -z "$(ls -A /nix/store 2>/dev/null || true)" ]; then
  if [ -d /opt/nix-seed/store ]; then
    echo "[devdeck-nix] Seeding persistent /nix store from /opt/nix-seed..."
    cp -a /opt/nix-seed/. /nix/
    echo "[devdeck-nix] /nix seed complete."
  fi
fi

export PATH="$DATA_DIR/profile/bin:/nix/var/nix/profiles/default/bin:$HOME/.nix-profile/bin:$HOME/.local/bin:$PATH"

exec /usr/local/bin/devdeck-nix
