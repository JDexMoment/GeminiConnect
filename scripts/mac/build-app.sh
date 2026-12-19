#!/usr/bin/env bash
set -euo pipefail

# Build a self-contained macOS AgyConnect.app bundle.
# Usage: build-app.sh <binary_path> <icon_icns_path> <output_app_path> [version]

BIN_SRC="${1:?binary_path required}"
ICON_SRC="${2:-}"
APP_OUT="${3:?output_app_path required}"
RAW_VERSION="${4:-2.0.0}"

BUNDLE_VER="${RAW_VERSION#v}"
BUNDLE_VER="${BUNDLE_VER#V}"
if [ -z "$BUNDLE_VER" ]; then
  BUNDLE_VER="2.0.0"
fi
SHORT_VER="${BUNDLE_VER%%-*}"
if [ -z "$SHORT_VER" ]; then
  SHORT_VER="2.0.0"
fi

rm -rf "$APP_OUT"
mkdir -p "${APP_OUT}/Contents/MacOS" "${APP_OUT}/Contents/Resources"

cp -f "$BIN_SRC" "${APP_OUT}/Contents/MacOS/agyconnect"
chmod +x "${APP_OUT}/Contents/MacOS/agyconnect"

if [ -n "$ICON_SRC" ] && [ -f "$ICON_SRC" ]; then
  cp -f "$ICON_SRC" "${APP_OUT}/Contents/Resources/AgyConnect.icns"
fi

cat > "${APP_OUT}/Contents/Info.plist" << PLIST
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
  <string>${BUNDLE_VER}</string>
  <key>CFBundleShortVersionString</key>
  <string>${SHORT_VER}</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>LSMinimumSystemVersion</key>
  <string>11.0</string>
  <key>LSUIElement</key>
  <true/>
</dict>
</plist>
PLIST

cat > "${APP_OUT}/Contents/MacOS/AgyConnectLauncher" << 'LAUNCHER'
#!/usr/bin/env bash
set -euo pipefail

MACOS_DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="${MACOS_DIR}/agyconnect"
UI_URL="http://127.0.0.1:8990"
STAMP_DIR="${HOME}/.config/agy-proxy"
STAMP_FILE="${STAMP_DIR}/app.stamp"
PID_FILE="${STAMP_DIR}/instance.pid"

if [ ! -x "$BIN" ]; then
  osascript -e 'display alert "AgyConnect" message "Binary not found inside AgyConnect.app." as critical' 2>/dev/null || true
  exit 1
fi

CUR_STAMP="$(stat -f '%i:%m' "$BIN" 2>/dev/null || echo '')"
PREV_STAMP="$(cat "$STAMP_FILE" 2>/dev/null || echo '')"
OLD_PID="$(cat "$PID_FILE" 2>/dev/null || echo '')"
OLD_COMM=""
if [ -n "$OLD_PID" ] && kill -0 "$OLD_PID" 2>/dev/null; then
  OLD_COMM="$(ps -p "$OLD_PID" -o comm= 2>/dev/null || echo '')"
fi
is_persistent_args() {
  local raw="$1"
  # shellcheck disable=SC2086
  set -- $raw
  while [ $# -gt 0 ]; do
    case "$1" in
      --self-test|--help|-h|--version|-v)
        return 1
        ;;
      --port|--dir)
        shift 2 2>/dev/null || return 0
        ;;
      --port=*|--dir=*|-*)
        shift
        ;;
      web|menu|proxy|watch)
        return 0
        ;;
      *)
        return 1
        ;;
    esac
  done
  return 0
}

FOREIGN_PIDS=()
if pgrep -x agyconnect >/dev/null 2>&1; then
  while IFS= read -r line; do
    pid="${line%% *}"
    proc_comm="${line#* }"
    [ -z "$pid" ] && continue
    case "$proc_comm" in
      agyconnect|*/agyconnect) ;;
      *) continue ;;
    esac
    if [ "$proc_comm" != "$BIN" ]; then
      proc_cmd="$(ps -p "$pid" -o command= 2>/dev/null || echo '')"
      proc_args="${proc_cmd#"$proc_comm"}"
      if is_persistent_args "$proc_args"; then
        FOREIGN_PIDS+=("$pid")
      fi
    fi
  done < <(ps -axo pid=,comm= | sed 's/^[[:space:]]*//')
fi
HAS_FOREIGN_INSTANCE=0
if [ "${#FOREIGN_PIDS[@]}" -gt 0 ]; then
  HAS_FOREIGN_INSTANCE=1
fi

if [ -n "$CUR_STAMP" ] && [ "$CUR_STAMP" = "$PREV_STAMP" ] && [ "$OLD_COMM" = "$BIN" ] && [ "$HAS_FOREIGN_INSTANCE" -eq 0 ] && curl -sf --max-time 1 "${UI_URL}/" >/dev/null 2>&1; then
  OPEN_URL="$UI_URL"
  if [ -f "${STAMP_DIR}/ui.url" ]; then
    SAVED_URL="$(cat "${STAMP_DIR}/ui.url" 2>/dev/null || echo '')"
    if [ -n "$SAVED_URL" ]; then
      OPEN_URL="$SAVED_URL"
    fi
  fi
  open "$OPEN_URL"
  exit 0
fi

# Stop any stale/older persistent agyconnect instances before launching the new binary
# (Go's AcquireSingleInstance also enforces this while sparing short-lived commands like `exec`).
if [ "$HAS_FOREIGN_INSTANCE" -eq 1 ]; then
  kill "${FOREIGN_PIDS[@]}" 2>/dev/null || true
  for _ in {1..20}; do
    still_alive=0
    for pid in "${FOREIGN_PIDS[@]}"; do
      if kill -0 "$pid" 2>/dev/null; then
        still_alive=1
        break
      fi
    done
    [ "$still_alive" -eq 0 ] && break
    sleep 0.1
  done
  for pid in "${FOREIGN_PIDS[@]}"; do
    kill -9 "$pid" 2>/dev/null || true
  done
elif [ -n "$OLD_PID" ] && kill -0 "$OLD_PID" 2>/dev/null && { [ "$CUR_STAMP" != "$PREV_STAMP" ] || [ "$OLD_COMM" != "$BIN" ]; }; then
  kill "$OLD_PID" 2>/dev/null || true
  for _ in {1..15}; do
    kill -0 "$OLD_PID" 2>/dev/null || break
    sleep 0.1
  done
fi

mkdir -p "$STAMP_DIR"
if [ -n "$CUR_STAMP" ]; then
  printf '%s' "$CUR_STAMP" > "$STAMP_FILE"
fi

nohup "$BIN" </dev/null >/dev/null 2>&1 &
for _ in {1..30}; do
  if curl -sf --max-time 1 "${UI_URL}/" >/dev/null 2>&1; then
    exit 0
  fi
  sleep 0.25
done
LAUNCHER
chmod +x "${APP_OUT}/Contents/MacOS/AgyConnectLauncher"

if command -v xattr >/dev/null 2>&1; then
  xattr -cr "$APP_OUT" 2>/dev/null || true
fi
if command -v codesign >/dev/null 2>&1; then
  codesign --force --deep --sign - "$APP_OUT" 2>/dev/null || true
fi
