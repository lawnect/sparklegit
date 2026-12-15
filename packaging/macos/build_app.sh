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
SWIFT_PKG_DIR="${SCRIPT_DIR}/SparkleGitApp"
FONT_CACHE_DIR="${SCRIPT_DIR}/.cache/fonts"

CLEANUP_DIRS=()
cleanup() {
  for dir in "${CLEANUP_DIRS[@]:-}"; do
    if [[ -n "${dir}" ]]; then
      rm -rf "${dir}"
    fi
  done
}
trap cleanup EXIT

ensure_font() {
  local filename="$1"
  local url="$2"
  local cached_path="${FONT_CACHE_DIR}/${filename}"

  if [[ ! -s "${cached_path}" ]]; then
    mkdir -p "${FONT_CACHE_DIR}"
    local tmp_path="${cached_path}.tmp.$$"
    echo "Downloading ${filename}..."
    curl -fsSL -o "${tmp_path}" "${url}"
    mv "${tmp_path}" "${cached_path}"
  fi
}

ensure_d2coding() {
  local regular_path="${FONT_CACHE_DIR}/D2Coding-Regular.ttf"
  local bold_path="${FONT_CACHE_DIR}/D2Coding-Bold.ttf"

  if [[ -s "${regular_path}" && -s "${bold_path}" ]]; then
    return
  fi

  mkdir -p "${FONT_CACHE_DIR}"
  local tmp_dir
  tmp_dir="$(mktemp -d)"
  CLEANUP_DIRS+=("${tmp_dir}")

  local zip_path="${tmp_dir}/D2Coding.zip"
  echo "Downloading D2Coding font..."
  curl -fsSL -o "${zip_path}" "https://github.com/naver/d2codingfont/releases/download/VER1.3.2/D2Coding-Ver1.3.2-20180524.zip"
  unzip -q -j -o "${zip_path}" \
    "D2Coding/D2Coding-Ver1.3.2-20180524.ttf" \
    "D2Coding/D2CodingBold-Ver1.3.2-20180524.ttf" \
    -d "${tmp_dir}"

  mv "${tmp_dir}/D2Coding-Ver1.3.2-20180524.ttf" "${regular_path}"
  mv "${tmp_dir}/D2CodingBold-Ver1.3.2-20180524.ttf" "${bold_path}"
}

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
  if [[ ! -f "${SWIFT_PKG_DIR}/Package.swift" ]]; then
    echo "Missing SwiftPM package: ${SWIFT_PKG_DIR}/Package.swift" >&2
    exit 1
  fi

  ensure_font \
    "JetBrainsMonoNerdFontMono-Regular.ttf" \
    "https://github.com/ryanoasis/nerd-fonts/raw/v3.3.0/patched-fonts/JetBrainsMono/Ligatures/Regular/JetBrainsMonoNerdFontMono-Regular.ttf"
  ensure_font \
    "JetBrainsMonoNerdFontMono-Bold.ttf" \
    "https://github.com/ryanoasis/nerd-fonts/raw/v3.3.0/patched-fonts/JetBrainsMono/Ligatures/Bold/JetBrainsMonoNerdFontMono-Bold.ttf"
  ensure_d2coding

  swift build --package-path "${SWIFT_PKG_DIR}" -c release --arch arm64
  swift build --package-path "${SWIFT_PKG_DIR}" -c release --arch x86_64
  local arm64_app_bin x86_64_app_bin
  arm64_app_bin="$(swift build --package-path "${SWIFT_PKG_DIR}" -c release --arch arm64 --show-bin-path)/SparkleGit"
  x86_64_app_bin="$(swift build --package-path "${SWIFT_PKG_DIR}" -c release --arch x86_64 --show-bin-path)/SparkleGit"
  if [[ ! -f "${arm64_app_bin}" ]]; then
    echo "Missing built arm64 executable: ${arm64_app_bin}" >&2
    exit 1
  fi
  if [[ ! -f "${x86_64_app_bin}" ]]; then
    echo "Missing built x86_64 executable: ${x86_64_app_bin}" >&2
    exit 1
  fi

  rm -rf "${APP_DIR}"
  mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources/Fonts"

  lipo -create "${ARM64_BIN}" "${AMD64_BIN}" -output "${APP_DIR}/Contents/MacOS/skg"
  chmod 755 "${APP_DIR}/Contents/MacOS/skg"

  lipo -create "${arm64_app_bin}" "${x86_64_app_bin}" -output "${APP_DIR}/Contents/MacOS/SparkleGit"
  chmod 755 "${APP_DIR}/Contents/MacOS/SparkleGit"

  cp "${SCRIPT_DIR}/AppIcon.icns" "${APP_DIR}/Contents/Resources/AppIcon.icns"
  cp "${FONT_CACHE_DIR}/JetBrainsMonoNerdFontMono-Regular.ttf" "${APP_DIR}/Contents/Resources/Fonts/JetBrainsMonoNerdFontMono-Regular.ttf"
  cp "${FONT_CACHE_DIR}/JetBrainsMonoNerdFontMono-Bold.ttf" "${APP_DIR}/Contents/Resources/Fonts/JetBrainsMonoNerdFontMono-Bold.ttf"
  cp "${FONT_CACHE_DIR}/D2Coding-Regular.ttf" "${APP_DIR}/Contents/Resources/Fonts/D2Coding-Regular.ttf"
  cp "${FONT_CACHE_DIR}/D2Coding-Bold.ttf" "${APP_DIR}/Contents/Resources/Fonts/D2Coding-Bold.ttf"
  chmod 644 "${APP_DIR}/Contents/Resources/Fonts/"*.ttf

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
  <key>NSHumanReadableCopyright</key>
  <string>© 2026 Lawnect Inc.</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>ATSApplicationFontsPath</key>
  <string>Fonts</string>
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
