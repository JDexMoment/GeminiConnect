#!/usr/bin/env bash
set -euo pipefail

# Escape the Desktop Entry string layer and the quoted Exec argument.
desktop_exec_path() {
  local path="$1"
  path="${path//\\/\\\\\\\\}"
  path="${path//\"/\\\\\"}"
  path="${path//\`/\\\\\`}"
  path="${path//\$/\\\\\$}"
  path="${path//%/%%}"
  path="${path//$'\n'/\\n}"
  path="${path//$'\r'/\\r}"
  path="${path//$'\t'/\\t}"
  printf '"%s"' "$path"
}

AGY_REPO="${AGY_REPO:-javadSharifi/AgyConnect}"
AGY_VERSION="${AGY_VERSION:-latest}"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
  darwin|linux) ;;
  *) echo "Unsupported OS: $OS (use Windows .exe release directly)" >&2; exit 1 ;;
esac

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

if [ -z "${AGY_INSTALL_DIR:-}" ]; then
  if [ "$(id -u)" -eq 0 ]; then
    AGY_INSTALL_DIR="/usr/local/bin"
  else
    AGY_INSTALL_DIR="${HOME}/.local/bin"
  fi
fi

ASSET="agyconnect-${OS}-${ARCH}"
if [ "$AGY_VERSION" = "latest" ]; then
  BASE_URL="https://github.com/${AGY_REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${AGY_REPO}/releases/download/${AGY_VERSION}"
fi

TMP_DIR="$(mktemp -d)"
TMP_DEST=""
cleanup() {
  rm -rf "$TMP_DIR"
  if [ -n "$TMP_DEST" ] && [ -e "$TMP_DEST" ]; then
    rm -f "$TMP_DEST"
  fi
}
trap cleanup EXIT

echo "Downloading ${ASSET} from ${BASE_URL}..."
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/${ASSET}"
curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt"

EXPECTED="$(awk -v name="$ASSET" '{ f=$2; sub(/^\*/, "", f); sub(/^\.\//, "", f); if (f == name) { print tolower($1); exit } }' "${TMP_DIR}/checksums.txt")"
if [[ ! "$EXPECTED" =~ ^[0-9a-f]{64}$ ]]; then
  echo "Valid SHA-256 entry for ${ASSET} not found in checksums.txt" >&2
  exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "${TMP_DIR}/${ASSET}" | awk '{print tolower($1)}')"
elif command -v shasum >/dev/null 2>&1; then
  ACTUAL="$(shasum -a 256 "${TMP_DIR}/${ASSET}" | awk '{print tolower($1)}')"
else
  echo "Neither sha256sum nor shasum found" >&2
  exit 1
fi

if [ "$ACTUAL" != "$EXPECTED" ]; then
  echo "SHA-256 mismatch: expected ${EXPECTED}, got ${ACTUAL}" >&2
  exit 1
fi

mkdir -p "$AGY_INSTALL_DIR"

# Stage into the target filesystem before atomic rename so mv is always a rename(2).
install_atomic() {
  local src="$1"
  local dst="$2"
  local dst_dir
  dst_dir="$(dirname "$dst")"
  TMP_DEST="$(mktemp "${dst_dir}/.agyconnect-install.XXXXXX")"
  cp -f "$src" "$TMP_DEST"
  chmod 0755 "$TMP_DEST"
  if [ "$OS" = "darwin" ]; then
    if command -v xattr >/dev/null 2>&1; then
      xattr -d com.apple.quarantine "$TMP_DEST" >/dev/null 2>&1 || true
    fi
    if command -v codesign >/dev/null 2>&1; then
      codesign --force --sign - "$TMP_DEST" >/dev/null 2>&1 || true
    fi
  fi
  mv -f "$TMP_DEST" "$dst"
  TMP_DEST=""
}

APP_BUNDLE=""
if [ "$OS" = "darwin" ]; then
  for candidate in "/Applications/AgyConnect.app" "${HOME}/Applications/AgyConnect.app"; do
    if [ -d "${candidate}/Contents/MacOS" ] && [ -w "${candidate}/Contents/MacOS" ]; then
      APP_BUNDLE="$candidate"
      break
    fi
  done
fi

