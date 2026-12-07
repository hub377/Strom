#!/usr/bin/env bash
# Build Strom on this Mac, install it into /Applications and launch it.
#
#   bash build-strom.sh            build + test + install + launch
#   bash build-strom.sh --check    also run the acceptance check (dist/mac-check.txt)
#   bash build-strom.sh --skip-tests   install without the tests below (not recommended)
#   bash build-strom.sh --all-tests    always run the engine's tests, and fail when the window
#                                      part of the smoke test cannot run (scripts/release-mac.sh)
#   bash build-strom.sh --no-install   only build (result in dist/)
#   bash build-strom.sh --yes      don't ask before quitting a running Strom
#
# Tests are part of the build. Before anything is installed, the new build is
# smoke-tested (scripts/smoke_build.py: the engine on a private temporary home,
# then the window's page in the Mac's own web engine, where the app tests
# itself: folder list, Tree and Net, the white look, what must stay switched
# off). The first time a version is built here, the engine's own tests (go
# test) run too; with --all-tests they run every time. If anything fails,
# nothing is installed and the Strom in /Applications stays as it is; the
# report is dist/smoke-build.txt and the build log dist/build.log. All of it
# needs only Xcode's command-line tools, Go and the python3 that comes with
# them, and never touches your files or your Strom data.
#
# The acceptance check (--check) runs on a private temporary configuration: it
# never touches your Strom data, settings or running app. The install step
# copies the new app next to the old one and swaps them with a rename; it quits
# only the Strom that is installed in /Applications (never other processes, and
# not a "strom-server --mcp" that Claude Desktop started).
#
# Needs: Xcode or the Command Line Tools (xcode-select --install) and Go
# (installed via Homebrew automatically if missing and Homebrew is present).
set -euo pipefail

cd "$(dirname "$0")"
ROOT="$(pwd)"
INSTALL=1
CHECK=0
YES=0
TESTS=1
ALL_TESTS=0
CHECK_RC=0
for arg in "$@"; do
  case "$arg" in
    --check) CHECK=1 ;;
    --no-install) INSTALL=0 ;;
    --yes|-y) YES=1 ;;
    --skip-tests) TESTS=0 ;;
    --all-tests) ALL_TESTS=1 ;;
    -h|--help) sed -n '2,30p' "$0"; exit 0 ;;
    *) echo "Unknown option: $arg (try --help)" >&2; exit 2 ;;
  esac
done

