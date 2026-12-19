#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
APP_SRC="${SCRIPT_DIR}/AgyConnect.app"
BIN_SRC="${SCRIPT_DIR}/agyconnect"
TMP_STAGE=""
cleanup() {
  if [ -n "$TMP_STAGE" ] && [ -d "$TMP_STAGE" ]; then
    rm -rf "$TMP_STAGE"
  fi
}
trap cleanup EXIT

if [ ! -d "$APP_SRC" ] && [ ! -f "$BIN_SRC" ]; then
  echo "Error: Neither AgyConnect.app nor agyconnect binary found next to Install-Mac.command"
  read -r -p "Press Enter to close..."
  exit 1
fi

echo "==> Removing macOS Gatekeeper quarantine attributes..."
xattr -cr "$SCRIPT_DIR" 2>/dev/null || true

# Stop any previously running AgyConnect instances so the new version takes over cleanly
if pgrep -x agyconnect >/dev/null 2>&1; then
  echo "==> Stopping previously running AgyConnect..."
  pkill -x agyconnect 2>/dev/null || true
  for _ in {1..20}; do
    if ! pgrep -x agyconnect >/dev/null 2>&1; then
      break
    fi
    sleep 0.1
  done
  pkill -9 -x agyconnect 2>/dev/null || true
fi

if [ ! -d "$APP_SRC" ]; then
  TMP_STAGE="$(mktemp -d)"
  APP_SRC="${TMP_STAGE}/AgyConnect.app"
  if [ -x "${SCRIPT_DIR}/build-app.sh" ]; then
    "${SCRIPT_DIR}/build-app.sh" "$BIN_SRC" "${SCRIPT_DIR}/icon.icns" "$APP_SRC" "2.0.0"
  else
    mkdir -p "${APP_SRC}/Contents/MacOS" "${APP_SRC}/Contents/Resources"
    cp -f "$BIN_SRC" "${APP_SRC}/Contents/MacOS/agyconnect"
    chmod +x "${APP_SRC}/Contents/MacOS/agyconnect"
    if [ -f "${SCRIPT_DIR}/icon.icns" ]; then
      cp -f "${SCRIPT_DIR}/icon.icns" "${APP_SRC}/Contents/Resources/AgyConnect.icns"
    fi
    cat > "${APP_SRC}/Contents/Info.plist" << 'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleExecutable</key>
  <string>AgyConnectLauncher</string>
  <key>CFBundleIdentifier</key>
  <string>com.agyconnect.app</string>
  <key>CFBundleName</key>
  <string>AgyConnect</string>
  <key>CFBundleDisplayName</key>
  <string>AgyConnect</string>
  <key>CFBundleIconFile</key>
  <string>AgyConnect</string>
  <key>CFBundleVersion</key>
  <string>2.0.0</string>
  <key>CFBundleShortVersionString</key>
  <string>2.0.0</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>LSMinimumSystemVersion</key>
  <string>11.0</string>
  <key>LSUIElement</key>
  <true/>
</dict>
</plist>
PLIST
    cat > "${APP_SRC}/Contents/MacOS/AgyConnectLauncher" << 'LAUNCHER'
