#!/bin/bash
# check-strom.sh — one-command "coding check" on the Mac.
#
# Verifies everything that can't be verified on the Linux build machine and
# writes ONE report you can send back: dist/coding-check.txt (also copied to
# the clipboard).
#
#   bash check-strom.sh          quick: the steps of check.sh (shell syntax, go vet host +
#                                darwin, go test normal + symlinked TMPDIR, build, MCP smoke),
#                                Swift type-check (swiftc), Xcode project build (if full
#                                Xcode), plists
#   bash check-strom.sh --full   + go test -race (mind, ai, fsapi), full app build and
#                                scripts/mac-check.sh (bundle, signing, the server on a
#                                PRIVATE configuration, MCP, smoke suite in WebKit)
#
# Your real Strom data is never used: nothing is installed to /Applications, your
# running Strom is not quit, no folder rules/settings/Keychain/Finder/Ollama state is
# read or written. Files are written only to dist/ and to temporary folders that are
# deleted on exit. A skipped check did not run and is not counted as passed; any FAIL
# gives a non-zero exit status.

set -u
cd "$(dirname "$0")"
ROOT="$(pwd)"
FULL=0; [[ "${1:-}" == "--full" ]] && FULL=1
mkdir -p dist
REPORT="$ROOT/dist/coding-check.txt"
WORK="$(mktemp -d /tmp/strom-check.XXXXXX)"
trap 'rm -rf "$WORK"' EXIT
: > "$REPORT"
PASS=0; FAIL=0; SKIP=0

say()  { echo "$*" | tee -a "$REPORT"; }
ok()   { PASS=$((PASS+1)); say "  PASS  $1"; }
bad()  { FAIL=$((FAIL+1)); say "  FAIL  $1"; }
skip() { SKIP=$((SKIP+1)); say "  SKIP  $1${2:+ — $2}"; }
# show only the interesting lines of a log (errors first), max N lines
excerpt() { # file [max]
  local f="$1" n="${2:-40}"
  { grep -E "error:|Error|FAIL|panic:|cannot |undefined|fatal" "$f" | head -n "$n"; } | sed 's/^/        /' | tee -a "$REPORT"
  if ! grep -qE "error:|Error|FAIL|panic:|cannot |undefined|fatal" "$f"; then
    tail -n 15 "$f" | sed 's/^/        /' | tee -a "$REPORT"
  fi
}

