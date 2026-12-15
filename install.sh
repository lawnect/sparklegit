#!/usr/bin/env bash
set -euo pipefail

REPO="${SPARKLEGIT_REPO:-lawnect/sparklegit}"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${VERSION:-}"

fail() {
  printf 'Error: %s\n' "$*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || fail "Required command not found: $1"
}

need_cmd curl
need_cmd tar

OS_RAW="$(uname -s)"
case "$OS_RAW" in
  Darwin)
    OS="darwin"
    need_cmd shasum
    ;;
  Linux)
    OS="linux"
    need_cmd sha256sum
    ;;
  *)
    fail "Unsupported operating system: ${OS_RAW}. SparkleGit supports macOS (Darwin) and Linux."
    ;;
esac

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  arm64|aarch64)
    ARCH="arm64"
    ;;
  x86_64|amd64)
    ARCH="amd64"
    ;;
  *)
    fail "Unsupported architecture: ${ARCH_RAW}. SparkleGit supports arm64 and amd64."
    ;;
esac

if [[ -z "$VERSION" ]]; then
  RELEASE_API_URL="https://api.github.com/repos/${REPO}/releases/latest"
  RELEASE_JSON="$(curl -fsSL "$RELEASE_API_URL")" || fail "Failed to fetch latest release metadata from ${RELEASE_API_URL}."
  VERSION="$(printf '%s\n' "$RELEASE_JSON" | grep -m 1 '"tag_name"' | sed -E 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/')" || true
  if [[ -z "$VERSION" ]]; then
    fail "Could not resolve latest release tag from ${RELEASE_API_URL}."
  fi
fi

ARCHIVE="sparklegit_${VERSION}_${OS}_${ARCH}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"

TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

printf 'Downloading SparkleGit %s (%s/%s)...\n' "$VERSION" "$OS" "$ARCH"
curl -fsSL -o "${TMPDIR}/${ARCHIVE}" "${BASE_URL}/${ARCHIVE}" || fail "Failed to download ${BASE_URL}/${ARCHIVE}."
curl -fsSL -o "${TMPDIR}/checksums.txt" "${BASE_URL}/checksums.txt" || fail "Failed to download ${BASE_URL}/checksums.txt."

EXPECTED_SHA="$(tr -d '\r' < "${TMPDIR}/checksums.txt" | awk -v file="$ARCHIVE" '$2 == file || $2 == "*" file { print $1; exit }')"
if [[ -z "$EXPECTED_SHA" ]]; then
  fail "Checksum entry for ${ARCHIVE} not found in checksums.txt."
fi

if [[ "$OS" == "darwin" ]]; then
  ACTUAL_SHA="$(shasum -a 256 "${TMPDIR}/${ARCHIVE}" | awk '{print $1}')"
else
  ACTUAL_SHA="$(sha256sum "${TMPDIR}/${ARCHIVE}" | awk '{print $1}')"
fi

if [[ "$ACTUAL_SHA" != "$EXPECTED_SHA" ]]; then
  fail "SHA-256 checksum mismatch for ${ARCHIVE} (expected ${EXPECTED_SHA}, got ${ACTUAL_SHA})."
fi

tar -xzf "${TMPDIR}/${ARCHIVE}" -C "$TMPDIR" skg || fail "Failed to extract skg from ${ARCHIVE}."
if [[ ! -f "${TMPDIR}/skg" ]]; then
  fail "Extracted archive did not contain skg binary."
fi

mkdir -p "$INSTALL_DIR"
cp "${TMPDIR}/skg" "${TMPDIR}/skg.install"
chmod 755 "${TMPDIR}/skg.install"
mv -f "${TMPDIR}/skg.install" "${INSTALL_DIR}/skg"
ln -sf skg "${INSTALL_DIR}/sparklegit"

printf '✦ Installed SparkleGit %s to %s/skg\n' "$VERSION" "$INSTALL_DIR"

CLEAN_INSTALL_DIR="${INSTALL_DIR%/}"
case ":${PATH:-}:" in
  *":${CLEAN_INSTALL_DIR}:"*|*":${CLEAN_INSTALL_DIR}/:"*)
    ;;
  *)
    if [[ "$CLEAN_INSTALL_DIR" == "$HOME/.local/bin" ]]; then
      PATH_EXPORT='export PATH="$HOME/.local/bin:$PATH"'
    else
      PATH_EXPORT="export PATH=\"${CLEAN_INSTALL_DIR}:\$PATH\""
    fi
    printf '\n%s is not in your PATH.\n' "$INSTALL_DIR"
    printf 'Add it to your shell profile (~/.zshrc or ~/.bashrc):\n'
    printf '  %s\n' "$PATH_EXPORT"
    ;;
esac
