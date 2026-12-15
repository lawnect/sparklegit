#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VERSION="${VERSION:-v0.0.1}"
OUT_DIR="${OUT_DIR:-dist}"
ARM64_BIN="${ARM64_BIN:-${OUT_DIR}/darwin_arm64/skg}"
AMD64_BIN="${AMD64_BIN:-${OUT_DIR}/darwin_amd64/skg}"

MODE="app"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --dmg)
      MODE="both"
      shift
      ;;
    --dmg-only)
      MODE="dmg-only"
      shift
      ;;
    -h|--help)
      cat <<'EOF'
Usage: build_app.sh [--dmg | --dmg-only]

Environment variables:
  VERSION    Release version tag (default: v0.0.1)
  ARM64_BIN  Path to arm64 skg binary (default: $OUT_DIR/darwin_arm64/skg)
  AMD64_BIN  Path to amd64 skg binary (default: $OUT_DIR/darwin_amd64/skg)
  OUT_DIR    Output directory (default: dist)
EOF
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 1
      ;;
  esac
done

APP_DIR="${OUT_DIR}/SparkleGit.app"
DMG_PATH="${OUT_DIR}/SparkleGit_${VERSION}_darwin_universal.dmg"
SHORT_VERSION="${VERSION#v}"

CLEANUP_DIRS=()
cleanup() {
  for dir in "${CLEANUP_DIRS[@]:-}"; do
    [[ -n "${dir}" ]] && rm -rf "${dir}"
  done
}
trap cleanup EXIT

build_app() {
  if [[ ! -f "${ARM64_BIN}" ]]; then
    echo "Missing arm64 binary: ${ARM64_BIN}" >&2
    exit 1
  fi
  if [[ ! -f "${AMD64_BIN}" ]]; then
    echo "Missing amd64 binary: ${AMD64_BIN}" >&2
    exit 1
  fi
  if [[ ! -f "${SCRIPT_DIR}/AppIcon.icns" ]]; then
    echo "Missing icon: ${SCRIPT_DIR}/AppIcon.icns" >&2
    exit 1
  fi

  rm -rf "${APP_DIR}"
  mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"

  lipo -create "${ARM64_BIN}" "${AMD64_BIN}" -output "${APP_DIR}/Contents/MacOS/skg"
  chmod 755 "${APP_DIR}/Contents/MacOS/skg"

  local tmp_work
  tmp_work="$(mktemp -d)"
  CLEANUP_DIRS+=("${tmp_work}")

  swiftc -O -target arm64-apple-macos13.0 "${SCRIPT_DIR}/Launcher.swift" -o "${tmp_work}/SparkleGit_arm64"
  swiftc -O -target x86_64-apple-macos13.0 "${SCRIPT_DIR}/Launcher.swift" -o "${tmp_work}/SparkleGit_amd64"
  lipo -create "${tmp_work}/SparkleGit_arm64" "${tmp_work}/SparkleGit_amd64" -output "${APP_DIR}/Contents/MacOS/SparkleGit"
  chmod 755 "${APP_DIR}/Contents/MacOS/SparkleGit"

  cp "${SCRIPT_DIR}/AppIcon.icns" "${APP_DIR}/Contents/Resources/AppIcon.icns"

  cat > "${APP_DIR}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>SparkleGit</string>
  <key>CFBundleDisplayName</key>
  <string>SparkleGit</string>
  <key>CFBundleIdentifier</key>
  <string>inc.lawnect.sparklegit</string>
  <key>CFBundleExecutable</key>
  <string>SparkleGit</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${SHORT_VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${SHORT_VERSION}</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>LSUIElement</key>
  <true/>
  <key>CFBundleDocumentTypes</key>
  <array>
    <dict>
      <key>CFBundleTypeRole</key>
      <string>Viewer</string>
      <key>LSItemContentTypes</key>
      <array>
        <string>public.folder</string>
      </array>
    </dict>
  </array>
</dict>
</plist>
EOF

  echo "Built ${APP_DIR} (${VERSION})"
}

build_dmg() {
  if [[ ! -d "${APP_DIR}" ]]; then
    echo "Missing app bundle: ${APP_DIR}" >&2
    exit 1
  fi

  local dmg_stage
  dmg_stage="$(mktemp -d)"
  CLEANUP_DIRS+=("${dmg_stage}")

  ditto "${APP_DIR}" "${dmg_stage}/SparkleGit.app"
  ln -s /Applications "${dmg_stage}/Applications"

  rm -f "${DMG_PATH}"
  hdiutil create -volname "SparkleGit ${VERSION}" -srcfolder "${dmg_stage}" -ov -format UDZO "${DMG_PATH}"
  echo "Built ${DMG_PATH}"
}

case "${MODE}" in
  app)
    build_app
    ;;
  both)
    build_app
    build_dmg
    ;;
  dmg-only)
    build_dmg
    ;;
esac
