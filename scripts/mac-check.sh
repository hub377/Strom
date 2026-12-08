#!/usr/bin/env bash
# Strom — macOS acceptance check (isolated).
#
# Verifies on this Mac what the Linux build box cannot: bundle layout, signing,
# linked frameworks and the Go server running with the macOS platform code
# (quarantine, Finder tags, thumbnails, live refresh, rules, settings, MCP).
# Writes a report to dist/mac-check.txt.
#
# ISOLATION: this check never reads or writes your real Strom data. The server
# under test runs with its own config folder, home folder, trash and settings
# file inside ONE temporary folder that is deleted on exit. It never touches
# your folder rules, settings (defaults domain cz.strom.app), pins, workspaces,
# Strom Mind index, chats, Keychain, Finder favorites, Claude Desktop config or
# Ollama, never quits your running Strom, and creates no file in Documents,
# Desktop, Downloads or your home folder. The app itself is started once on a
# private configuration of its own (STROM_CONFIG: no saved web data, no saved
# window frame) to check its engine, the handshake and the shutdown; that check
# is skipped without a window session or with an app shell older than 1.2.0
# Trust. Menu bar, strom:// links and the bridges remain manual checks.
#
# Usage:  scripts/mac-check.sh                build, then check
#         scripts/mac-check.sh --no-build     check the existing dist/Strom.app
#         scripts/mac-check.sh --no-smoke     skip the WebKit smoke suite
#         scripts/mac-check.sh --selftest     (any OS) prove the isolation
#
# Result: "N passed, M failed, K skipped"; a skipped check did NOT run and is
# never counted as passed. Exit status is non-zero if anything failed.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

MODE=check        # check | selftest | api-only
BUILD_APP=1
RUN_SMOKE=1
CFG_OVERRIDE=""; CFG_OVERRIDE_SET=0
ENGINE_BIN=""
WORK_GIVEN=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-build)  BUILD_APP=0 ;;
    --no-smoke)  RUN_SMOKE=0 ;;
    --selftest)  MODE=selftest ;;
    --api-only)  MODE=api-only ;;            # internal: API section against --engine (used by --selftest)
    --engine)    ENGINE_BIN="${2:-}"; shift ;;
    --config)    CFG_OVERRIDE="${2-}"; CFG_OVERRIDE_SET=1; shift ;;   # internal: tests the guard
    --work)      WORK_GIVEN="${2:-}"; shift ;;   # internal: caller-owned work folder, kept
    -h|--help)   sed -n '2,27p' "$0"; exit 0 ;;
    *) echo "Unknown option: $1 (try --help)" >&2; exit 2 ;;
  esac
  shift
done

IS_MAC=0; [[ "$(uname -s)" == "Darwin" ]] && IS_MAC=1
if [[ $IS_MAC -eq 0 && "$MODE" == "check" ]]; then echo "Run this on a Mac (or use --selftest)." >&2; exit 2; fi

PY="python3"; [[ -x /usr/bin/python3 ]] && PY="/usr/bin/python3"
PASS=0; FAIL=0; SKIP=0
PIDS=""            # PIDs this script started itself (the only ones it may signal)
ENGINE_PID=""

# ------------------------------------------------------------------ work folder + cleanup
REAL_HOME="${HOME:-}"
if [[ -n "$WORK_GIVEN" ]]; then
  WORK="$WORK_GIVEN"; mkdir -p "$WORK"; KEEP_WORK=1
else
  WORK="$(mktemp -d "${TMPDIR:-/tmp}/strom-check.XXXXXX")" || { echo "cannot create a temporary folder" >&2; exit 2; }
  KEEP_WORK=0
fi
cleanup() {
  local p
  for p in $PIDS; do kill -TERM "$p" 2>/dev/null; done
  for p in $PIDS; do
    for _ in 1 2 3 4 5 6 7 8 9 10; do kill -0 "$p" 2>/dev/null || break; sleep 0.2; done
    kill -0 "$p" 2>/dev/null && kill -KILL "$p" 2>/dev/null
  done
  [[ $KEEP_WORK -eq 0 && -n "${WORK:-}" && -d "$WORK" ]] && rm -rf "$WORK"
  return 0
}
trap cleanup EXIT
trap 'exit 130' INT TERM
track_pid() { PIDS="$PIDS $1"; }

