#!/usr/bin/env bash
# Puts the pinned Sparkle release (the in-app updater) in a local cache and
# prints its folder: Sparkle.framework for the app, bin/ for the release tools
# (generate_keys, sign_update, generate_appcast).
#
#   scripts/fetch-sparkle.sh            print the folder, downloading once if needed
#
# The archive is checked against the SHA-256 below before anything is
# unpacked; a mismatch stops here and nothing is cached. Cache:
# $STROM_SPARKLE_CACHE, else ~/Library/Caches/Strom-build. bash 3.2 / BSD safe.
set -euo pipefail

SPARKLE_VERSION="2.10.1"
SPARKLE_SHA256="1a856d2a9edb8e628de88121d7be04cf0e2167f8641650b78fca00b14244cf27"
SPARKLE_URL="https://github.com/sparkle-project/Sparkle/releases/download/$SPARKLE_VERSION/Sparkle-$SPARKLE_VERSION.tar.xz"

CACHE="${STROM_SPARKLE_CACHE:-$HOME/Library/Caches/Strom-build}"
DEST="$CACHE/Sparkle-$SPARKLE_VERSION"

if [[ -d "$DEST/Sparkle.framework" && -x "$DEST/bin/sign_update" ]]; then
  echo "$DEST"
  exit 0
fi

mkdir -p "$CACHE"
WORK="$(mktemp -d "$CACHE/.sparkle.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
echo "==> downloading Sparkle $SPARKLE_VERSION" >&2
curl -fsSL --retry 2 -o "$WORK/sparkle.tar.xz" "$SPARKLE_URL"
got="$(shasum -a 256 "$WORK/sparkle.tar.xz" | cut -d' ' -f1)"
if [[ "$got" != "$SPARKLE_SHA256" ]]; then
  echo "Sparkle archive checksum mismatch (got $got, expected $SPARKLE_SHA256)" >&2
  exit 1
fi
mkdir "$WORK/x"
tar -xJf "$WORK/sparkle.tar.xz" -C "$WORK/x"
[[ -d "$WORK/x/Sparkle.framework" && -x "$WORK/x/bin/sign_update" ]] || { echo "unexpected Sparkle archive layout" >&2; exit 1; }
rm -rf "$DEST"
mv "$WORK/x" "$DEST"
echo "$DEST"
