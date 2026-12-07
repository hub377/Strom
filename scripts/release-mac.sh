#!/usr/bin/env bash
# Publishes the Strom release of the current commit on GitHub, with in-app
# updates: a notarized Strom.dmg for new installs, Strom-mac.zip and a signed
# appcast.xml for the updater in the installed apps, and SHA256SUMS.
#
#   STROM_SIGN_IDENTITY="Developer ID Application: Name (TEAMID)" \
#   STROM_NOTARY_PROFILE=<notarytool profile> scripts/release-mac.sh
#
# Before running it: bump the version in main.go and add its section to
# CHANGELOG.md (the release notes and the text of the update window), commit,
# and push to the release repository. One-time setup: README › Updates.
#
# Environment: STROM_RELEASE_REPO (default hub377/Strom).
#
# Order: checks (the normal build with full Xcode, clean tree, commit on
# GitHub, tag free, build newer than the published one, signing key in the
# keychain) → build-strom.sh --no-install --all-tests (build, sign, notarize,
# staple; the engine's tests and the smoke test with its window part, on this
# commit) → checks of the result (also: universal, Shortcuts actions, no
# experimental parts) → signed appcast → draft release → assets verified →
# published as latest → verified again without a GitHub login → Homebrew cask
# (Casks/strom.rb) committed and pushed to main. If any step before the
# publish fails, nothing is published; a draft left behind by a failed upload
# can be deleted on GitHub.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
# shellcheck source=scripts/lib-build.sh
. "$ROOT/scripts/lib-build.sh"

REPO="${STROM_RELEASE_REPO:-hub377/Strom}"
say() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
die() { printf '\n\033[1;31mError: %s\033[0m\n' "$*" >&2; exit 1; }

[[ "$(uname -s)" == "Darwin" ]] || die "Releases are made on a Mac."
[[ -n "${STROM_SIGN_IDENTITY:-}" ]] || die "Set STROM_SIGN_IDENTITY to your Developer ID Application identity (security find-identity -v -p codesigning)."
[[ -n "${STROM_NOTARY_PROFILE:-}" ]] || die "Set STROM_NOTARY_PROFILE (xcrun notarytool store-credentials <profile> …)."
[[ -z "${STROM_BUILD:-}" ]] || die "Unset STROM_BUILD: a release's build number is the commit count, so that updates always count up."
# Every installed copy gets this build: refuse an environment that would make an experimental build,
# the browser-window variant or a window app without Intel support and Shortcuts actions.
why="$(strom_release_env_check)" || die "$why"
for tool in gh curl python3; do command -v "$tool" >/dev/null 2>&1 || die "$tool is missing."; done

WORK="$(mktemp -d "${TMPDIR:-/tmp}/strom-release.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

# ------------------------------------------------------------------ checks
say "Checking the release"
[[ -z "$(git status --porcelain)" ]] || die "The working tree has changes; commit or stash them first."
SHA="$(git rev-parse HEAD)"
VERSION="$(strom_version "$ROOT")"
BUILD="$(strom_git_count "$ROOT")" || die "No git history: a release needs the commit count as its build number."
TAG="v$VERSION"
[[ "$(gh api "repos/$REPO" --jq .permissions.push 2>/dev/null)" == "true" ]] \
  || die "Your GitHub login (gh auth status) cannot publish releases on $REPO."
gh api "repos/$REPO/commits/$SHA" --silent 2>/dev/null || die "Commit ${SHA:0:12} is not on $REPO yet; push it first."
if gh release view "$TAG" --repo "$REPO" >/dev/null 2>&1; then
  die "$REPO already has a release $TAG. Bump the version in main.go (a draft left by a failed run: delete it on GitHub first)."
fi

FEED_URL="https://github.com/$REPO/releases/latest/download/appcast.xml"
feed_build() { # appcast.xml -> highest build number in it
  python3 -I -c '
import sys, xml.etree.ElementTree as ET
ns = "{http://www.andymatuschak.org/xml-namespaces/sparkle}"
print(max((int(i.findtext(ns + "version")) for i in ET.parse(sys.argv[1]).findall("./channel/item")), default=0))
' "$1"
}
status="$(curl -sL -o "$WORK/published.xml" -w '%{http_code}' "$FEED_URL" || true)"
case "$status" in
  200) PUBLISHED="$(feed_build "$WORK/published.xml")" ;;
  404) PUBLISHED=0 ;;   # nothing published with an updater yet
  *) die "Could not read the published feed $FEED_URL (HTTP $status)." ;;
esac
(( BUILD > PUBLISHED )) || die "Build $BUILD is not newer than the published build $PUBLISHED."

NOTES="$WORK/notes.md"
awk -v v="$VERSION" '
  /^## / { if (on) exit; if (index($0, "## " v " ") == 1 || $0 == "## " v) { on = 1; next } }
  on { print }
' CHANGELOG.md > "$NOTES"
[[ -s "$NOTES" ]] || die "CHANGELOG.md has no section \"## $VERSION — …\" for the release notes."

say "Checking the update signing key (keychain account \"strom\")"
KEY="$(sed -e '/^[[:space:]]*#/d' -e 's/[[:space:]]//g' -e '/^$/d' macos/sparkle-public-key | head -1)"
[[ -n "$KEY" ]] || die "macos/sparkle-public-key has no key. One-time setup: README › Updates."
SPARKLE_BIN="$(scripts/fetch-sparkle.sh)/bin"
[[ "$("$SPARKLE_BIN/generate_keys" --account strom -p 2>/dev/null)" == "$KEY" ]] \
  || die "The \"strom\" key in this Mac's keychain does not match macos/sparkle-public-key. Never generate a replacement key: installed copies accept only updates signed with the published one."
