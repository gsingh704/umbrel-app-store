#!/usr/bin/env bash
set -u

export HOME="${HOME:-/home/coder}"
export ANDROID_HOME="${ANDROID_HOME:-$HOME/android}"
export ANDROID_SDK_ROOT="${ANDROID_SDK_ROOT:-$ANDROID_HOME}"
export JAVA_HOME="${JAVA_HOME:-/usr/lib/jvm/java-21-openjdk-amd64}"
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$HOME/.local/bin:$PATH"

mkdir -p "$ANDROID_HOME" "$HOME/workspace" "$HOME/.local/bin"

if [ ! -f "$HOME/.bashrc" ]; then
  cat > "$HOME/.bashrc" <<'EOF'
export ANDROID_HOME="${ANDROID_HOME:-$HOME/android}"
export ANDROID_SDK_ROOT="${ANDROID_SDK_ROOT:-$ANDROID_HOME}"
export JAVA_HOME="${JAVA_HOME:-/usr/lib/jvm/java-21-openjdk-amd64}"
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$HOME/.local/bin:$PATH"
alias ll='ls -la'
EOF
elif ! grep -q 'ANDROID_HOME' "$HOME/.bashrc" 2>/dev/null; then
  cat >> "$HOME/.bashrc" <<'EOF'
export ANDROID_HOME="${ANDROID_HOME:-$HOME/android}"
export ANDROID_SDK_ROOT="${ANDROID_SDK_ROOT:-$ANDROID_HOME}"
export JAVA_HOME="${JAVA_HOME:-/usr/lib/jvm/java-21-openjdk-amd64}"
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$HOME/.local/bin:$PATH"
EOF
fi

if [ ! -f "$HOME/.profile" ]; then
  cat > "$HOME/.profile" <<'EOF'
if [ -n "${BASH_VERSION:-}" ] && [ -f "$HOME/.bashrc" ]; then
  . "$HOME/.bashrc"
fi
EOF
fi

CMDLINE_DIR="$ANDROID_HOME/cmdline-tools/latest"
if [ ! -x "$CMDLINE_DIR/bin/sdkmanager" ]; then
  echo "============================================================"
  echo "  First launch: downloading Android SDK cmdline-tools..."
  echo "  Destination: $CMDLINE_DIR"
  echo "============================================================"
  TMP_DIR="$(mktemp -d)"
  ZIP_PATH="$TMP_DIR/commandlinetools.zip"
  if curl -fsSL "https://dl.google.com/android/repository/commandlinetools-linux_latest.zip" -o "$ZIP_PATH" \
     && unzip -q "$ZIP_PATH" -d "$TMP_DIR" \
     && mkdir -p "$ANDROID_HOME/cmdline-tools" \
     && rm -rf "$CMDLINE_DIR" \
     && mv "$TMP_DIR/cmdline-tools" "$CMDLINE_DIR"; then
    echo "Android cmdline-tools installed."
  else
    echo "WARNING: Failed to download Android cmdline-tools."
    echo "Retry later with: curl -fsSL https://dl.google.com/android/repository/commandlinetools-linux_latest.zip -o /tmp/clt.zip"
  fi
  rm -rf "$TMP_DIR"
  echo ""
fi

cd "$HOME/workspace" || cd "$HOME"

echo "Android Tools ready"
echo "  ANDROID_HOME = $ANDROID_HOME"
echo "  JAVA_HOME    = $JAVA_HOME"
echo "  adb          = $(adb --version 2>/dev/null | head -n1 || echo 'unavailable')"
echo "  fastboot     = $(fastboot --version 2>/dev/null | head -n1 || echo 'unavailable')"
echo "  java         = $(java -version 2>&1 | head -n1 || echo 'unavailable')"
if [ -x "$CMDLINE_DIR/bin/sdkmanager" ]; then
  echo "  sdkmanager   = ready ($CMDLINE_DIR/bin/sdkmanager)"
  echo ""
  echo "Next steps (if you need SDK platforms/build-tools):"
  echo "  sdkmanager --licenses"
  echo "  sdkmanager \"platform-tools\" \"platforms;android-35\" \"build-tools;35.0.0\""
fi
echo ""

exec /bin/bash -l
