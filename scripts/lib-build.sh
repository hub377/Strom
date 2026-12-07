#!/usr/bin/env bash
# Shared helpers for the build scripts (sourced, not run). bash 3.2 / BSD safe.
# Usage:  scripts/lib-build.sh --write-build     refresh the tracked BUILD file
#                                                from `git rev-list --count HEAD`.

# strom_version ROOT -> version from main.go
strom_version() {
  sed -n 's/^const version = "\(.*\)"$/\1/p' "$1/main.go"
}

# strom_git_count ROOT -> commit count, only when ROOT itself is the top of a
# git work tree (a source zip unpacked inside some other repository must not
# pick up that repository's history).
strom_git_count() {
  local root="$1" top n
  command -v git >/dev/null 2>&1 || return 1
  top="$(git -C "$root" rev-parse --show-toplevel 2>/dev/null)" || return 1
  [ -n "$top" ] || return 1
  [ "$(cd "$top" && pwd -P)" = "$(cd "$root" && pwd -P)" ] || return 1
  n="$(git -C "$root" rev-list --count HEAD 2>/dev/null)" || return 1
  case "$n" in ''|*[!0-9]*) return 1 ;; esac
  [ "$n" -gt 0 ] || return 1
  echo "$n"
}

# strom_build_number ROOT -> build number: $STROM_BUILD, else the git commit
# count, else the first line of the tracked BUILD file. Never "0": fails
# (non-zero status, message on stderr) when none is available.
strom_build_number() {
  local root="$1" n=""
  if [ -n "${STROM_BUILD:-}" ]; then echo "$STROM_BUILD"; return 0; fi
  if n="$(strom_git_count "$root")"; then echo "$n"; return 0; fi
  if [ -f "$root/BUILD" ]; then
    n="$(sed -n '1{s/[[:space:]]//g;p;}' "$root/BUILD")"
    case "$n" in ''|*[!0-9]*|0) n="" ;; esac
    if [ -n "$n" ]; then echo "$n"; return 0; fi
  fi
  echo "cannot determine the build number: no git history and no valid BUILD file (set STROM_BUILD=<number>)" >&2
  return 1
}

# strom_write_buildinfo ROOT DIST VERSION BUILD GO -> DIST/BUILDINFO
# Local tool queries only (no network).
strom_write_buildinfo() {
  local root="$1" dist="$2" version="$3" build="$4" go="$5" f xc clt
  f="$dist/BUILDINFO"
  {
    echo "Strom: $version"
    echo "Build: $build"
    echo "Go: $("$go" version 2>/dev/null || echo unknown)"
    if [ "$(uname -s)" = "Darwin" ]; then
      # "|| true": the caller runs under "set -e -o pipefail", and xcodebuild
      # fails on a Mac that has only the Command Line Tools (no full Xcode)
      xc="$(xcodebuild -version 2>/dev/null | tr '\n' ' ' | sed 's/ *$//' || true)"
      clt="$(pkgutil --pkg-info=com.apple.pkg.CLTools_Executables 2>/dev/null | sed -n 's/^version: //p' || true)"
      echo "Xcode: ${xc:-not installed}"
      echo "Command Line Tools: ${clt:-not installed}"
      echo "Swift: $(xcrun swiftc --version 2>/dev/null | head -1 || true)"
      echo "macOS: $(sw_vers -productVersion 2>/dev/null) ($(uname -m))"
    else
      echo "Host: $(uname -sm)"
    fi
  } > "$f"
}

# strom_release_env_check -> prints why this environment would not build
# the app that every user may get, and fails; prints nothing when it would.
# A release is the normal build (no language models, agents or camera) of
# the native app, made with full Xcode: only xcodebuild builds a window app
# that also runs on Intel Macs and has the Shortcuts actions.
strom_release_env_check() {
  if [ "${STROM_EXPERIMENTAL:-0}" != "0" ]; then
    echo "Unset STROM_EXPERIMENTAL: a release is the normal build, without language models, agents or the camera."
  elif [ "${STROM_NATIVE:-1}" = "0" ]; then
    echo "Unset STROM_NATIVE: a release is the native app."
  elif [ "${STROM_XCODEBUILD:-1}" = "0" ]; then
    echo "Unset STROM_XCODEBUILD: a release is built with xcodebuild (Apple silicon and Intel, with the Shortcuts actions)."
  elif ! xcodebuild -version >/dev/null 2>&1; then
    echo "A release needs full Xcode: with the Command Line Tools the window app runs on Apple silicon only and has no Shortcuts actions. Install Xcode, then: sudo xcode-select -s /Applications/Xcode.app"
  else
    return 0
  fi
  return 1
}

# strom_release_bundle_check APP -> prints why APP must not be published,
# and fails; prints nothing when every user may get it: the window app and
# the engine each run on Apple silicon and on Intel Macs, the Shortcuts
# actions are in, and it is the normal build (no camera usage text, and the
# engine refuses to run as a server for agents).
strom_release_bundle_check() {
  local app="$1" f a archs cfg out rc
  for f in Strom strom-server; do
    archs="$(lipo -archs "$app/Contents/MacOS/$f" 2>/dev/null || true)"
    for a in arm64 x86_64; do
      case " $archs " in
        *" $a "*) ;;
        *) echo "Contents/MacOS/$f is not universal (architectures: ${archs:-none}): it would not run on every Mac. A release is built with full Xcode."
           return 1 ;;
      esac
    done
  done
  if [ ! -d "$app/Contents/Resources/Metadata.appintents" ]; then
    echo "The app has no Shortcuts actions (Contents/Resources/Metadata.appintents is missing; see dist/xcodebuild.log)."
    return 1
  fi
  if grep -q NSCameraUsageDescription "$app/Contents/Info.plist" 2>/dev/null; then
    echo "The app asks for the camera: it is an experimental build (STROM_EXPERIMENTAL=1), not the release."
    return 1
  fi
  # a private configuration: an experimental engine must not touch the real one
  cfg="$(mktemp -d "${TMPDIR:-/tmp}/strom-release-check.XXXXXX")" || return 1
  if out="$(STROM_CONFIG="$cfg" "$app/Contents/MacOS/strom-server" --mcp </dev/null 2>&1)"; then rc=0; else rc=$?; fi
  rm -rf "$cfg"
  case "$out" in
    *"not part of this build"*) [ "$rc" -ne 0 ] && return 0 ;;
  esac
  echo "The engine does not refuse to serve agents (--mcp exited with $rc): it is not the normal build. ${out:0:200}"
  return 1
}

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  case "${1:-}" in
    --write-build)
      r="$(cd "$(dirname "$0")/.." && pwd)"
      n="$(strom_git_count "$r")" || { echo "no git history here" >&2; exit 1; }
      echo "$n" > "$r/BUILD"; echo "BUILD = $n" ;;
    *) echo "usage: scripts/lib-build.sh --write-build" >&2; exit 2 ;;
  esac
fi