echo "  If macOS asks whether generate_appcast or sign_update may use the key, enter your login password and choose Always Allow."
echo "  Releasing Strom $VERSION (build $BUILD) as $TAG on $REPO; published build: $PUBLISHED."

# ------------------------------------------------------------------ build (tests, signing, notarization)
say "Building, testing, signing and notarizing"
STROM_REQUIRE_UPDATES=1 STROM_UPDATES=1 bash "$ROOT/build-strom.sh" --no-install --all-tests

APP="$ROOT/dist/Strom.app"
ZIP="$ROOT/dist/Strom-mac.zip"
DMG="$ROOT/dist/Strom.dmg"
plist() { /usr/libexec/PlistBuddy -c "Print :$1" "$APP/Contents/Info.plist" 2>/dev/null || true; }
[[ "$(plist CFBundleVersion)" == "$BUILD" ]] || die "The app's build number is $(plist CFBundleVersion), expected $BUILD."
[[ "$(plist StromDistribution)" == "developer-id" ]] || die "The app was not built for release (StromDistribution)."
[[ "$(plist SUPublicEDKey)" == "$KEY" ]] || die "The app's SUPublicEDKey does not match macos/sparkle-public-key."
[[ "$(plist SUFeedURL)" == "$FEED_URL" ]] || die "The app's feed is $(plist SUFeedURL), expected $FEED_URL."
[[ -d "$APP/Contents/Frameworks/Sparkle.framework" ]] || die "Sparkle.framework is missing from the app."
why="$(strom_release_bundle_check "$APP")" || die "$why"
xcrun stapler validate "$APP" >/dev/null || die "The app has no notarization ticket."
xcrun stapler validate "$DMG" >/dev/null || die "Strom.dmg has no notarization ticket."
spctl --assess --type execute "$APP" || die "Gatekeeper does not accept the app."

# ------------------------------------------------------------------ feed and checksums
say "Signing the update feed"
DOWNLOAD_PREFIX="https://github.com/$REPO/releases/download/$TAG/"
python3 -I scripts/generate-appcast.py "$SPARKLE_BIN" "$APP" "$ZIP" "$DOWNLOAD_PREFIX" "$NOTES" "$ROOT/dist/appcast.xml"
(cd "$ROOT/dist" && shasum -a 256 Strom.dmg Strom-mac.zip appcast.xml > SHA256SUMS && cat SHA256SUMS)
ASSETS=("$DMG" "$ZIP" "$ROOT/dist/appcast.xml" "$ROOT/dist/SHA256SUMS")

# ------------------------------------------------------------------ publish
say "Uploading the draft release $TAG"
gh release create "$TAG" --repo "$REPO" --target "$SHA" --title "Strom $VERSION" \
  --notes-file "$NOTES" --draft "${ASSETS[@]}"
for f in "${ASSETS[@]}"; do
  name="$(basename "$f")"
  size="$(gh release view "$TAG" --repo "$REPO" --json assets --jq ".assets[] | select(.name == \"$name\") | .size")"
  [[ "$size" == "$(stat -f %z "$f")" ]] || die "Uploaded $name has size '$size', expected $(stat -f %z "$f"). The draft $TAG is not published."
done
say "Publishing $TAG as the latest release"
gh release edit "$TAG" --repo "$REPO" --draft=false --latest >/dev/null

# ------------------------------------------------------------------ verify like an installed app (no login)
say "Checking what installed copies will see"
ok=0
for _ in $(seq 1 20); do
  if curl -fsSL -o "$WORK/latest.xml" "$FEED_URL" && cmp -s "$WORK/latest.xml" "$ROOT/dist/appcast.xml"; then ok=1; break; fi
  sleep 6
done
[[ $ok -eq 1 ]] || die "$FEED_URL does not serve the new feed yet. The release is published; check it on GitHub."
"$SPARKLE_BIN/sign_update" --account strom --verify "$WORK/latest.xml"
curl -fsSL -o "$WORK/Strom-mac.zip" "${DOWNLOAD_PREFIX}Strom-mac.zip"
cmp -s "$WORK/Strom-mac.zip" "$ZIP" || die "The downloaded Strom-mac.zip differs from the notarized one."
curl -fsSL -o /dev/null "https://github.com/$REPO/releases/latest/download/Strom.dmg" || die "The latest Strom.dmg link does not resolve."

# ------------------------------------------------------------------ Homebrew cask
# This repository is its own Homebrew tap: Casks/strom.rb on main is what
# `brew update` reads. The release is already out, so a failure here only warns.
say "Updating the Homebrew cask (Casks/strom.rb)"
if scripts/homebrew-cask.sh "$VERSION" "$ZIP" "$APP" "$REPO"; then
  git add Casks/strom.rb
  if git diff --cached --quiet; then
    echo "  The cask is unchanged."
  elif [[ "$(git rev-parse --abbrev-ref HEAD)" != "main" ]]; then
    git reset -q Casks/strom.rb
    echo "  Not on main: commit Casks/strom.rb on main and push it, so Homebrew sees $VERSION." >&2
  else
    git commit -q -m "Homebrew cask: strom $VERSION" -- Casks/strom.rb
    if git push -q origin main; then
      echo "  Pushed: brew update && brew upgrade --cask strom now gets $VERSION."
    else
      echo "  The push failed (main moved?): git pull --rebase && git push, so Homebrew sees $VERSION." >&2
    fi
  fi
else
  echo "  Could not write the cask; run scripts/homebrew-cask.sh $VERSION dist/Strom-mac.zip dist/Strom.app by hand." >&2
fi

say "Released Strom $VERSION (build $BUILD): https://github.com/$REPO/releases/tag/$TAG"
