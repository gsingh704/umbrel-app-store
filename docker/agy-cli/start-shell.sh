#!/usr/bin/env bash
set -u

export HOME="${HOME:-/home/coder}"
export PATH="$HOME/.local/bin:$PATH"

mkdir -p "$HOME/.local/bin" "$HOME/workspace"

if [ ! -f "$HOME/.bashrc" ]; then
  cat > "$HOME/.bashrc" <<'EOF'
export PATH="$HOME/.local/bin:$PATH"
alias ll='ls -la'
EOF
elif ! grep -q '\.local/bin' "$HOME/.bashrc" 2>/dev/null; then
  printf '\nexport PATH="$HOME/.local/bin:$PATH"\n' >> "$HOME/.bashrc"
fi

if [ ! -f "$HOME/.profile" ]; then
  cat > "$HOME/.profile" <<'EOF'
if [ -n "${BASH_VERSION:-}" ] && [ -f "$HOME/.bashrc" ]; then
  . "$HOME/.bashrc"
fi
export PATH="$HOME/.local/bin:$PATH"
EOF
fi

if [ ! -x "$HOME/.local/bin/agy" ] && ! command -v agy >/dev/null 2>&1; then
  echo "============================================================"
  echo "  First launch: installing Antigravity CLI (agy)..."
  echo "============================================================"
  if curl -fsSL https://antigravity.google/cli/install.sh | bash; then
    echo ""
    echo "agy installed at $HOME/.local/bin/agy"
  else
    echo ""
    echo "WARNING: agy install failed. You can retry with:"
    echo "  curl -fsSL https://antigravity.google/cli/install.sh | bash"
  fi
  echo ""
fi

cd "$HOME/workspace" || cd "$HOME"

if command -v agy >/dev/null 2>&1; then
  echo "agy CLI ready ($(agy --version 2>/dev/null || echo 'installed'))."
  if agy login --status >/dev/null 2>&1; then
    echo "Remote Control:"
    agy remote-control status 2>/dev/null || true
    echo "Tip: Remote Control auto-starts in the background (~15s after login)."
  else
    echo "Not signed in yet. Run 'agy login' to sign in — Remote Control will auto-start afterwards."
  fi
  echo ""
fi

exec /bin/bash -l