say()  { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
die()  { printf '\n\033[1;31mError: %s\033[0m\n' "$*" >&2; exit 1; }

[[ "$(uname -s)" == "Darwin" ]] || die "This script runs on macOS."
[[ -f "$ROOT/scripts/build-mac.sh" ]] || die "Run it from the Strom source folder (the one with scripts/build-mac.sh)."
[[ $TESTS -eq 1 || $ALL_TESTS -eq 0 ]] || die "--skip-tests and --all-tests contradict each other."

# ------------------------------------------------------------------ prerequisites
say "Checking tools"
if ! xcrun --find swiftc >/dev/null 2>&1; then
  echo "Xcode Command Line Tools are missing. Starting the installer…"
  xcode-select --install || true
  die "Finish the Command Line Tools installation, then run this script again."
fi
echo "  Swift:  $(xcrun swiftc --version 2>&1 | head -1)"

if ! command -v go >/dev/null 2>&1; then
  for p in /opt/homebrew/bin /usr/local/bin /usr/local/go/bin; do
    [[ -x "$p/go" ]] && export PATH="$p:$PATH"
  done
fi
if ! command -v go >/dev/null 2>&1; then
  if command -v brew >/dev/null 2>&1 || [[ -x /opt/homebrew/bin/brew ]]; then
    echo "Go is missing — installing it with Homebrew…"
    "$(command -v brew || echo /opt/homebrew/bin/brew)" install go
    export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
  else
    die "Go is missing. Install it from https://go.dev/dl (macOS .pkg) or with Homebrew (brew install go), then run this script again."
  fi
fi
echo "  Go:     $(go version)"

# make sure helper scripts are executable (zip extraction can drop the bit)
chmod +x scripts/*.sh 2>/dev/null || true

# ------------------------------------------------------------------ build
say "Building Strom (this takes a minute the first time)"
# The log stays in this source folder (dist/ is not tracked): a fixed name in
# the shared /tmp could be a link planted by another account.
mkdir -p "$ROOT/dist"
LOG="$ROOT/dist/build.log"
set +e
scripts/build-mac.sh 2>&1 | tee "$LOG" | grep --line-buffered -E '^==>|error:|native shell:|in-app updates left out'
rc=${PIPESTATUS[0]}
set -e
[[ $rc -eq 0 ]] || { echo; tail -30 "$LOG"; die "Build failed — the full log is in dist/build.log (send me the lines above)"; }
APP="$ROOT/dist/Strom.app"
[[ -d "$APP" ]] || die "Build finished but dist/Strom.app is missing."
if [[ -x "$APP/Contents/MacOS/Strom" ]]; then
  echo "  Native app built (own window and menu bar)."
else
  echo "  Note: built the browser-window variant (the Swift shell wasn't compiled)."
fi

# ------------------------------------------------------------------ tests (before anything is installed)
if [[ $TESTS -eq 1 ]]; then
  VERSION_TAG="$(grep -m1 -E '^const version = ' main.go | sed -E 's/.*"([^"]+)".*/\1/')-$(cat BUILD 2>/dev/null | tr -dc '0-9A-Za-z.')"
  FIRST_MARK="$ROOT/dist/.engine-tests-passed-$VERSION_TAG"
  if [[ ! -f "$FIRST_MARK" || $ALL_TESTS -eq 1 ]]; then
    if [[ $ALL_TESTS -eq 1 ]]; then say "Running the engine's own tests (about a minute)"
    else say "First build of $VERSION_TAG here: running the engine's own tests (about a minute)"; fi
    set +e
    go test -count=1 -timeout 8m ./... > "$ROOT/dist/engine-tests.txt" 2>&1
    trc=$?
    set -e
    if [[ $trc -ne 0 ]]; then
      grep -E '^(--- FAIL|FAIL|panic:)' "$ROOT/dist/engine-tests.txt" | head -20 || true
      die "The engine's tests failed (full output: dist/engine-tests.txt). Nothing was installed; the Strom in /Applications is untouched. Send me that file. (--skip-tests installs anyway.)"
    fi
    echo "  $(grep -c '^ok' "$ROOT/dist/engine-tests.txt") packages passed."
    : > "$FIRST_MARK"
  fi
  say "Smoke test of the new build (on private test data; your files and your Strom are not touched)"
  SRV="$APP/Contents/MacOS/strom-server"; [[ -x "$SRV" ]] || SRV="$APP/Contents/MacOS/strom"
  [[ -x "$SRV" ]] || die "The engine is missing in the built app ($APP/Contents/MacOS)."
  PY=/usr/bin/python3; [[ -x "$PY" ]] || PY="$(command -v python3 || true)"
  [[ -n "$PY" ]] || die "python3 is missing (it comes with Xcode's command-line tools: xcode-select --install). (--skip-tests installs without the smoke test.)"
  EXPFLAG=""; [[ "${STROM_EXPERIMENTAL:-}" == "1" ]] && EXPFLAG="--experimental"
  # --all-tests: a window part that cannot run (SKIPPED) fails the smoke test
  WINFLAG=""; [[ $ALL_TESTS -eq 1 ]] && WINFLAG="--require-window"
  set +e
  # shellcheck disable=SC2086
  "$PY" scripts/smoke_build.py --binary "$SRV" $EXPFLAG $WINFLAG --report "$ROOT/dist/smoke-build.txt"
  src=$?
  set -e
  [[ $src -eq 0 ]] || die "The smoke test failed (report: dist/smoke-build.txt). Nothing was installed; the Strom in /Applications is untouched. Send me the report."
else
  say "Tests skipped (--skip-tests): this build was not smoke-tested"
fi

if [[ $INSTALL -eq 0 ]]; then
  say "Done — result in dist/ (Strom.app, Strom.dmg, Strom-mac.zip)"
  exit 0
fi

# ------------------------------------------------------------------ install
say "Installing to /Applications"
DEST="/Applications/Strom.app"
SUDO=""
[[ -w /Applications ]] || SUDO="sudo"
STAGE="/Applications/.Strom.new.$$"
OLD="/Applications/.Strom.old.$$"
# The old app is deleted only while a Strom.app is in place: if both renames of
# the swap fail, the old copy stays at $OLD so nothing is lost.
cleanup_install() {
  $SUDO rm -rf "$STAGE" 2>/dev/null || true
  if [[ -e "$DEST" ]]; then $SUDO rm -rf "$OLD" 2>/dev/null || true; fi
}
trap cleanup_install EXIT

# Processes that belong to the bundle being replaced: the app itself (full path of
# its executable) and its own server (a child of that app, started with --shell).
# Anything else is left alone, in particular a "strom-server --mcp" started by
# Claude Desktop and any Strom running from another folder.
# One -o per column: BSD ps (macOS) takes everything after the first "=" of a
# comma list as that column's header, so "pid=,ppid=,command=" prints only pids.
PS_LIST="$(ps -ax -o pid= -o ppid= -o command= 2>/dev/null || true)"
APP_PIDS=""; SRV_PIDS=""
while read -r pid ppid cmd; do
  case "$cmd" in
    "$DEST/Contents/MacOS/Strom"|"$DEST/Contents/MacOS/Strom "*) APP_PIDS="$APP_PIDS $pid" ;;
  esac