#!/usr/bin/env bash
set -euo pipefail
MACOS_DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="${MACOS_DIR}/agyconnect"
UI_URL="http://127.0.0.1:8990"
STAMP_DIR="${HOME}/.config/agy-proxy"
STAMP_FILE="${STAMP_DIR}/app.stamp"
PID_FILE="${STAMP_DIR}/instance.pid"
CUR_STAMP="$(stat -f '%i:%m' "$BIN" 2>/dev/null || echo '')"
PREV_STAMP="$(cat "$STAMP_FILE" 2>/dev/null || echo '')"
if [ -n "$CUR_STAMP" ] && [ "$CUR_STAMP" = "$PREV_STAMP" ] && curl -sf --max-time 1 "${UI_URL}/" >/dev/null 2>&1; then
  if [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE" 2>/dev/null || echo 0)" 2>/dev/null; then
    OPEN_URL="$UI_URL"
    if [ -f "${STAMP_DIR}/ui.url" ]; then
      SAVED_URL="$(cat "${STAMP_DIR}/ui.url" 2>/dev/null || echo '')"
      [ -n "$SAVED_URL" ] && OPEN_URL="$SAVED_URL"
    fi
    open "$OPEN_URL"
    exit 0
  fi
fi
if [ "$CUR_STAMP" != "$PREV_STAMP" ] && pgrep -x agyconnect >/dev/null 2>&1; then
  pkill -x agyconnect 2>/dev/null || true
  for _ in {1..20}; do
    pgrep -x agyconnect >/dev/null 2>&1 || break
    sleep 0.1
  done
  pkill -9 -x agyconnect 2>/dev/null || true
elif [ -f "$PID_FILE" ]; then
  OLD_PID="$(cat "$PID_FILE" 2>/dev/null || echo '')"
  if [ -n "$OLD_PID" ] && kill -0 "$OLD_PID" 2>/dev/null; then
    kill "$OLD_PID" 2>/dev/null || true
    for _ in {1..15}; do
      kill -0 "$OLD_PID" 2>/dev/null || break
      sleep 0.1
    done
  fi
fi
mkdir -p "$STAMP_DIR"
[ -n "$CUR_STAMP" ] && printf '%s' "$CUR_STAMP" > "$STAMP_FILE"
nohup "$BIN" </dev/null >/dev/null 2>&1 &
for _ in {1..30}; do
  curl -sf --max-time 1 "${UI_URL}/" >/dev/null 2>&1 && exit 0
  sleep 0.25
done
LAUNCHER
    chmod +x "${APP_SRC}/Contents/MacOS/AgyConnectLauncher"
  fi
fi

# Install to /Applications/AgyConnect.app (standard macOS Applications folder), replacing any previous version atomically
install_app_bundle() {
  local src="$1"
  local dst="$2"
  local use_sudo="$3"
  local parent
  parent="$(dirname "$dst")"
  local staged="${parent}/.AgyConnect.app.new.$$"
  local backup="${parent}/.AgyConnect.app.old.$$"

  run_cmd() {
    if [ "$use_sudo" -eq 1 ]; then
      sudo "$@"
    else
      "$@"
    fi
  }

  run_cmd rm -rf "$staged" "$backup"
  if ! run_cmd ditto "$src" "$staged"; then
    run_cmd rm -rf "$staged"
    return 1
  fi
  run_cmd xattr -cr "$staged" 2>/dev/null || true
  if command -v codesign >/dev/null 2>&1; then
    echo "==> Applying ad-hoc signature..."
    run_cmd codesign --force --deep --sign - "$staged" 2>/dev/null || true
  fi
  if [ -e "$dst" ]; then
    if ! run_cmd mv "$dst" "$backup"; then
      run_cmd rm -rf "$staged"
      return 1
    fi
  fi
  if ! run_cmd mv "$staged" "$dst"; then
    if [ -e "$backup" ]; then
      run_cmd mv "$backup" "$dst" 2>/dev/null || true
    fi
    run_cmd rm -rf "$staged"
    return 1
  fi
  run_cmd rm -rf "$backup"
  return 0
}

APP_DIR="/Applications/AgyConnect.app"
if [ -w "/Applications" ] && { [ ! -e "$APP_DIR" ] || [ -w "$APP_DIR" ]; }; then
  install_app_bundle "$APP_SRC" "$APP_DIR" 0
else
  echo "==> Administrator permission is needed to install into /Applications..."
  if ! install_app_bundle "$APP_SRC" "$APP_DIR" 1; then
    APP_DIR="${HOME}/Applications/AgyConnect.app"
    mkdir -p "${HOME}/Applications"
    install_app_bundle "$APP_SRC" "$APP_DIR" 0
  fi
fi

# Remove stale ~/Applications/AgyConnect.app if /Applications/AgyConnect.app is installed
if [ "$APP_DIR" = "/Applications/AgyConnect.app" ] && [ -d "${HOME}/Applications/AgyConnect.app" ]; then
  rm -rf "${HOME}/Applications/AgyConnect.app"
fi

# Symlink CLI binary into PATH so CLI and .app always share the exact same binary
APP_BIN="${APP_DIR}/Contents/MacOS/agyconnect"
INSTALL_DIR="/usr/local/bin"
if [ ! -w "$INSTALL_DIR" ]; then
  INSTALL_DIR="${HOME}/.local/bin"
  mkdir -p "$INSTALL_DIR"
fi

rm -f "${INSTALL_DIR}/agyconnect"
ln -sf "$APP_BIN" "${INSTALL_DIR}/agyconnect"

# Clean up any stale binary in the alternate bin directory so PATH never resolves an old version
ALT_BIN="${HOME}/.local/bin/agyconnect"
if [ "$INSTALL_DIR" = "${HOME}/.local/bin" ]; then
  ALT_BIN="/usr/local/bin/agyconnect"
fi
if [ -e "$ALT_BIN" ] && [ -w "$(dirname "$ALT_BIN")" ]; then
  rm -f "$ALT_BIN"
fi

if [ "$INSTALL_DIR" = "${HOME}/.local/bin" ]; then
  for rc in "${HOME}/.zshrc" "${HOME}/.bash_profile"; do
    if [ -f "$rc" ] && ! grep -Eq '^[[:space:]]*(export[[:space:]]+)?PATH=.*\.local/bin' "$rc"; then
      echo 'export PATH="$HOME/.local/bin:$PATH"' >> "$rc"
    elif [ ! -f "$rc" ] && [ "$rc" = "${HOME}/.zshrc" ]; then
      echo 'export PATH="$HOME/.local/bin:$PATH"' > "$rc"
    fi
  done
fi

rm -f "${HOME}/.agyconnect/app.stamp" "${HOME}/.config/agy-proxy/app.stamp"
"$APP_BIN" shim install >/dev/null 2>&1 || true

echo ""
echo "Installed successfully!"
echo "  - App: ${APP_DIR}"
echo "  - CLI: ${INSTALL_DIR}/agyconnect -> ${APP_BIN}"
echo ""
echo "Starting AgyConnect..."
open "$APP_DIR" 2>/dev/null || "$APP_BIN" &
sleep 1