say "Strom coding check — $(date '+%Y-%m-%d %H:%M')"
say "commit: $(git rev-parse --short HEAD 2>/dev/null || echo 'n/a (zip)')  version: $(grep -o 'version = "[^"]*"' main.go | head -1)"
say "macOS $(sw_vers -productVersion 2>/dev/null) ($(uname -m)); Xcode: $(xcodebuild -version 2>/dev/null | head -1 || echo 'none (Command Line Tools only)')"
say "swift: $(xcrun swiftc --version 2>/dev/null | head -1 || echo none)"
say "go: $(go version 2>/dev/null || echo 'none — brew install go')"
say ""

# ------------------------------------------------------------------ check.sh (Go, scripts, MCP smoke)
say "== check.sh (shell syntax, go vet, go test, build, MCP smoke$([[ $FULL -eq 1 ]] && echo ', race'))"
CHECK_ARGS="--no-smoke"; [[ $FULL -eq 1 ]] || CHECK_ARGS="--no-smoke --no-race"
# count the PASS/FAIL/SKIP lines of a sub-script's output into our totals
count_lines() { # file
  PASS=$((PASS + $(grep -c '^  PASS ' "$1" || true)))
  FAIL=$((FAIL + $(grep -c '^  FAIL ' "$1" || true)))
  SKIP=$((SKIP + $(grep -c '^  SKIP ' "$1" || true)))
}
bash check.sh $CHECK_ARGS > "$WORK/check.log" 2>&1; CRC=$?
sed -n '/^== Scripts/,/^Result:/p' "$WORK/check.log" | grep -v '^Result:' | sed '/^$/d' | tee -a "$REPORT"
count_lines "$WORK/check.log"
if [[ $CRC -ne 0 && $(grep -c '^  FAIL ' "$WORK/check.log" || true) -eq 0 ]]; then bad "check.sh exited with status $CRC"; tail -n 15 "$WORK/check.log" | sed 's/^/        /' | tee -a "$REPORT"; fi
SDK="$(xcrun --sdk macosx --show-sdk-path 2>/dev/null)"

# ------------------------------------------------------------------ Swift (swiftc type-check, both deployment targets)
say "== Swift (swiftc)"
if [[ -n "$SDK" ]] && xcrun --find swiftc >/dev/null 2>&1; then
  ARCH="$(uname -m)"
  for TARGET in 12.0 13.0; do
    if xcrun -sdk macosx swiftc -typecheck -module-name Strom -target "$ARCH-apple-macos$TARGET" \
         macos/Sources/*.swift > "$WORK/swift-$TARGET.log" 2>&1; then
      W=$(grep -c "warning:" "$WORK/swift-$TARGET.log" || true)
      ok "swiftc type-check, target macOS $TARGET ($W warnings)"
    else
      bad "swiftc type-check, target macOS $TARGET"
      grep -E "error:" -A3 "$WORK/swift-$TARGET.log" | head -n 80 | sed 's/^/        /' | tee -a "$REPORT"
    fi
  done
  # warnings are useful too (concurrency etc.), listed once, deduplicated
  if grep -q "warning:" "$WORK/swift-13.0.log" 2>/dev/null; then
    say "        warnings (target 13.0, first 25):"
    grep "warning:" "$WORK/swift-13.0.log" | sed "s|$ROOT/||" | sort -u | head -n 25 | sed 's/^/          /' | tee -a "$REPORT"
  fi
else
  bad "no Swift compiler (xcode-select --install)"
fi

# ------------------------------------------------------------------ Xcode project (App Intents)
say "== Xcode project (Shortcuts actions)"
if [[ -d macos/Strom.xcodeproj ]]; then
  if plutil -lint macos/Strom.xcodeproj/project.pbxproj > "$WORK/pbx.log" 2>&1; then ok "project.pbxproj is a valid plist"
  else bad "project.pbxproj"; excerpt "$WORK/pbx.log"; fi
  if xcodebuild -version >/dev/null 2>&1; then
    if xcodebuild -project macos/Strom.xcodeproj -scheme Strom -configuration Release \
         -derivedDataPath "$WORK/dd" ONLY_ACTIVE_ARCH=YES CODE_SIGNING_ALLOWED=NO build > "$WORK/xcb.log" 2>&1; then
      ok "xcodebuild Release build"
      APPX="$(find "$WORK/dd" -name Strom.app -type d -maxdepth 6 | head -1)"
      if [[ -n "$APPX" && -d "$APPX/Contents/Resources/Metadata.appintents" ]]; then
        ok "Metadata.appintents produced ($(ls "$APPX/Contents/Resources/Metadata.appintents" | tr '\n' ' '))"
      BINX="$APPX/Contents/MacOS/Strom"
      for L in FoundationModels.framework libswiftObservation libswiftSynchronization; do
        if otool -L "$BINX" 2>/dev/null | grep -q "$L"; then
          otool -l "$BINX" | grep -A2 LC_LOAD_WEAK_DYLIB | grep -q "$L" && ok "xcodebuild: $L linked weakly" || bad "xcodebuild: $L linked strongly" "the app wouldn't launch on older macOS"
        fi
      done
      else
        bad "Metadata.appintents missing — Shortcuts won't see the actions"
      fi
    else
      bad "xcodebuild"
      grep -E "error:|\*\* BUILD FAILED" -A2 "$WORK/xcb.log" | head -n 80 | sed 's/^/        /' | tee -a "$REPORT"
    fi
  else
    skip "xcodebuild" "only Command Line Tools installed — install Xcode from the App Store for Shortcuts actions"
  fi
else
  skip "Xcode project" "macos/Strom.xcodeproj not in this version"
fi

# ------------------------------------------------------------------ v1.0 Strom Mind (informational where it depends on this Mac)
say "== v1.0 (Strom Mind)"
# Ollama is optional (Strom works with the built-in lexical engine): never a failure.
# Since 1.0.1 Strom starts an installed Ollama by itself when Mind needs it.
# (Ollama is only looked for on disk; its server is not contacted and never started.)
if [[ -d /Applications/Ollama.app || -d "$HOME/Applications/Ollama.app" ]] || command -v ollama >/dev/null 2>&1 || [[ -x /opt/homebrew/bin/ollama || -x /usr/local/bin/ollama ]]; then
  say "  INFO  Ollama is installed (not contacted by this check)"
else
  say "  INFO  Ollama not found (optional; Strom falls back to the built-in engine)"
fi
if [[ -n "$SDK" && -d "$SDK/System/Library/Frameworks/FoundationModels.framework" ]]; then
  say "  INFO  SDK has FoundationModels — the Apple on-device model provider is compiled in"
else
  say "  INFO  SDK without FoundationModels — the Apple on-device provider is compiled out (needs Xcode/CLT 26+)"
fi
# ------------------------------------------------------------------ v1.1 Chat with your files (native parts, static)
say "== v1.1 (Chat with your files: PDFKit bridge, menus)"
if [[ -z "$SDK" ]]; then
  skip "PDFKit in the SDK" "no macOS SDK found"
elif [[ -d "$SDK/System/Library/Frameworks/PDFKit.framework" ]]; then
  ok "SDK has PDFKit.framework (native PDF text extraction, macos/Sources/PDFText.swift)"
else
  bad "SDK without PDFKit.framework" "the native shell imports PDFKit (macOS 10.13+ SDKs have it)"
fi
if grep -q "PDFText.swift in Sources" macos/Strom.xcodeproj/project.pbxproj 2>/dev/null; then ok "PDFText.swift is in the Xcode project's Sources phase"
else bad "PDFText.swift missing from macos/Strom.xcodeproj (the xcodebuild shell wouldn't have the PDFKit bridge)"; fi
if grep -q "NativeExtractBridge.shared.start()" macos/Sources/AppDelegate.swift 2>/dev/null; then ok "PDFKit bridge started with the server token (AppDelegate)"
else bad "NativeExtractBridge isn't started in AppDelegate.swift"; fi
grep -q '"mind-chat", "j"' macos/Sources/MainMenu.swift && grep -q '"Chat with Strom…"' macos/Sources/Automation.swift \
  && ok "View › Chat (⌥⌘J) and Dock › Chat with Strom… are wired" || bad "View › Chat / Dock › Chat with Strom… missing"
say "  INFO  the live check (bridge registered with the running server) is in scripts/mac-check.sh (--full)"
MISSING_SRC=""
for f in macos/Sources/*.swift; do
  grep -q "$(basename "$f") in Sources" macos/Strom.xcodeproj/project.pbxproj 2>/dev/null || MISSING_SRC="$MISSING_SRC $(basename "$f")"
done
if [[ -z "$MISSING_SRC" ]]; then ok "every macos/Sources/*.swift is in the Xcode project's Sources phase"
else bad "missing from the Sources phase of macos/Strom.xcodeproj (the xcodebuild shell would not compile them):$MISSING_SRC"; fi

# ------------------------------------------------------------------ full: build, Info.plist, mac-check, smoke
if [[ $FULL -eq 1 ]]; then
  say "== Full app build"
  if bash scripts/build-mac.sh > "$WORK/build.log" 2>&1; then
    ok "scripts/build-mac.sh"
    grep -E "^native shell:|native shell:" "$WORK/build.log" | sed 's/^/        /' | tee -a "$REPORT"
    PL="dist/Strom.app/Contents/Info.plist"
    if [[ -f "$PL" ]]; then
      plutil -lint "$PL" > "$WORK/pl.log" 2>&1 && ok "Info.plist valid" || { bad "Info.plist"; excerpt "$WORK/pl.log"; }
      say "        LSMinimumSystemVersion: $(/usr/libexec/PlistBuddy -c 'Print :LSMinimumSystemVersion' "$PL" 2>/dev/null)"
      say "        architectures: $(lipo -archs dist/Strom.app/Contents/MacOS/Strom 2>/dev/null)"
    fi
  else
    bad "scripts/build-mac.sh"; excerpt "$WORK/build.log" 60
  fi
  say "== mac-check (private configuration, ~1–2 min; your running Strom and data are not touched)"
if [[ -f scripts/mac-check.sh ]]; then
  bash scripts/mac-check.sh --no-build > "$WORK/mac.log" 2>&1; MRC=$?
  grep -E "^  (PASS|FAIL|SKIP) |^Result:" "$WORK/mac.log" | sed 's/^/      /' | tee -a "$REPORT"
  count_lines "$WORK/mac.log"
  if [[ $MRC -ne 0 && $(grep -c '^  FAIL ' "$WORK/mac.log" || true) -eq 0 ]]; then bad "mac-check exited with status $MRC"; tail -n 10 "$WORK/mac.log" | sed 's/^/        /' | tee -a "$REPORT"; fi
else
  skip "mac-check" "scripts/mac-check.sh missing"
fi
  # E9 and WP N: what only hands can check (PLAN 1.3.0: a trackpad checklist printed by --full)
  say "== By hand: trackpad, menus and Full Disk Access (docs/MAC-CHECKLIST.md)"
  awk '/^## /{on=($0 ~ /^## (1|2|3)\./)} on' docs/MAC-CHECKLIST.md | sed 's/^/      /' | tee -a "$REPORT"
else
  say ""
  say "(quick mode — run 'bash check-strom.sh --full' to also build, launch and test the app)"
fi

say ""
say "Result: $PASS passed, $FAIL failed, $SKIP skipped   (skipped checks did not run and are not counted as passed)"
say "Report: $REPORT"
[[ $PASS -eq 0 ]] && { say "FAIL: no check ran."; FAIL=$((FAIL+1)); }
command -v pbcopy >/dev/null && pbcopy < "$REPORT" && echo "(the report is also in the clipboard — just paste it into the chat)"
[[ $FAIL -eq 0 ]]