if [ -n "$APP_BUNDLE" ]; then
  APP_BIN="${APP_BUNDLE}/Contents/MacOS/agyconnect"
  if pgrep -x agyconnect >/dev/null 2>&1; then
    pkill -x agyconnect >/dev/null 2>&1 || true
    for _ in 1 2 3 4 5 6 7 8 9 10; do
      pgrep -x agyconnect >/dev/null 2>&1 || break
      sleep 0.1
    done
  fi
  install_atomic "${TMP_DIR}/${ASSET}" "$APP_BIN"
  if command -v codesign >/dev/null 2>&1; then
    codesign --force --deep --sign - "$APP_BUNDLE" >/dev/null 2>&1 || true
  fi
  rm -f "${AGY_INSTALL_DIR}/agyconnect"
  ln -sf "$APP_BIN" "${AGY_INSTALL_DIR}/agyconnect"
  rm -f "${HOME}/.config/agy-proxy/app.stamp"
  "$APP_BIN" shim install >/dev/null 2>&1 || true
  echo "Updated ${APP_BUNDLE} and linked ${AGY_INSTALL_DIR}/agyconnect"
else
  install_atomic "${TMP_DIR}/${ASSET}" "${AGY_INSTALL_DIR}/agyconnect"
  "${AGY_INSTALL_DIR}/agyconnect" shim install >/dev/null 2>&1 || true
  echo "Installed agyconnect to ${AGY_INSTALL_DIR}/agyconnect"
  if [ "$OS" = "linux" ] && { [ -n "${DISPLAY:-}" ] || [ -n "${WAYLAND_DISPLAY:-}" ] || [ -d "${HOME}/Desktop" ]; }; then
    if [ "$(id -u)" -eq 0 ]; then
      ICON_DIR="/usr/local/share/icons/hicolor/512x512/apps"
      DESKTOP_DIR="/usr/local/share/applications"
    else
      ICON_DIR="${HOME}/.local/share/icons/hicolor/512x512/apps"
      DESKTOP_DIR="${HOME}/.local/share/applications"
    fi
    mkdir -p "$ICON_DIR" "$DESKTOP_DIR"
    curl -fsSL "https://raw.githubusercontent.com/${AGY_REPO}/main/assets/icon.png" -o "${ICON_DIR}/agyconnect.png" 2>/dev/null || true
    EXEC_PATH="$(CDPATH= cd -P -- "${AGY_INSTALL_DIR}" && desktop_exec_path "$PWD/agyconnect")"
    cat > "${DESKTOP_DIR}/agyconnect.desktop" << DESKTOP
[Desktop Entry]
Type=Application
Name=AgyConnect
Comment=Selective MITM Proxy, Built-in VPN & Account Switcher
Exec=${EXEC_PATH}
Icon=agyconnect
Terminal=false
Categories=Network;Utility;
StartupNotify=false
DESKTOP
    chmod +x "${DESKTOP_DIR}/agyconnect.desktop"
    if command -v update-desktop-database >/dev/null 2>&1; then
      update-desktop-database "$DESKTOP_DIR" 2>/dev/null || true
    fi
    USER_DESKTOP=""
    if command -v xdg-user-dir >/dev/null 2>&1; then
      USER_DESKTOP="$(xdg-user-dir DESKTOP 2>/dev/null || true)"
    fi
    if [ -z "$USER_DESKTOP" ] || [ "$USER_DESKTOP" = "$HOME" ]; then
      USER_DESKTOP="${HOME}/Desktop"
    fi
    if [ "$(id -u)" -ne 0 ] && [ -d "$USER_DESKTOP" ]; then
      if cp -f "${DESKTOP_DIR}/agyconnect.desktop" "${USER_DESKTOP}/agyconnect.desktop" &&
        chmod +x "${USER_DESKTOP}/agyconnect.desktop"; then
        if command -v gio >/dev/null 2>&1; then
          gio set "${USER_DESKTOP}/agyconnect.desktop" metadata::trusted true 2>/dev/null || true
        fi
      else
        echo "Warning: could not create an executable shortcut in ${USER_DESKTOP}" >&2
      fi
    fi
    echo "Application menu entry created at ${DESKTOP_DIR}/agyconnect.desktop"
  fi
fi
case ":${PATH}:" in
  *":${AGY_INSTALL_DIR}:"*) ;;
  *) echo "Note: Add ${AGY_INSTALL_DIR} to your PATH: export PATH=\"${AGY_INSTALL_DIR}:\$PATH\"" ;;
esac
if [ "$OS" = "linux" ] && [ -z "${DISPLAY:-}" ] && [ -z "${WAYLAND_DISPLAY:-}" ]; then
  echo "Next: agyconnect up && agyconnect exec -- agy"
else
  echo "Next: agyconnect"
fi
