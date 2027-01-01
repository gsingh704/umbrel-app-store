#!/usr/bin/env bash
set -u

export HOME="${HOME:-/home/coder}"
export PATH="$HOME/.local/bin:$PATH"

mkdir -p "$HOME/.local/bin" "$HOME/workspace"

SETTINGS_FILE="$HOME/.gemini/antigravity-cli/settings.json"
mkdir -p "$(dirname "$SETTINGS_FILE")"
[ -f "$SETTINGS_FILE" ] || echo '{}' > "$SETTINGS_FILE"
case "${AGY_YOLO_MODE:-false}" in
  true|TRUE|1|yes|YES|on|ON)
    jq '. + {"toolPermission":"always-proceed","allowNonWorkspaceAccess":true,"artifactReviewPolicy":"always-proceed"}' \
      "$SETTINGS_FILE" > "$SETTINGS_FILE.tmp" && mv "$SETTINGS_FILE.tmp" "$SETTINGS_FILE"
    ;;
  *)
    jq 'del(.toolPermission, .allowNonWorkspaceAccess, .artifactReviewPolicy)' \
      "$SETTINGS_FILE" > "$SETTINGS_FILE.tmp" && mv "$SETTINGS_FILE.tmp" "$SETTINGS_FILE"
    ;;
esac

ENABLE_RC="${AGY_REMOTE_CONTROL:-true}"
INSTANCE_NAME="${AGY_INSTANCE_NAME:-umbrel-agy}"

rc_supervisor() {
  if [ "$ENABLE_RC" != "true" ]; then
    echo "[remote-control] disabled via AGY_REMOTE_CONTROL=${ENABLE_RC}"
    return 0
  fi

  echo "[remote-control] supervisor started (instance: ${INSTANCE_NAME})"
  while true; do
    if command -v agy >/dev/null 2>&1; then
      if agy login --status >/dev/null 2>&1; then
        status_out="$(agy remote-control status 2>/dev/null || true)"
        if ! printf '%s\n' "$status_out" | grep -qi 'status: active'; then
          echo "[remote-control] starting daemon as '${INSTANCE_NAME}'..."
          agy remote-control start --name "$INSTANCE_NAME" || true
        fi
        sleep 30
        continue
      fi
    fi
    sleep 15
  done
}

rc_supervisor &
SUPERVISOR_PID=$!

ttyd \
  -W \
  -p 7681 \
  -t "titleFixed=agy CLI" \
  -t "fontSize=15" \
  -t "disableLeaveAlert=true" \
  /usr/local/bin/start-shell.sh &
TTYD_PID=$!

cleanup() {
  kill "$TTYD_PID" "$SUPERVISOR_PID" 2>/dev/null || true
}
trap cleanup TERM INT EXIT

wait "$TTYD_PID"