if [[ "$MODE" == "check" ]]; then mkdir -p "$ROOT/dist"; REPORT="$ROOT/dist/mac-check.txt"; else REPORT="$WORK/mac-check.txt"; fi
: > "$REPORT"
log()  { echo "$*" | tee -a "$REPORT"; }
ok()   { PASS=$((PASS+1)); log "  PASS  $1"; }
bad()  { FAIL=$((FAIL+1)); log "  FAIL  $1${2:+ — $2}"; }
skip() { SKIP=$((SKIP+1)); log "  SKIP  $1${2:+ — $2}"; }
json() { "$PY" -c "import json,sys; d=json.load(sys.stdin); print(eval(sys.argv[1], {'d': d}))" "$1"; }
urlenc() { "$PY" -c 'import urllib.parse,sys;print(urllib.parse.quote(sys.argv[1]))' "$1"; }
sha_of() { if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1"; else sha256sum "$1"; fi; }

# ------------------------------------------------------------------ private configuration + guard
if [[ $CFG_OVERRIDE_SET -eq 1 ]]; then CFG="$CFG_OVERRIDE"; else CFG="$WORK/cfg"; fi
PHOME="$WORK/home"            # private HOME of the server under test
FILES="$WORK/files"           # all test files live here
TRASH="$WORK/trash"

# canon PATH: absolute, symlinks resolved, also for a path that does not exist yet
canon() {
  local p="$1" d b
  [[ -n "$p" ]] || return 1
  if [[ -d "$p" ]]; then ( cd -P "$p" 2>/dev/null && pwd -P ); return; fi
  d="$(dirname "$p")"; b="$(basename "$p")"
  if [[ -d "$d" ]]; then echo "$(cd -P "$d" 2>/dev/null && pwd -P)/$b"; else echo "$p"; fi
}
# real_state_dirs: every place the real Strom keeps its data for this user
real_state_dirs() {
  echo "$REAL_HOME/Library/Application Support/Strom"
  echo "$REAL_HOME/.config/Strom"
  [[ -n "${XDG_CONFIG_HOME:-}" ]] && echo "$XDG_CONFIG_HOME/Strom"
  return 0
}
refuse() { echo "Refusing to run: $*" >&2; echo "Nothing was started and nothing was changed." >&2; exit 2; }
assert_private_config() {
  local dir="$1" c r rc
  [[ -n "$dir" ]] || refuse "the configuration folder (STROM_CONFIG) is empty."
  [[ -n "$REAL_HOME" ]] || refuse "HOME is not set, so the real Strom folder cannot be excluded."
  c="$(canon "$dir")" || refuse "cannot resolve the configuration folder '$dir'."
  while IFS= read -r r; do
    [[ -n "$r" ]] || continue
    rc="$(canon "$r")"
    if [[ "$c" == "$rc" || "$c" == "$rc"/* || "$rc" == "$c"/* ]]; then
      refuse "the configuration folder '$dir' is, contains or lies inside your real Strom data folder ($r)."
    fi
    if [[ -e "$dir" && -e "$r" && "$dir" -ef "$r" ]]; then
      refuse "the configuration folder '$dir' is the same folder as your real Strom data ($r)."
    fi
  done <<EOF
$(real_state_dirs)
EOF
  return 0
}
assert_private_config "$CFG"
mkdir -p "$CFG" "$PHOME" "$FILES" "$TRASH" "$WORK/tmp"
assert_private_config "$CFG"      # again after creation (catches a symlink that now resolves)

# the environment of every process started by this script: nothing from the caller
PENV=(env -i PATH="$PATH" HOME="$PHOME" TMPDIR="$WORK/tmp" LANG=en_US.UTF-8
  XDG_CONFIG_HOME="$PHOME/.config" XDG_CACHE_HOME="$PHOME/.cache" XDG_STATE_HOME="$PHOME/.state" XDG_DATA_HOME="$PHOME/.local/share"
  STROM_CONFIG="$CFG" STROM_SETTINGS_FILE=1 STROM_AI_FILE_KEYS=1 STROM_OLLAMA_LAUNCH=off STROM_TRASH="$TRASH")
# (started directly with "${PENV[@]}" ... & so that $! is the server's own pid: env replaces itself)

# ------------------------------------------------------------------ the API section (also run by --selftest on Linux)
start_engine() {
  [[ -x "$SERVER" ]] || { bad "server binary not found" "$SERVER"; return 1; }
  "${PENV[@]}" "$SERVER" --no-browser --test --idle 0 --port 0 --start "$FILES" > "$WORK/engine.out" 2> "$WORK/engine.err" &
  ENGINE_PID=$!; track_pid "$ENGINE_PID"
  local INSTANCE="$CFG/instance.json"
  for _ in $(seq 1 60); do [[ -s "$INSTANCE" ]] && break; kill -0 "$ENGINE_PID" 2>/dev/null || break; sleep 0.5; done
  if [[ ! -s "$INSTANCE" ]]; then
    bad "private server started" "no instance.json in the private config after 30 s"
    tail -15 "$WORK/engine.err" 2>/dev/null | sed 's/^/        /' | tee -a "$REPORT"; return 1
  fi
  PORT="$(json 'd["port"]' < "$INSTANCE")"
  BASE="http://127.0.0.1:$PORT"
  # instance.json holds only the clientToken (CLI and agents); the checks below act as the window does, with the page
  # token, which the engine gives only to the page opened with the launch URL it printed (STROM_URL=…?k=…, AD-1)
  local LAUNCH=""
  for _ in $(seq 1 40); do LAUNCH="$(sed -n 's/^STROM_URL=//p' "$WORK/engine.out" | head -1)"; [[ -n "$LAUNCH" ]] && break; sleep 0.25; done
  TOKEN="$(curl -s --max-time 10 "$LAUNCH" | sed -n 's/.*name="strom-token" content="\([0-9a-f]*\)".*/\1/p' | head -1)"
  if [[ -z "$TOKEN" ]]; then bad "page token from the launch URL" "STROM_URL line: ${LAUNCH:-none}"; return 1; fi
  if [[ "$(json 'd["pid"]' < "$INSTANCE")" == "$ENGINE_PID" ]]; then ok "private server started (pid $ENGINE_PID, config $CFG)"
  else bad "instance.json does not belong to the server this script started" "pid $(json 'd["pid"]' < "$INSTANCE") vs $ENGINE_PID"; return 1; fi
  return 0
}
api() { # method path [json-body]
  curl -s --max-time 30 -X "$1" -H "X-Strom-Token: $TOKEN" -H "Content-Type: application/json" ${3:+--data "$3"} "$BASE$2"
}

api_section() {
  log "== Server on a private configuration"
  [[ "$(api GET /api/ping | json 'd.get("ok")')" == "True" ]] && ok "API answers on port $PORT" || bad "API ping"
  local RULES0 SET0
  RULES0="$(api GET /api/rules | json 'json.dumps(d.get("rules", []))' 2>/dev/null)"   # private store, restored below anyway

  log "== Files, tags, trash"
  mkdir -p "$WORK/q" "$WORK/out"
  echo "hello" > "$WORK/q/inside.txt"
  if command -v zip >/dev/null 2>&1; then
    ( cd "$WORK/q" && zip -q ../dl.zip inside.txt )
    if [[ $IS_MAC -eq 1 ]]; then
      xattr -w com.apple.quarantine "0083;$(printf %x "$(date +%s)");Safari;" "$WORK/dl.zip"
    fi
    api POST /api/extract "{\"archive\":\"$WORK/dl.zip\",\"dest\":\"$WORK/out\",\"mode\":\"folder\"}" > "$WORK/ex.json"
    if [[ ! -f "$WORK/out/dl/inside.txt" ]]; then bad "extract a zip" "$(head -c 200 "$WORK/ex.json")"
    elif [[ $IS_MAC -eq 0 ]]; then ok "zip extracted"; skip "quarantine propagation" "macOS only"
    elif xattr -p com.apple.quarantine "$WORK/out/dl/inside.txt" >/dev/null 2>&1; then ok "quarantine propagated to extracted files"
    else bad "quarantine NOT propagated on extract" "$(head -c 200 "$WORK/ex.json")"; fi
  else skip "extract a zip" "zip not installed"; fi

  if [[ $IS_MAC -eq 1 ]]; then
    echo "tagme" > "$WORK/tag.txt"
    api POST /api/tags/set "{\"paths\":[\"$WORK/tag.txt\"],\"add\":[{\"name\":\"Red\",\"color\":\"red\"}]}" > "$WORK/tag.json"
    # The private server runs in test mode, where tags go to a private attribute (user.…) so that a check never
    # leaves real Finder tags behind. The real attribute is covered by the manual list.
    if mdls -raw -name kMDItemUserTags "$WORK/tag.txt" 2>/dev/null | grep -q Red || xattr -p com.apple.metadata:_kMDItemUserTags "$WORK/tag.txt" >/dev/null 2>&1; then
      ok "Finder tag written (visible to Finder/Spotlight)"
    elif xattr -p user.com.apple.metadata:_kMDItemUserTags "$WORK/tag.txt" >/dev/null 2>&1; then
      ok "tag written and read back (test mode: private attribute; a real Finder tag is a manual check)"
    else bad "Finder tag not written" "$(head -c 200 "$WORK/tag.json")"; fi

    local PNG="$WORK/pic.png" CODE
    if sips -s format png /System/Library/CoreServices/CoreTypes.bundle/Contents/Resources/GenericFolderIcon.icns --out "$PNG" >/dev/null 2>&1; then
      CODE="$(curl -s -o "$WORK/thumb" -w '%{http_code}' "$BASE/api/thumb?path=$(urlenc "$PNG")&size=128&t=$TOKEN")"
      [[ "$CODE" == "200" && -s "$WORK/thumb" ]] && ok "thumbnail generated" || bad "thumbnail" "HTTP $CODE"
    else skip "thumbnail" "sips could not make a test picture"; fi
  else
    skip "Finder tags" "macOS only"; skip "thumbnail" "macOS only"
  fi

  echo "trash me" > "$FILES/trash-me.txt"
  api POST /api/trash "{\"paths\":[\"$FILES/trash-me.txt\"]}" > "$WORK/trash.json"
  if [[ ! -e "$FILES/trash-me.txt" ]] && ls "$TRASH" 2>/dev/null | grep -q "trash-me"; then ok "trash moved the file into the private trash folder (test platform; the real Trash is not used)"
  else bad "move to Trash" "$(head -c 200 "$WORK/trash.json")"; fi
  skip "real Trash (Finder, Put Back)" "the real Trash is the owner's; needs the app shell on a private configuration"

  if [[ $IS_MAC -eq 1 && -x "$(command -v bsdtar)" ]]; then
    ( cd "$WORK/q" && bsdtar -cf ../t.7z --format 7zip inside.txt 2>/dev/null )
    if [[ -s "$WORK/t.7z" ]]; then
      local L; L="$(api GET "/api/list?path=$(urlenc "$WORK/t.7z!/")")"
      echo "$L" | grep -q inside.txt && ok "7z archive browsable (bsdtar)" || bad "7z archive listing" "$(echo "$L" | head -c 200)"
    else skip "7z archive" "bsdtar can't write 7z here"; fi
  else skip "7z archive" "macOS bsdtar only"; fi

  log "== Live refresh, search"
  mkdir -p "$WORK/watched"
  api POST /api/watch "{\"id\":\"mac-check\",\"dirs\":[\"$WORK/watched\"]}" > /dev/null
  curl -s -N -m 6 -H "X-Strom-Token: $TOKEN" "$BASE/api/events" > "$WORK/events.txt" 2>/dev/null &
  local EV=$!; track_pid "$EV"
  sleep 1
  echo "x" > "$WORK/watched/external.txt"
  wait "$EV" 2>/dev/null
  grep -q "\"external\":true" "$WORK/events.txt" && grep -q "watched" "$WORK/events.txt" \
    && ok "live refresh: external change reported" || bad "live refresh: no external change event" "$(head -c 300 "$WORK/events.txt")"

  echo "strompomeranc content marker" > "$FILES/strom-name-check.txt"
  local R; R="$(api GET "/api/search?path=$(urlenc "$FILES")&q=strom-name-check")"
  echo "$R" | grep -q "strom-name-check.txt" && ok "name search finds a file (engine: $(echo "$R" | json 'd.get("engine")' 2>/dev/null))" || bad "name search didn't find the test file" "$(echo "$R" | head -c 200)"
  skip "Spotlight name/content search" "needs a file in a Spotlight-indexed folder; creating one in your Documents is not done"

  log "== Folder rules (private store)"
  R="$(api POST /api/rules "{\"rules\":[{\"name\":\"mac-check\",\"enabled\":true,\"folder\":\"$WORK/watched\",\"match\":\"all\",\"applyTo\":\"new\",\"conditions\":[{\"field\":\"ext\",\"op\":\"is\",\"value\":\"rulecheck\"}],\"actions\":[{\"type\":\"move\",\"to\":\"$WORK/ruledest\"}]}]}")"
  if echo "$R" | grep -q '"ok":true'; then
    mkdir -p "$WORK/ruledest"
    sleep 1; echo x > "$WORK/watched/new.rulecheck"
    local MOVED=""
    for _ in $(seq 1 15); do [[ -f "$WORK/ruledest/new.rulecheck" ]] && { MOVED=1; break; }; sleep 1; done
    [[ -n "$MOVED" ]] && ok "folder rule moved a new file (watcher → rule engine)" || bad "folder rule didn't act on a new file within 15 s" "$(api GET /api/rules/log | head -c 300)"
  else
    bad "saving a folder rule" "$(echo "$R" | head -c 200)"
  fi
  # put the (private) rule list back as it was
  api POST /api/rules "{\"rules\":${RULES0:-[]}}" > /dev/null
  [[ -f "$CFG/rules.json" ]] && ok "rules were saved in the private config ($CFG/rules.json)" || bad "rules.json missing in the private config"

  log "== Settings (file store in the private config)"
  local ORIG NEW GOT
  SET0="$(api GET /api/settings)"
  ORIG="$(echo "$SET0" | json 'str(d["settings"]["confirmTrash"]).lower()' 2>/dev/null)"
  if [[ "$ORIG" == "true" || "$ORIG" == "false" ]]; then
    NEW="true"; [[ "$ORIG" == "true" ]] && NEW="false"
    api POST /api/settings "{\"settings\":{\"confirmTrash\":$NEW}}" >/dev/null
    GOT="$(api GET /api/settings | json 'str(d["settings"]["confirmTrash"]).lower()' 2>/dev/null)"
    if [[ "$GOT" == "$NEW" && -s "$CFG/cz.strom.app.json" ]]; then ok "settings stored in the private settings file (not in the defaults domain)"
    else bad "settings round trip" "wanted $NEW, got '$GOT'; settings file: $(ls "$CFG" 2>/dev/null | tr '\n' ' ')"; fi
    api POST /api/settings "{\"settings\":{\"confirmTrash\":$ORIG}}" >/dev/null
  else bad "reading settings" "$(echo "$SET0" | head -c 200)"; fi
  skip "settings in the defaults domain cz.strom.app" "the defaults domain is the owner's real one; needs the app shell on a private configuration"

  log "== Strom Mind"
  local MST; MST="$(api GET /api/mind/status)"
  if echo "$MST" | json 'd["proposals"]' >/dev/null 2>&1; then ok "Mind status answers (private store)"
  else bad "Mind status" "$(echo "$MST" | head -c 160)"; fi

  log "== CLI forwarding (private instance)"
  "${PENV[@]}" "$SERVER" --test "$FILES" > "$WORK/cli.out" 2>&1 &
  local CL=$!; track_pid "$CL"
  local DONE=""
  for _ in $(seq 1 30); do kill -0 "$CL" 2>/dev/null || { DONE=1; break; }; sleep 0.5; done
  if [[ -n "$DONE" ]] && wait "$CL"; then ok "the command-line tool forwarded a folder to the private server"
  else
    kill -TERM "$CL" 2>/dev/null
    bad "command-line forwarding" "$(head -c 200 "$WORK/cli.out")"
  fi
}

stop_engine() {
  [[ -n "$ENGINE_PID" ]] || return 0
  kill -TERM "$ENGINE_PID" 2>/dev/null
  for _ in $(seq 1 40); do kill -0 "$ENGINE_PID" 2>/dev/null || break; sleep 0.25; done
  if kill -0 "$ENGINE_PID" 2>/dev/null; then bad "private server did not stop on SIGTERM"
  else ok "private server stopped on SIGTERM"; fi
  [[ -e "$CFG/instance.json" ]] && bad "instance.json left behind in the private config" || ok "instance.json removed on exit"
}

summary() {
  log ""
  log "Result: $PASS passed, $FAIL failed, $SKIP skipped   (skipped checks did not run and are not counted as passed)"
  [[ "$MODE" == "check" ]] && log "Report: $REPORT"
  if [[ $PASS -eq 0 ]]; then log "FAIL: no check ran."; return 1; fi
  [[ $FAIL -eq 0 ]]
}

# ------------------------------------------------------------------ --api-only (internal; used by --selftest)
if [[ "$MODE" == "api-only" ]]; then
  SERVER="$ENGINE_BIN"
  log "Strom API check on a private configuration — $(date)"
  start_engine && api_section
  stop_engine
  summary; exit $?
fi

# ------------------------------------------------------------------ --selftest
if [[ "$MODE" == "selftest" ]]; then
  FAKEHOME="$WORK/fakehome"
  REALDIR="$FAKEHOME/Library/Application Support/Strom"
  REALDIR2="$FAKEHOME/.config/Strom"
  CHILD="$WORK/child"
  T_PASS=0; T_FAIL=0
  t_ok()  { T_PASS=$((T_PASS+1)); echo "  PASS  selftest: $1"; }
  t_bad() { T_FAIL=$((T_FAIL+1)); echo "  FAIL  selftest: $1${2:+ — $2}"; }
  # fingerprint of a whole tree: names, sizes, modes and content hashes
  fingerprint() {
    ( cd "$1" && find . -print | LC_ALL=C sort | while IFS= read -r f; do
        if [[ -f "$f" ]]; then echo "F $f $(sha_of "$f" | cut -d' ' -f1) $(wc -c < "$f" | tr -d ' ')"; else echo "D $f"; fi
      done )
  }
  echo "Strom check self-test (isolation proof)"
  echo "  building the engine for this host…"
  SELF_BIN="$WORK/strom-server"
  if ! ( cd "$ROOT" && CGO_ENABLED=0 go build -o "$SELF_BIN" . ) 2> "$WORK/gobuild.log"; then
    echo "  FAIL  go build"; cat "$WORK/gobuild.log"; exit 1
  fi
  # a different, real-looking Strom data folder with things that must survive
  for d in "$REALDIR" "$REALDIR2"; do
    mkdir -p "$d/mind"
    cat > "$d/rules.json" <<JSON
{"rules":[{"id":"sentinel","name":"SENTINEL do not touch","enabled":true,"folder":"$FAKEHOME/Documents/Inbox","match":"all","applyTo":"all","conditions":[{"field":"ext","op":"is","value":"pdf"}],"actions":[{"type":"move","to":"$FAKEHOME/Documents/PDF"}]}]}
JSON
    echo '{"confirmTrash":false,"startFolder":"sentinel"}' > "$d/cz.strom.app.json"
    echo '{"pins":[{"name":"sentinel","path":"/sentinel"}]}' > "$d/pins.json"
    echo '{"folders":{"/sentinel":"cloud"}}' > "$d/mind/privacy.json"
    chmod 700 "$d"; chmod 600 "$d"/*.json
  done
  mkdir -p "$FAKEHOME/Documents"; echo keep > "$FAKEHOME/Documents/keep.txt"
  BEFORE="$(fingerprint "$FAKEHOME")"
  [[ "$(echo "$BEFORE" | grep -c '^F ')" -ge 9 ]] && t_ok "seeded a real-looking Strom folder ($(echo "$BEFORE" | grep -c '^F ') files)" || t_bad "seeding"

  # 1. the API section against a private config, HOME pointing at the seeded "real" home
  HOME="$FAKEHOME" bash "$0" --api-only --engine "$SELF_BIN" --work "$CHILD" > "$WORK/child.out" 2>&1
  CRC=$?
  grep -E '^  (PASS|FAIL|SKIP)|^Result' "$WORK/child.out" | sed 's/^/    | /'
  [[ $CRC -eq 0 ]] && t_ok "the API section passes on the private config (exit 0)" || t_bad "the API section failed (exit $CRC)"
  grep -q "^Result: .* 0 failed" "$WORK/child.out" && t_ok "summary reports 0 failed" || t_bad "summary line"
  AFTER="$(fingerprint "$FAKEHOME")"
  [[ "$BEFORE" == "$AFTER" ]] && t_ok "the seeded real-looking folder (rules, settings, pins, Mind) is byte-identical afterwards" \
    || { t_bad "seeded folder CHANGED"; diff <(echo "$BEFORE") <(echo "$AFTER") | head -10; }
  [[ -f "$CHILD/cfg/rules.json" && -f "$CHILD/cfg/cz.strom.app.json" ]] && t_ok "the check's rules and settings changes landed in the private config" || t_bad "private config lacks rules.json / cz.strom.app.json" "$(ls "$CHILD/cfg" 2>/dev/null | tr '\n' ' ')"
  grep -q SENTINEL "$CHILD/cfg/rules.json" 2>/dev/null && t_bad "sentinel rule leaked into the private config" || t_ok "private config does not contain the seeded sentinel rule"
  [[ -d "$CHILD/home" && ! -e "$CHILD/home/Library/Application Support/Strom/rules.json" ]] && t_ok "the server's HOME was private" || t_bad "private HOME missing"

  # 2. the guard refuses the real folder, an empty config, a symlink to it and a sub-folder
  mkdir -p "$WORK/links"; ln -sfn "$REALDIR" "$WORK/links/real"
  for tc in "REAL|$REALDIR" "XDG|$REALDIR2" "EMPTY|" "SYMLINK|$WORK/links/real" "SUB|$REALDIR/mind" "PARENT|$FAKEHOME/Library/Application Support"; do
    name="${tc%%|*}"; dir="${tc#*|}"
    HOME="$FAKEHOME" bash "$0" --api-only --engine "$SELF_BIN" --work "$WORK/g-$name" --config "$dir" > "$WORK/g.out" 2>&1; GRC=$?
    if [[ $GRC -eq 2 ]] && grep -q "Refusing to run" "$WORK/g.out"; then t_ok "guard refuses config '$name'"
    else t_bad "guard did not refuse config '$name' (exit $GRC)" "$(head -c 160 "$WORK/g.out")"; fi
  done
  [[ "$BEFORE" == "$(fingerprint "$FAKEHOME")" ]] && t_ok "still byte-identical after the guard tests" || t_bad "seeded folder changed during the guard tests"

  echo ""
  echo "Self-test: $T_PASS passed, $T_FAIL failed"
  [[ $T_FAIL -eq 0 ]]; exit $?
fi

# ------------------------------------------------------------------ real check (macOS)
APP="$ROOT/dist/Strom.app"
log "Strom macOS check — $(date)"
log "macOS $(sw_vers -productVersion) ($(uname -m)), Xcode: $(xcode-select -p 2>/dev/null || echo none)"
log "private config: $CFG (deleted on exit); your real Strom data is not used"
log ""

if [[ $BUILD_APP -eq 1 ]]; then
  log "== Build"
  if scripts/build-mac.sh > "$WORK/build.log" 2>&1; then ok "scripts/build-mac.sh"
  else bad "scripts/build-mac.sh" "see the last lines below"; tail -25 "$WORK/build.log" | tee -a "$REPORT"; summary; exit 1; fi
fi

log "== Bundle"
[[ -d "$APP" ]] || { bad "dist/Strom.app missing" "run without --no-build"; summary; exit 1; }
[[ -x "$APP/Contents/MacOS/Strom" ]] && ok "native shell present (Contents/MacOS/Strom)" || bad "native shell missing" "was swiftc found? see build log"
[[ -x "$APP/Contents/MacOS/strom-server" ]] && ok "server present (Contents/MacOS/strom-server)" || bad "server missing"
for f in Strom strom-server; do
  [[ -f "$APP/Contents/MacOS/$f" ]] || continue
  archs="$(lipo -archs "$APP/Contents/MacOS/$f" 2>/dev/null)"
  if [[ "$archs" == *arm64* && "$archs" == *x86_64* ]]; then ok "$f is universal ($archs)"
  elif [[ "$archs" == *"$(uname -m)"* ]]; then skip "$f is $archs only" "runs on this Mac; universal needs full Xcode (xcode-select -s /Applications/Xcode.app)"
  else bad "$f architectures: $archs"; fi
done
plutil -lint "$APP/Contents/Info.plist" >/dev/null && ok "Info.plist valid" || bad "Info.plist invalid"
codesign --verify --strict --verbose=2 "$APP" > "$WORK/cs.txt" 2>&1 && ok "code signature valid ($(codesign -dv "$APP" 2>&1 | sed -n 's/^Signature=//p;s/^Authority=//p' | head -1))" || bad "code signature" "$(tail -1 "$WORK/cs.txt")"
spctl -a -t exec "$APP" > /dev/null 2>&1 && ok "Gatekeeper accepts the app (notarized)" || skip "Gatekeeper assessment" "not notarized — first launch needs Open Anyway (expected without a Developer ID)"
[[ -f "$ROOT/dist/BUILDINFO" ]] && ok "dist/BUILDINFO present ($(sed -n 2p "$ROOT/dist/BUILDINFO"))" || skip "dist/BUILDINFO" "not written by this build"

PL="$APP/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Print :CFBundleURLTypes:0:CFBundleURLSchemes:0" "$PL" 2>/dev/null | grep -qx strom \
  && ok "Info.plist declares the strom:// URL scheme" || bad "strom:// URL scheme missing in Info.plist"
/usr/libexec/PlistBuddy -c "Print :NSServices:0:NSMessage" "$PL" 2>/dev/null | grep -qx openInStrom \
  && ok "Info.plist declares the Finder Service “Open in Strom”" || bad "NSServices entry missing"

SHELL_BIN="$APP/Contents/MacOS/Strom"
META="$APP/Contents/Resources/Metadata.appintents"
MINOS="$(/usr/libexec/PlistBuddy -c "Print :LSMinimumSystemVersion" "$PL" 2>/dev/null)"
if [[ -x "$SHELL_BIN" ]]; then
  log "== Native shell (static: nothing is launched)"
  if [[ -d "$META" ]]; then
    log "        build path: xcodebuild (Metadata.appintents present, LSMinimumSystemVersion $MINOS)"
    [[ "$MINOS" == "13.0" ]] && ok "LSMinimumSystemVersion 13.0 for the xcodebuild shell" || bad "LSMinimumSystemVersion is $MINOS" "the App Intents build needs 13.0"
    if grep -rqa "MoveFilesWithStromIntent" "$META" 2>/dev/null && grep -rqa "RunStromActionIntent" "$META" 2>/dev/null; then
      ok "Metadata.appintents lists Strom's Shortcuts actions"
    else
      bad "Metadata.appintents doesn't mention the Strom intents" "$(ls "$META" 2>/dev/null | tr '\n' ' ')"
    fi
    otool -L "$SHELL_BIN" 2>/dev/null | grep -q AppIntents.framework && ok "native shell links AppIntents.framework" || bad "native shell doesn't link AppIntents.framework"
  elif xcodebuild -version >/dev/null 2>&1 && [[ "${STROM_XCODEBUILD:-1}" != "0" ]]; then
    bad "Shortcuts actions missing (no Metadata.appintents)" "xcodebuild failed? see dist/xcodebuild.log: $(grep -m1 -E ' error: |^error: ' "$ROOT/dist/xcodebuild.log" 2>/dev/null | head -c 200)"
  else
    skip "Shortcuts actions" "need full Xcode (xcodebuild); this build used swiftc (Command Line Tools only or STROM_XCODEBUILD=0)"
  fi
  otool -L "$SHELL_BIN" 2>/dev/null | grep -q Quartz.framework && ok "native shell links Quartz (QLPreviewPanel)" || bad "native shell doesn't link Quartz.framework"
  # Language models are experimental: a normal build must not link Apple's on-device model at all.
  if ! grep -q 'NSCameraUsageDescription' "$APP/Contents/Info.plist"; then
    if otool -L "$SHELL_BIN" 2>/dev/null | grep -q FoundationModels.framework; then bad "Apple's language model is linked into a normal build" "FoundationModels must only be linked with STROM_EXPERIMENTAL=1"
    else ok "no language model in the window (FoundationModels not linked)"; fi
  else
    if otool -L "$SHELL_BIN" 2>/dev/null | grep -q FoundationModels.framework; then
      if otool -l "$SHELL_BIN" 2>/dev/null | grep -A2 LC_LOAD_WEAK_DYLIB | grep -q FoundationModels.framework; then
        ok "FoundationModels is weak-linked (Apple on-device model, macOS 26+)"
      elif [[ "${MINOS%%.*}" -lt 26 ]]; then bad "FoundationModels is linked strongly" "Strom would not start on macOS ${MINOS}–25"
      else ok "FoundationModels linked (LSMinimumSystemVersion $MINOS)"; fi
    else skip "Apple on-device model link" "the shell was built without FoundationModels (SDK older than 26)"; fi
  fi
  # Strom works with folders. It must not ask for the microphone or speech at all, and for the camera only in an
  # experimental build (STROM_EXPERIMENTAL=1).
  PL="$APP/Contents/Info.plist"
  if grep -q 'NSMicrophoneUsageDescription\|NSSpeechRecognitionUsageDescription' "$PL" || otool -L "$SHELL_BIN" 2>/dev/null | grep -q 'Speech.framework'; then
    bad "the app can ask for the microphone or speech" "Info.plist has a usage text or the shell links Speech.framework"
  else ok "no microphone, no speech recognition (no usage text, Speech.framework not linked)"; fi
  if grep -q 'NSCameraUsageDescription' "$PL"; then
    skip "camera" "this is an experimental build (STROM_EXPERIMENTAL=1): the Pilot can ask for the camera"
  elif otool -L "$SHELL_BIN" 2>/dev/null | grep -q 'AVFoundation.framework\|Vision.framework'; then
    bad "camera code is linked into a normal build" "AVFoundation or Vision is linked without STROM_EXPERIMENTAL=1"
  else ok "no camera (no usage text, AVFoundation and Vision not linked)"; fi
  otool -L "$SHELL_BIN" 2>/dev/null | grep -q UserNotifications.framework && ok "native shell links UserNotifications" || bad "native shell doesn't link UserNotifications.framework"
  otool -L "$SHELL_BIN" 2>/dev/null | grep -q 'PDFKit.framework' && ok "native shell links PDFKit (PDF text for the chat index)" || bad "native shell doesn't link PDFKit.framework" "import PDFKit should autolink it"
else
  skip "native shell checks" "this build has no native shell (browser-window variant)"
fi

# ------------------------------------------------------------------ the server from the bundle, on a private configuration
if [[ -x "$APP/Contents/MacOS/strom-server" ]]; then SERVER="$APP/Contents/MacOS/strom-server"; else SERVER="$APP/Contents/MacOS/strom"; fi
start_engine && api_section
stop_engine

# ------------------------------------------------------------------ the app window, on its own private configuration
# The shell (1.2.0 Trust) honours STROM_CONFIG: its engine inherits it, the window keeps no web data (non-persistent
# store) and saves no frame. It runs under the same private environment as the server above, with a config folder
# of its own, and is ended with SIGTERM (only the pid this script started).
window_section() {
  local WCFG="$WORK/wcfg" WINST WLOG spid epid hs gone
  assert_private_config "$WCFG"; mkdir -p "$WCFG"; assert_private_config "$WCFG"
  WINST="$WCFG/instance.json"; WLOG="$WCFG/Logs/strom.log"
  "${PENV[@]}" STROM_CONFIG="$WCFG" "$SHELL_BIN" > "$WORK/shell.out" 2>&1 &
  spid=$!; track_pid "$spid"
  for _ in $(seq 1 60); do [[ -s "$WINST" ]] && break; kill -0 "$spid" 2>/dev/null || break; sleep 0.5; done
  if [[ ! -s "$WINST" ]]; then
    bad "the app starts its engine on the private configuration" "no instance.json in the private config after 30 s"
    tail -5 "$WORK/shell.out" 2>/dev/null | sed 's/^/        /' | tee -a "$REPORT"
    return 1
  fi
  ok "the app starts its engine on the private configuration (STROM_CONFIG reaches the engine)"
  epid="$(json 'd["pid"]' < "$WINST")"
  [[ "$(json 'd.get("headless", False)' < "$WINST")" == "False" ]] && ok "the app's engine is a window engine (not headless)" \
    || bad "the app's engine says it is headless" "$(cat "$WINST")"
  hs=0
  for _ in $(seq 1 20); do grep -q "shell handshake accepted" "$WLOG" 2>/dev/null && { hs=1; break; }; sleep 0.5; done
  [[ $hs -eq 1 ]] && ok "the engine accepted the app's handshake (own shellToken and launch key on stdin)" \
    || bad "no accepted shell handshake in the engine log" "$(grep -m1 'shell handshake' "$WLOG" 2>/dev/null)"
  # AD-7: the shell announces its native services in the handshake (Power.swift)
  if [[ $hs -eq 1 ]]; then
    grep -q "native services: .*power" "$WLOG" 2>/dev/null && ok "the app announced its native service \"power\" (AD-7)" \
      || bad "the handshake named no native service \"power\"" "$(grep -m1 'shell handshake accepted' "$WLOG" 2>/dev/null)"
  fi
  kill -TERM "$spid" 2>/dev/null
  for _ in $(seq 1 30); do kill -0 "$spid" 2>/dev/null || break; sleep 0.5; done
  gone=0
  for _ in $(seq 1 30); do kill -0 "$epid" 2>/dev/null || { gone=1; break; }; sleep 0.5; done
  if [[ $gone -eq 1 ]]; then ok "the engine stops when the app goes away"
  else bad "the engine kept running after the app ended (pid $epid)"; track_pid "$epid"; fi
  [[ -e "$WINST" ]] && bad "instance.json left behind in the app's private config" || ok "the app's engine removed its instance.json"
  return 0
}

log "== App window (private configuration)"
if [[ ! -x "$SHELL_BIN" ]]; then
  skip "app window" "this build has no native shell (browser-window variant)"
elif ! grep -qa "STROM_CONFIG" "$SHELL_BIN"; then
  skip "app window" "this app shell has no private-configuration switch (built before 1.2.0 Trust); launching it would touch your real Strom"
elif [[ "$(launchctl managername 2>/dev/null)" != "Aqua" ]]; then
  skip "app window" "no window session here (e.g. over ssh); run the check in Terminal on the Mac's own screen"
else
  window_section
fi
skip "menu bar, strom:// links, Dock, Services, PDFKit bridge, quit confirmation, restart dialog" "manual checks (list below)"
skip "Shortcuts registration, Quick Look panel, Import from iPhone" "manual checks (list below)"

# ------------------------------------------------------------------ MCP server (private config + private home)
log "== MCP server"
EXP_BUILD=0; grep -q 'NSCameraUsageDescription' "$APP/Contents/Info.plist" 2>/dev/null && EXP_BUILD=1
if [[ $EXP_BUILD -eq 0 ]]; then
  # agents are experimental: a normal build must refuse to run as an MCP server
  if "$SERVER" --mcp </dev/null >/dev/null 2>"$WORK/mcp.txt"; then bad "a normal build runs as an MCP server" "agents must only exist with STROM_EXPERIMENTAL=1"
  elif grep -q "not part of this build" "$WORK/mcp.txt"; then ok "no agents: --mcp is refused in a normal build"
  else bad "--mcp failed for another reason" "$(head -3 "$WORK/mcp.txt" | tr '\n' ';')"; fi
elif [[ -f scripts/mcp_smoke.py ]]; then
  MCPW="$WORK/mcp"; mkdir -p "$MCPW/home" "$MCPW/cfg" "$MCPW/trash" "$MCPW/tmp"
  env -i PATH="$PATH" HOME="$MCPW/home" TMPDIR="$MCPW/tmp" XDG_CONFIG_HOME="$MCPW/home/.config" \
    STROM_CONFIG="$MCPW/cfg" STROM_SETTINGS_FILE=1 STROM_AI_FILE_KEYS=1 STROM_OLLAMA_LAUNCH=off STROM_TRASH="$MCPW/trash" \
    "$PY" -I scripts/mcp_smoke.py "$SERVER" --test > "$WORK/mcp.txt" 2>&1
  if [[ $? -eq 0 ]]; then ok "MCP: $(tail -1 "$WORK/mcp.txt")"
  else bad "MCP smoke" "$(grep FAIL "$WORK/mcp.txt" | head -5 | tr '\n' ';')"; fi
  # the headless Strom the MCP server started must be gone (checked by its pid in the PRIVATE instance file;
  # unrelated strom-server processes, e.g. one started by Claude Desktop, are not looked at)
  LEFT=""
  if [[ -s "$MCPW/cfg/instance.json" ]]; then
    OPID="$(json 'd["pid"]' < "$MCPW/cfg/instance.json" 2>/dev/null)"
    for _ in $(seq 1 20); do kill -0 "$OPID" 2>/dev/null || { OPID=""; break; }; sleep 0.25; done
    [[ -n "$OPID" ]] && { LEFT=1; track_pid "$OPID"; }
  fi
  [[ -z "$LEFT" ]] && ok "MCP stopped its headless Strom" || bad "MCP left its headless Strom running (pid $OPID)"
else
  skip "MCP smoke" "scripts/mcp_smoke.py missing"
fi

# ------------------------------------------------------------------ smoke suite in WebKit (its own temp home/config, --test)
log "== Smoke suite (optional, needs: pip3 install playwright && python3 -m playwright install webkit)"
if [[ $RUN_SMOKE -eq 0 ]]; then
  skip "smoke suite" "--no-smoke"
elif "$PY" -c "import playwright" 2>/dev/null; then
  # scripts/smoke.py covers the model features, which only an experimental engine has; a normal build gets the
  # normal-build suite (tree, no models, no agents), as in check.sh
  if [[ $EXP_BUILD -eq 1 ]]; then SMOKE=(scripts/smoke.py --browser webkit --binary "$SERVER" --shots "$WORK/shots"); SMOKE_NAME="smoke suite in WebKit"
  else SMOKE=(scripts/smoke_normal.py --browser webkit --binary "$SERVER"); SMOKE_NAME="normal-build smoke suite in WebKit"; fi
  if env STROM_OLLAMA_LAUNCH=off STROM_AI_FILE_KEYS=1 STROM_SETTINGS_FILE=1 TMPDIR="$WORK/tmp" \
       "$PY" "${SMOKE[@]}" > "$WORK/smoke.txt" 2>&1; then
    ok "$SMOKE_NAME: $(tail -1 "$WORK/smoke.txt")"
  else bad "$SMOKE_NAME" "$(grep FAIL "$WORK/smoke.txt" | head -5 | tr '\n' ';')"; fi
else
  skip "smoke suite" "playwright not installed"
fi

log ""
log "== Manual checks (need the real app; please try in the Strom window and note OK / problem):"
log "   [ ] the app opens with its own window and menu bar (Strom File Edit View Go Tools Window Help)"
log "   [ ] start a large copy, press ⌘Q → “1 operation is still running. Quit anyway?”; Cancel keeps Strom, Quit quits"
log "   [ ] open -n dist/Strom.app while Strom runs → the running window comes forward, no error, the second copy quits"
log "   [ ] kill -9 the strom-server process → Strom restarts it once by itself; a second kill → Restart / Show Log / Quit"
log "   [ ] strom://open?path=/tmp opens a tab; an invalid strom:// link is ignored"
log "   [ ] ⌘C on a file in Strom, then ⌘V in Finder → the file is copied there; and the other way round"
log "   [ ] drag a file from Strom to the Desktop / into a Mail message; from Finder onto a folder in Strom"
log "   [ ] right-click a file › Open With ▸ shows apps with icons; Share… shows AirDrop/Mail/Messages"
log "   [ ] Finder favorites appear in the sidebar; iCloud Drive items show the cloud badge"
log "   [ ] Finder › right-click a folder › Services › Open in Strom; Dock menu: New Tab, pinned and recent folders"
log "   [ ] Shortcuts app › search “Strom”: the Strom actions are listed and run"
log "   [ ] select a file, ⌘Y → Quick Look panel opens, arrows follow the selection in Strom"
log "   [ ] right-click a file › Tags › Red → the red dot shows in Finder too
   [ ] real Trash: move a file to the Trash from Strom → it is in the Trash and Put Back works"
log "   [ ] File › Import from iPhone or iPad (iPhone nearby); View › Tree (⌥⌘T) opens the tree, Esc closes it; Tools › Proposals Inbox"
log "   [ ] View menu has no Chat, Tools has no Run Gardener or Make Context Pack; Settings › Intelligence shows only Privacy & Load and Index"
summary
exit $?
