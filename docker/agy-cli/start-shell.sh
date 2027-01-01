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
  if ! curl -fsSL https://antigravity.google/cli/install.sh | bash; then
    echo ""
    echo "WARNING: agy install failed. Dropping into shell so you can retry:"
    echo "  curl -fsSL https://antigravity.google/cli/install.sh | bash"
    exec /bin/bash -l
  fi
  echo ""
fi

cd "$HOME/workspace" || cd "$HOME"

AGY_ARGS=()
case "${AGY_YOLO_MODE:-false}" in
  true|TRUE|1|yes|YES|on|ON)
    AGY_ARGS+=(--dangerously-skip-permissions)
    echo "[agy] YOLO mode enabled via AGY_YOLO_MODE=${AGY_YOLO_MODE} (--dangerously-skip-permissions)"
    ;;
esac

while true; do
  agy "${AGY_ARGS[@]}"
  exit_code=$?
  echo ""
  read -r -p "agy exited (code ${exit_code}). Press Enter to relaunch agy, or type 'shell' for bash: " choice || break
  if [ "$choice" = "shell" ] || [ "$choice" = "bash" ] || [ "$choice" = "sh" ]; then
    /bin/bash -l
  fi
done
