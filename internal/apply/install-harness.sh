#!/usr/bin/env bash
# Installed by agent-harness (harness apply). Do not edit: apply rewrites it.
#
# Installs the harness binary the hooks of this project call. A cloud agent
# starts on a machine without it, and the hooks deny every action until it
# is there, so this runs while the environment is built, before the agent.
set -euo pipefail

VERSION="__HARNESS_VERSION__"
REPOSITORY="HeribertoSanchez93/agent-harness"
# Commit this file, copied from the release, to pin the binaries of the
# project; without it the checksums come from the release itself.
PINNED_CHECKSUMS=".cursor/harness-checksums.txt"

fail() {
  echo "install-harness: $1" >&2
  exit 1
}

if command -v harness >/dev/null 2>&1 && [ "$(harness version 2>/dev/null || true)" = "$VERSION" ]; then
  exit 0
fi

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "no harness binary for $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail "no harness binary for $(uname -m)" ;;
esac

asset="harness-$os-$arch"
release="https://github.com/$REPOSITORY/releases/download/$VERSION"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

fetch() {
  curl --fail --silent --show-error --location --retry 3 --proto '=https' --tlsv1.2 --output "$2" "$1" ||
    fail "could not download $1"
}

fetch "$release/$asset" "$work/$asset"
checksums="$PINNED_CHECKSUMS"
if [ ! -f "$checksums" ]; then
  checksums="$work/checksums.txt"
  fetch "$release/checksums.txt" "$checksums"
fi

# The first line for the binary counts; a file saved on Windows may end its
# lines with a carriage return.
expected="$(awk -v name="$asset" '{ sub(/\r$/, ""); sub(/^\*/, "", $2) } $2 == name { print $1; exit }' "$checksums")"
[ -n "$expected" ] || fail "$checksums has no checksum for $asset"
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$work/$asset" | awk '{ print $1 }')"
else
  actual="$(shasum -a 256 "$work/$asset" | awk '{ print $1 }')"
fi
[ "$expected" = "$actual" ] || fail "checksum of $asset is $actual, expected $expected; nothing was installed"

chmod 0755 "$work/$asset"

# install_into copies the binary under another name and renames it, so a copy
# that fails never leaves half a harness on the PATH.
install_into() {
  cp "$work/$asset" "$1/.harness.new" && mv -f "$1/.harness.new" "$1/harness"
}

installed() {
  echo "install-harness: harness $VERSION installed in $1"
  case ":$PATH:" in
    *":$1:"*) ;;
    *) echo "install-harness: $1 is not on the PATH; the hooks will not find harness until it is" >&2 ;;
  esac
  exit 0
}

# HARNESS_INSTALL_DIR chooses the directory, and then no other is tried.
if [ -n "${HARNESS_INSTALL_DIR:-}" ]; then
  mkdir -p "$HARNESS_INSTALL_DIR" 2>/dev/null || true
  if [ -w "$HARNESS_INSTALL_DIR" ] && install_into "$HARNESS_INSTALL_DIR"; then
    installed "$HARNESS_INSTALL_DIR"
  fi
  fail "cannot install harness in $HARNESS_INSTALL_DIR"
fi

# /usr/local/bin is on the PATH of every shell: it comes first, with sudo
# when that is needed and allowed, and the directory of the user last.
if [ -w /usr/local/bin ] && install_into /usr/local/bin; then
  installed /usr/local/bin
fi
if command -v sudo >/dev/null 2>&1 &&
  sudo -n cp "$work/$asset" /usr/local/bin/.harness.new 2>/dev/null &&
  sudo -n mv -f /usr/local/bin/.harness.new /usr/local/bin/harness 2>/dev/null; then
  installed /usr/local/bin
fi
mkdir -p "$HOME/.local/bin" 2>/dev/null || true
if [ -w "$HOME/.local/bin" ] && install_into "$HOME/.local/bin"; then
  installed "$HOME/.local/bin"
fi
fail "no directory to install harness in (/usr/local/bin, $HOME/.local/bin)"
