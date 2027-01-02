#!/usr/bin/env bash
set -euo pipefail

export HOME="${HOME:-/home/coder}"
export DATA_DIR="${DATA_DIR:-/data}"

# Ensure bind-mounted directories are writable by coder (1000:1000) on first boot.
for dir in "$DATA_DIR" /nix; do
  if [ ! -d "$dir" ]; then
    sudo mkdir -p "$dir"
  fi
  if [ ! -w "$dir" ]; then
    sudo chown 1000:1000 "$dir"
  fi
done

mkdir -p "$DATA_DIR/generations" "$HOME/.local/bin"

# First boot into a fresh persistent /nix volume: seed from baked-in single-user Nix store.
if [ ! -d /nix/store ] || [ -z "$(ls -A /nix/store 2>/dev/null || true)" ]; then
  if [ -d /opt/nix-seed/store ]; then
    echo "[devdeck-nix] Seeding persistent /nix store from /opt/nix-seed..."
    cp -a /opt/nix-seed/. /nix/
    echo "[devdeck-nix] /nix seed complete."
  fi
fi

# Resolve seeded single-user Nix binary & CA bundle even when /home/coder is bind-mounted.
NIX_BIN_DIR=""
for cand in "$HOME/.nix-profile/bin" /nix/var/nix/profiles/default/bin /nix/store/*-nix-*/bin; do
  if [ -x "$cand/nix" ]; then
    NIX_BIN_DIR="$cand"
    break
  fi
done

if [ -z "${NIX_SSL_CERT_FILE:-}" ]; then
  for cert in /nix/store/*-nss-cacert-*/etc/ssl/certs/ca-bundle.crt /etc/ssl/certs/ca-certificates.crt; do
    if [ -r "$cert" ]; then
      export NIX_SSL_CERT_FILE="$cert"
      break
    fi
  done
fi

EXTRA_PATH="$DATA_DIR/profile/bin"
[ -n "$NIX_BIN_DIR" ] && EXTRA_PATH="$EXTRA_PATH:$NIX_BIN_DIR"
EXTRA_PATH="$EXTRA_PATH:$HOME/.local/bin"
export PATH="$EXTRA_PATH:$PATH"

echo "[devdeck-nix] PATH nix=$(command -v nix || echo MISSING)"

exec /usr/local/bin/devdeck-nix