done <<PSEOF
$PS_LIST
PSEOF
if [[ -n "$APP_PIDS" ]]; then
  while read -r pid ppid cmd; do
    for a in $APP_PIDS; do
      if [[ "$ppid" == "$a" ]]; then
        case "$cmd" in
          "$DEST/Contents/MacOS/strom-server "*--shell*|"$DEST/Contents/MacOS/strom "*--shell*) SRV_PIDS="$SRV_PIDS $pid" ;;
        esac
      fi
    done
  done <<PSEOF
$PS_LIST
PSEOF
fi
if [[ -n "$APP_PIDS" ]]; then
  if [[ $YES -eq 0 ]]; then
    reply=""
    if [[ -r /dev/tty ]]; then
      printf 'Strom is running (%s). A copy or move that is still running will be stopped.\nQuit it now to install the update? [y/N] ' "$DEST" > /dev/tty
      read -r reply < /dev/tty || reply=""
    fi
    case "$reply" in
      y|Y|yes|YES) ;;
      *) echo "  Not installed: Strom is still running. Quit it yourself and run this again, or use --yes."
         echo "  The new app is in $APP"
         exit 1 ;;
    esac
  fi
  echo "  Quitting the running Strom (pid$APP_PIDS)…"
  for p in $APP_PIDS; do kill -TERM "$p" 2>/dev/null || true; done   # the app stops its own server and removes instance.json
  for _ in $(seq 1 40); do
    alive=""; for p in $APP_PIDS $SRV_PIDS; do kill -0 "$p" 2>/dev/null && alive=1; done
    [[ -z "$alive" ]] && break; sleep 0.25
  done
  for p in $APP_PIDS $SRV_PIDS; do kill -0 "$p" 2>/dev/null && kill -KILL "$p" 2>/dev/null || true; done   # only the pids found above
fi

# Stage next to the target (same volume, so the swap is a rename), verify, then swap.
$SUDO rm -rf "$STAGE" "$OLD"
$SUDO ditto "$APP" "$STAGE" || die "Copying the app failed (disk full?). The installed Strom was not touched."
$SUDO xattr -dr com.apple.quarantine "$STAGE" 2>/dev/null || true
codesign --verify --strict "$STAGE" >/dev/null 2>&1 || die "The copied app has an invalid signature. The installed Strom was not touched."
if [[ -e "$DEST" ]]; then
  $SUDO mv "$DEST" "$OLD" || die "Could not move the old Strom aside. The installed Strom was not touched."
fi
if ! $SUDO mv "$STAGE" "$DEST"; then
  [[ -e "$OLD" ]] && $SUDO mv "$OLD" "$DEST"   # roll back
  die "Could not move the new app into place; the old Strom was restored."
fi
$SUDO rm -rf "$OLD"
echo "  Installed: $DEST"

# ------------------------------------------------------------------ launch / check
if [[ $CHECK -eq 1 ]]; then
  say "Running the acceptance check"
  set +e
  scripts/mac-check.sh --no-build
  CHECK_RC=$?
  set -e
  echo "  Report: $ROOT/dist/mac-check.txt"
  [[ $CHECK_RC -eq 0 ]] || echo "  The acceptance check reported failures (exit status $CHECK_RC) - see the report."
fi

say "Launching Strom"
open "$DEST"
echo
echo "Strom is running. Next time just open it from Applications or Spotlight."
echo "Optional command-line tool:  scripts/install-cli.sh   (then: strom ~/Downloads)"
exit "$CHECK_RC"
