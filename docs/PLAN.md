# Strom — reimplementation plan after the 1.1.2 review

> **29 November 2026, owner's decisions that replace parts of this plan:** the Jantar look is dropped. Strom keeps the white macOS look, and Tree and Net are the new ones (Strom Tree 2) in that look, as shipped in 1.1.4; the design folder `docs/design/jantar` was removed. Experimental features stay out of a normal build, and there is no voice control.

Status: living document. Owner of the plan: the orchestrator agent. Delivery: worker agents, one work
package (WP) each, in separate git worktrees with disjoint file ownership. Evidence and fix sketches for every
finding ID are in `docs/review/<letter>-*.md`; this file only decides *what is done where, in which order, and how*.

Philosophy (owner's words, binding for every WP): Strom is a file manager. It does what a file manager should do.
Document *content* is for the apps that own it (Word etc.); Strom may **move, name, tag, collect and find** files,
including by meaning. Nothing changes on disk without the user (proposal + undo). Connections are local: this Mac
only, no IT, no admins. Ollama is the model of choice, other providers optional, and everything must work with no
model at all. English-only UI. No update notifications. Speculative features are proposed before they are built.

## 0. Status

| Release | State |
|---|---|
| 1.1.3 Safety | delivered: WPs T, P1, P2a, P2b, M, F, U, D merged and verified (DESIGN §21). Review F (measured quality) was stopped by a usage limit; its checks (race detector on every package, full suite with a symlinked temp folder) ran as part of the release verification instead |
| 1.1.4 | delivered: Tree and Net in the white look, folder choice, tests in the build |
| 1.2.0 | delivered with a different scope: date sorting, dark mode, native Mac look, in-app updates (Sparkle), quieter in the background (CHANGELOG). The Trust work packages below were **not** part of it |
| Trust (WPs S, L, C, X, G, O, N, A, H) | ships with 1.3.0. Engine side done: S, L, C, X, G, O and H. N and A: the Swift half and the code items of A are written, and the shell built with `swiftc` on the owner's Mac on 2026-12-07; the manual checks (`scripts/mac-check.sh`), Hardened Runtime with the signature gates, no entitlements on the Go binary, the iPhone import menu and an independent Swift review are open |
| 1.3.0 | release candidate (2026-12-08); the owner moved 1.4.0 into it, so everything of 1.3.0 and 1.4.0 below ships as 1.3.0 except SharePoint online. Done: E1–E9, local connections, storage marks, the Cloud section, SharePoint through OneDrive, Tidy with tags, Health, configuration export/import, the upgrade without a re-read. Open: see "After 1.3.0" below |

**After 1.3.0** (what remains, 2026-12-08):

* ~~**Sidebar size like Finder's**~~ done (DESIGN §11.2 "Sidebar size"): the sidebar follows System Settings ›
  Appearance › Sidebar icon size.

* ~~**System colours and appearance**~~ done (owner request of 2026-12-14, DESIGN §11.3): accent and highlight
  colour, Increase contrast, Reduce transparency, Differentiate without colour, the Mac's scroll bars and the
  inactive window, in both looks and the Tree; one set of accent tokens. To check on a Mac: docs/MAC-CHECKLIST.md §7.

* ~~**Cloud groups**~~ done (owner request of 2026-12-09, DESIGN §19.21): clusters are made apart for this Mac, each
  cloud and each network share, and cloud clusters carry the cloud icon and the cloud's name.

* **SharePoint online** (AD-10, second part): designed (DESIGN §15.8), not built; needs a Microsoft 365 account to
  test.
* **Swift items that need a Mac:** the 1.3.0 Swift additions (Edit menu in native text fields, menu validation, Full
  Disk Access sheet, trackpad bridge and haptics, the AD-7 `power` service) are written but not compiled yet: build
  and try them with `docs/MAC-CHECKLIST.md`. Also the other AD-7 services (trash, keychain, thumb, eject, iCloud),
  Hardened Runtime on every build and the signature gates (checklist §5), the iPhone import menu, App Intents and the
  universal build (full Xcode).
* **Signed releases** (DMG, in-app updates, the Homebrew cask) need an Apple Developer ID; the owner has not joined
  the Apple Developer Program (§5). Until then Strom installs from source through Homebrew (`strom-dev`).
* **Hands in front of the camera** (§4): only the experimental Pilot exists; trying it on a Mac, and its on-device
  hand pose with full Xcode, are open.
* The tree on a real MacBook trackpad, Time Machine honouring the exclusion, and Finder favorites on macOS 27
  (§5, §6).

**Status check of 2026-12-05** (code on `main` at version 1.2.0, compared with this plan; kept as a record, the
items listed as missing were all done since):

* Not in the code yet: the single-engine lock and handover (AD-2), separate credentials and the launch key
  (AD-1; the token is still embedded in every start page, so the known limitation stands), `internal/store`
  (AD-3), `internal/execx` (AD-9), "Forget this folder" / "Delete Strom Mind data" (WP O, E7), `apiVersion` and
  `capabilities` in `/api/system` (WP H).
* Update, later on 2026-12-05 (unreleased, CHANGELOG): done since then are "Forget this folder", "Delete Strom
  Mind data" and the index excluded from Time Machine (WP O, E7; DESIGN §21.9), `apiVersion`, `capabilities`,
  error codes, the mask parity vectors and a JS lint (`web/jstest/lint.test.js`, run by `check.sh`) (WP H; DESIGN §4), undo for Mind accepts, and the three credentials
  (WP C, AD-1; DESIGN §3): the token is no longer in a page opened without a launch key. The Swift half of the
  handshake (the shell sends its own shellToken and launch key) is part of WP N and needs a Mac.
  Also done, engine side: one engine per data folder with handover and versioned, crash-safe stores (WP S;
  DESIGN §12.1), the ordered shutdown, safeGo and `/api/diagnostics` (WP L; §12.4), every external process
  through `internal/execx` (WP X; §21.6), Strom Mind robustness (WP G) and the file-operation items of the
  backlog (folder rename race, cloud-only files in rule actions, one dataless helper, `STROM_CONFIG` in every
  mode, Connect to Server schemes, iPhone Inbox, Last folder). Not done: C-15 (no description found), A-12 to
  A-19 and the favorites JXA fallback (need the review documents and a macOS 27 Mac). Whether Time Machine
  honours the exclusion still needs a check on a Mac.
* Already shipped ahead of plan: FSEvents instead of polling (G2-17, planned for 1.3.0) and in-app updates
  (Sparkle; they ask before the first check, so the "no update notifications" principle is kept as far as
  automatic checks go).
* Found in this review:
  * A normal build still offered **Make Context Pack…** (context menu), the **Context Pack** button (entity and
    cluster views), **Run Gardener Now** (command palette, Proposals window) and **Chat with Your Files** / **Open
    Chat** (command palette), although its engine refuses those routes (404). **Fixed:** they are hidden unless
    `/api/system` reports models; `scripts/smoke_normal.py` checks it.
  * `scripts/smoke.py` on Linux/Chromium: 127 and 128 of 138 checks passed in two runs. **Fixed (2026-12-05):
    138 of 138.** Causes: the MCP and Ollama checks built their own engine without `STROM_EXPERIMENTAL` (so it
    refused agents and models); the Rules window dropped a rule started from a template while the saved rules were
    still loading (an app bug, behind the iPhone Inbox and "date taken" failures); and since the exit animation a
    closing window stays in the page for 0.26 s, so the WP U check found two Settings windows.
  * The README, user documentation and MCP guide described experimental features as standard, and claimed
    fixes "in 1.2.0" that did not ship; corrected in the documentation overhaul of 2026-12-05.

Added to the 1.2.0 backlog from the 1.1.3 hand-backs: `STROM_CONFIG` honoured in shell mode and a
private-configuration switch in the Swift shell (non-persistent web data, no frame autosave), so the window checks
of the Mac check return (T) · bare 4-digit years as entities; lifetime of merge undo data (M) · JXA read fallback
for Finder favorites once the macOS 27 file name is known; cloud-only files in the compress/extract rule actions;
A-12 to A-19; folder rename race (F) · tests for the MCP process limits; hidden counts removed at the source in
`chat_api.go`; Settings text for share roots (P1) · one dataless helper for fsapi and platform; hard links in the
privacy evaluator; saved outdated Anthropic model names flagged (P2a) · orphaned passage files; the rest of B3-17;
`ReconcilePassages` through `allowedReal`; an Off folder forgets file names too (owner decision, 2026-11-28: Off means
invisible to Strom Mind, so such files never reach search by meaning, the tree, a model or an agent; Folders still
lists them; PRIVACY.md to match) (P2b) · C-15
fallback cleanup; Connect to Server schemes limited in Go too (U).

Added to 1.2.0 by owner decisions of 2026-11-28: ~~**Jantar as the app's look**~~ (dropped on 2026-11-29, see the
note at the top; confirmed again on 2026-12-05) · **the index
survives format changes** (his request in the plan document: "keep the scanning there and not deleted in some secured
safe local way, no internet"): a change of `snapshotVersion` or `passageStoreVersion` converts the index in place,
the previous copy stays in the same 0700 folder until the new one has been read back and checked, and only then is
removed; never a silent rescan; nothing leaves the Mac and the Time Machine exclusion stays.

## 1. Architecture decisions (AD)

**AD-1 Three credentials, chosen by job.** (D-02, G1-01/02/03, G2-02, G2-13, B2-04, B2-23, A-20)
* `shellToken` — shell ↔ engine. Generated by the Swift shell, written as the first line of the engine's stdin
  (`{"v":1,"shellToken":"…","launchKey":"…"}`), never in argv/env/disk. Authorises everything plus, exclusively,
  the native-bridge endpoints (`/api/mind/apple*`, `/api/mind/native*`, future `/api/native/*`).
* `uiToken` — page ↔ engine. Random per engine start, memory only. `GET /` embeds it **only** when the request
  carries a valid `?k=<launchKey>`; in the Strom app's window the page keeps it in `sessionStorage` (origin =
  host+port, survives reload; a browser keeps it in memory only, because Chromium writes `sessionStorage` to the
  profile on disk) and strips `k` with `history.replaceState`. `GET /` without a key returns the page without a token (page shows
  "open Strom from the app / use the link printed in the terminal"). Browser mode: the engine generates the launch
  key itself and prints the launch URL on stdout. One code path for shell and browser, testable on Linux.
* `clientToken` — CLI and MCP. The only credential in `instance.json` (0600). Allow-list: `/api/ping`,
  `/api/remote`, `/api/handover`, and the MCP route set; the MCP visibility filter is forced by the credential
  (the `X-Strom-Client` header becomes a label, not a boundary). Everything else: 403 `code:"scope"`.
* A route × credential table test: every registered route must be classified; default for `clientToken` is deny.
* Later (1.3): accept the launch cookie-less `t=` only for raw/thumb/events as today; per-client approval list.

**AD-2 One engine owns the data folder.** (H-01, B3-04, D-04, B2-10)
`flock(LOCK_EX|LOCK_NB)` on `<config>/strom.lock` for the engine's lifetime. `instance.json` gains `v`, `headless`.
App start with a headless owner: `POST /api/handover` (clientToken) → headless engine saves, removes
`instance.json`, exits → app engine takes the lock (wait ≤ 5 s). App start with an app-owned owner: second
instance activates the first and exits. `--mcp` never starts an engine while a live one exists; its headless
engine handles SIGTERM and exits when the MCP client goes away.

**AD-3 Stores are versioned, quarantined, backed up.** (H-02, H-05, H-06, B3-01, B3-21)
New `internal/store`: `WriteAtomic` (temp + fsync + rename + dir fsync), `LoadJSON/SaveJSON` with `version`,
`migrate(from)` chain, corrupt file → `<name>.corrupt-<ts>` (keep 3) then `<name>.bak` (previous generation);
newer version → never overwritten, store runs read-only with a banner. Replaces the 8 hand-rolled writers.
`privacy.json` unreadable and no valid backup → fail closed: Mind paused, agents see nothing, banner.

**AD-4 Ordered lifecycle, visible failure.** (H-03, H-04, B3-15, D-03, D-06, A-06, G1-11)
Root context → Mind / jobs / watchers. Shutdown = stop accepting → cancel jobs (journal consistent) → save →
cancel → join ≤ 3 s → unlock. `safeGo` (recover + log + degrade) for every background loop; fatal output goes to
`strom.log`; server timeouts (`ReadHeaderTimeout`, `IdleTimeout`). Shell: unexpected engine exit → dialog
(Restart / Show Log / Quit), one automatic restart; quit with running jobs → confirmation; SIGTERM, 10 s, SIGKILL.
`/api/diagnostics` (store versions and sizes, lock owner, queue, last errors, paths redacted on request).

**AD-5 One privacy evaluator, by file identity.** (G1-04, B2-03, H-05, B-01, B-03, B-04, B3-09)
`ai.Privacy` decides by *identity containment*: a path is inside a configured folder when one of its existing
ancestors is the same file (device + inode, `os.SameFile`) as that folder — correct for case-insensitive and
normalisation-insensitive APFS, symlinks and firmlinks; cached per parent directory; for vanished paths the
deepest existing ancestor decides. Most specific folder wins; ties → most restrictive. No second implementation
anywhere (`mcp_filter` only calls it: the engine's `ai.Privacy` and a read-only `ai.LoadPrivacyView` of the file;
the stricter answer wins). "Local" provider = loopback or Unix socket only; any other address is
"network" and needs level Cloud. Anything derived (entities, cluster labels, proposals, vocabulary, digests,
chat history) carries the level of its sources and is cut to what the destination may see. Folder → Off purges
its derived data at once.

**AD-6 One read gate for file content.** (B-02, A-01, B3-17)
`platform.Readable(path, fi) (ok, reason)`: regular files only (no FIFO/device/socket), never dataless
(`SF_DATALESS`, "in the cloud — not downloaded"), size caps by caller. Every background content read goes through
it: Mind extraction/metadata/passages/on-demand/packs, thumbnails, Duplicates, Compare, rules metadata,
Multi-Rename tokens, preview. Only an explicit user action may download (preview shows a Download button).
Extraction work is bounded in time *and* memory (decompression caps).

**AD-7 Native services behind capabilities.** (G2-03/06/07/11/12/17, A-03, G1-07, D-12)
The shell announces `caps` in the stdin handshake; the engine uses a service when the capability exists and the
command-line fallback otherwise (headless, MCP, Linux). Services, one per release step: `trash`
(`NSWorkspace.recycle`, returns Trash URLs → real undo), `keychain` (Keychain Services), `power` (Low Power Mode,
thermal state, battery → indexing pauses), `thumb` (`QLThumbnailGenerator`), `eject`, `icloud` (download/evict).
Each service is a separate Swift file with a static review before it ships.

**AD-8 Apple platform baseline.** (G2-01/04/05/08/09/10/15/16, D-10, D-11, D-13, G1-06, G1-13)
Hardened Runtime on every build (switch `STROM_HARDENED=0` as escape hatch), entitlements minimal (none on the Go
binary), verification gates after signing, optional local signing identity script, `process.qualityOfService =
.utility` for the engine, derived index excluded from Time Machine, bridge accepts main-frame messages from the
engine origin only, external URLs limited to an allow-list of schemes, `applicationSupportsSecureRestorableState`,
truthful usage strings and privacy manifest, Full Disk Access guidance that does not depend on the deep link.

**AD-9 Hardened process runner.** (G1-05, H-13, A-11, B-11)
One `internal/execx`: absolute tool paths, minimal environment, `CommandContext` with a timeout policy, output
caps. No tool is resolved through `PATH`; Ollama is started only from a verified location and never killed by
name (`pkill`).

**AD-10 SharePoint: through OneDrive first, online second.** (owner request and decision, 2026-11-26)
* *Through OneDrive (local, 1.3.0).* Discover the File Provider roots under `~/Library/CloudStorage/`
  (`OneDrive-<Tenant>`, `OneDrive-SharedLibraries-<Tenant>`, shortcuts inside OneDrive). Build the map
  local folder <-> SharePoint URL from OneDrive's own sync settings where they are readable, else from the
  "<Site> - <Library>" folder names; never guess silently (an uncertain match is shown as such). "Open SharePoint
  link…" parses the common URL forms (`/sites/<site>/<library>/<path>`, `/:f:/r/…`, `AllItems.aspx?id=` /
  `RootFolder=`, Teams file links), opens the matching local folder, and for a library that is not synced explains
  the one step in the browser (Sync / Add shortcut to My files). "Copy SharePoint link" and "Open in SharePoint" for
  items in synced libraries. Sidebar section "SharePoint". No sign-in in Strom, nothing leaves the Mac, cloud-only
  files are never read in the background (AD-6).
  **Done (2026-12-08, branch `claude/v13-sharepoint`; DESIGN §15.3):** settings map, link parser, Go › Open SharePoint
  Link…, context menu, sidebar labels. Decision: no separate "SharePoint" sidebar section — the libraries are the same
  folders the Cloud section roots, so known libraries are labelled there with site and address instead.
* *Online (remote, read-only, 1.4.0; needs AD-1).* A signed-in web session owned by the Swift shell: Microsoft's own
  sign-in page in a web view with a separate data store per SharePoint host; no app registration, no password seen or
  stored by Strom. Listing through SharePoint's REST interface inside that session, exposed to the engine as a
  native capability `sharepoint` (AD-7) that only the shell credential can call. Linked libraries are virtual
  read-only folders (names, sizes, dates): preview and Quick Look fetch one file on demand into a private cache
  that is emptied on quit; Open hands the URL to Word/Excel/the browser; Copy to this Mac is a normal job. No
  upload, rename or delete in the first version. Strom Mind does not index linked libraries (level Off by
  default, not changeable to Cloud); agents never see them. Sign out removes the session. A tenant whose
  conditional-access rules refuse an embedded sign-in gets a clear message and the browser fallback.

## 2. Releases and work packages

Verification for every release (orchestrator): `go vet` (linux + `GOOS=darwin`), `go test -count=1 ./...`,
the same with `TMPDIR=/tmp/vartmp` (symlinked temp), `go test -race` on changed packages, `scripts/smoke.py`
(Chrome here, WebKit on the Mac), `scripts/mcp_smoke.py`, diff review of every WP, static Swift review by a
second agent for any Swift change. The owner's Mac run (`check-strom.sh --full`) is the last gate.

### 1.1.3 — Safety (no Swift change, so the Mac build cannot break)

| WP | Scope | Findings | Owns |
|---|---|---|---|
| T Tooling | Mac check on a private config (never the owner's data, rules, settings or running app); honest PASS/FAIL; race gate; Linux one-command check; stray binary out of git; build number in zip builds; precise process kill; atomic install | D-01, D-11, D-16, E-12, E-13, H-14, H-15, G1-13, G2-16 | `scripts/*.sh`, `check-strom.sh`, `build-strom.sh`, `.gitignore`, new `check.sh` |
| P1 Agent boundary | Every agent-reachable route decides by the resolved file behind a node/proposal/pack; no totals, names or evidence from hidden folders; proposals only on visible files; share-root listing; agent side effects removed or bounded; Off-canary test over all tools, resources and routes | B2-01, B2-02, B2-06, B2-07, B2-08, B2-09, B2-13, B2-15, B2-16, B2-17, B2-21, B2-22, B2-24, B2-25, B3-03, B-08, E-15, G1-14 | `internal/fsapi/mcp_filter.go`, `mcp_api.go`, `mind_api.go`, `internal/mcp/**` |
| P2 Model boundary | AD-5 evaluator; AD-6 gate on the Mind side; local = loopback; no hidden names in prompts; history provenance; purge on Off; gardener back-off; honest transparency log; current cloud defaults | B-01, B-02, B-03, B-04, B-05, B-07, B-09, B-10, B-11 (no pkill), B2-03, B2-05, B2-11, B2-19, B3-09, G1-04, G1-09 (purge) | `internal/ai/**`, `internal/mind/**` except M's files, `internal/fsapi/chat_api.go`, `ai_api.go` |
| M Proposal safety | "Version" and merge proposals only on proven sets; accept re-checks; no junk entities; stable signatures; agent proposals bounded and labelled | B3-02, B3-10, B3-11, B3-12, G1-08 (engine) | `internal/mind/proposals.go`, `rules.go`, `infer.go`, `cluster.go` |
| F File operations | Replace keeps the old file until the new one is complete; restorable Trash through Finder; sync re-plans before it writes; cross-device move; saved-search injection; AD-6 gate in thumbnails/duplicates/compare/rules/rename/preview; timeouts; favorites diagnostics; CSP additions | A-01..A-05, A-07..A-19, D-07 (Go), E-06, G1-10, H-13 (fsapi) | rest of `internal/fsapi/**`, `internal/platform/**`, `internal/finder/**` |
| U Window | Sidebar headers (mousedown toggle, no needless re-render, keyboard, aria), smart-folder close/hide, dead controls removed, last folder works, bidi names, proposal cards show every target and the source, favorites warnings shown, true About text, current labels | C-01..C-08, C-11..C-20, E-01, E-03, E-04, E-17, A-04 (UI), G1-08 (UI), B2-24 (UI) | `web/static/**`, `scripts/smoke.py` |
| D Texts (after merge) | README, PRIVACY.md, docs/MCP.md, DESIGN contradictions match the app as built; no test-data names; third-party notices | E-02, E-05, E-09, E-10, E-14, C-10, B2-20, H-09 (text), G2-10 (text), D-17 | `README.md`, `PRIVACY.md`, `docs/*.md` |

Rule for all WPs: never edit a file you do not own. A helper needed in a foreign package goes into a **new file**
named `<wp>_*.go` there. No Swift, no version bump, no DESIGN.md edits (the orchestrator integrates).

### 1.2.0 — Trust (security and architecture; small Swift changes)

| WP | Scope | Findings |
|---|---|---|
| S Stores + single engine | AD-2, AD-3 | H-01, H-02, H-05, H-06, B3-01, B3-04, B3-21, D-04, B2-10 |
| L Lifecycle + diagnostics | AD-4 | H-03, H-04, H-18, B3-15, A-06, G1-11, D-03 (Go), D-06 (Go) |
| C Credentials | AD-1 (Go, JS, CLI, MCP, tests) | D-02, G1-01, G1-02, G1-03, G2-02, G2-13 (limited key), B2-04, B2-23, A-20 |
| X Process runner | AD-9; keys never in argv | G1-05, G1-07 (argv), G2-03 (argv), H-13, A-11, B-11 |
| G Mind robustness | retry after model failure, facts do not decay, offline roots kept, symlinked roots, bounded extraction, undo for Mind accepts, caps and expiry | B3-05, B3-06, B3-07, B3-08, B3-13, B3-16..B3-20, H-10, B-05 rest |
| O Mind data controls | "Delete Strom Mind data", "Forget this folder", index excluded from Time Machine. Indexing stays automatic from the first start (owner decision, 2026-11-26); PRIVACY.md and the first-run card say plainly what is indexed | E-02 (text), H-09, G1-09, G2-12 |
| N Mac app (Swift) | handshake + launch key, standard Edit menu (⌘C/⌘X/⌘V), menu validation, quit confirmation, restart dialog, bridge checks, notifications delegate, iPhone import menu, secure restorable state | D-03, D-05, D-06, D-08, D-09, D-10, D-12, D-15, G1-06, G2-15, G2-18, C-07 (menu) |
| A Apple build | AD-8 (scripts, plists) | G2-01, G2-04, G2-05, G2-08, G2-09, G2-10, G2-11 (QoS), G2-16, D-13 |
| H Contracts | `/api/system {apiVersion, capabilities}`, error codes, JS↔Go mask parity vectors, JS lint | H-08, H-11, H-12, H-16 |

Order: S → L → C (all touch start-up) ∥ G, O, X; then N and A; then an independent Swift review.

**Swift changes handed back by the engine work packages** (WP N; all in `macos/Sources/AppDelegate.swift`).
**Update 2026-12-05: all four are written** (branch `claude/swift-shell`; DESIGN §3, §12.4, §14). They were written
without a Swift compiler or a Mac; **the shell with them built with `swiftc` on the owner's Mac on 2026-12-07**. The
manual checks that `scripts/mac-check.sh` prints (`check-strom.sh --full`) are still to be reported. As written: the shell waits for both `STROM_URL=` and
`STROM_HANDSHAKE=ok` before it loads the page with its own key (the engine accepts that key only after it has read
the handshake); the restart after an unexpected exit is guarded by an engine generation counter; an exit with status
0 before any URL counts as `STROM_ACTIVATED` (its line can arrive after the exit); the quit check reads
`GET /api/jobs` with `StromServerInfo`'s token (open to the shellToken and the uiToken: route class "ui"). With
WP A's code items (engine QoS, bridge origin check, secure restorable state, privacy manifest) and WP N's
notification delegate. Original hand-back text:

* *Credentials (C).* In `startServer()`, right after the process starts: make a shellToken and a launch key (32
  random bytes each, `SecRandomCopyBytes`, hex) and write `{"v":1,"shellToken":"…","launchKey":"…"}` plus a newline
  to the engine's stdin. In `consume(_:)`: load `http://127.0.0.1:<port>/?k=<own launch key>`; on the line
  `STROM_HANDSHAKE=ok` set `StromServerInfo` to the origin without a query and the shellToken, then start
  `AppleModelBridge` and `NativeExtractBridge`; keep `fetchToken` only as a fallback after about 5 s. Until then,
  scripts in Strom's own window can still reach the native bridge.
* *One engine (S).* A second app copy (`open -n`) shows the existing window but then reports "server stopped
  unexpectedly". Add `activatedElsewhere`; on the line `STROM_ACTIVATED` set it and quit; in `serverExited` quit
  quietly when it is set.
* *Lifecycle (L).* `stopServer()`: wait up to 10 s after SIGTERM, not 1.5 s, through `applicationShouldTerminate`
  returning `.terminateLater`. `serverExited`: exit status 0 after a URL arrived means Quit Strom; anything else is
  unexpected: restart once automatically, the second time ask (Restart / Show Log / Quit). Quit confirmation: ask
  `GET /api/jobs` (about 1 s) and confirm when operations are still running. Use the shellToken once (C) lands.
* *Private configuration (F).* With `STROM_CONFIG` set, use non-persistent web data and no frame autosave, so the
  window checks of `scripts/mac-check.sh` can run again.

*Still open in WP N and WP A after the update of 2026-12-05:* the standard Edit menu (⌘C/⌘X/⌘V in native text
fields), menu validation and the iPhone import menu (their review notes, `docs/review/`, are not in the repository,
and menu routing cannot be checked without a Mac); Hardened Runtime on every build with `STROM_HARDENED=0` and the
signature gates in `scripts/build-mac.sh` (an ad-hoc signature with the hardened runtime may refuse to load the
Sparkle framework and needs the Apple Events entitlement too: to be tried on a Mac); no entitlements on the Go
binary (today `sign` gives it the shell's); Full Disk Access guidance that does not depend on the deep link.
Done in code besides the four items: engine `qualityOfService = .utility`; bridge messages only from the main
frame on the engine's origin; external URLs were already limited to `http`, `https`, `mailto` and
`x-apple.systempreferences`; `applicationSupportsSecureRestorableState`; privacy manifest declares SystemBootTime
(35F9.1); the Apple Events usage text no longer claims the sidebar favorites; a notification-center delegate.
*Update 2026-12-08 (branch `claude/v13-swift`, DESIGN §15.8):* done in code, waiting for the Mac test in
`docs/MAC-CHECKLIST.md` (not compiled yet) — the Edit menu reaches native text fields (and the Tree's search box), menu validation from
the page (`stromNative.menuState()`), Full Disk Access steps in a sheet with Reveal Strom in Finder (Help › Full
Disk Access…, Settings › Security › Show Steps…). Still open: Hardened Runtime on every build and the signature
gates, no entitlements on the Go binary (the steps to try them by hand are checklist §5; the build script is
unchanged until they pass on a Mac); the iPhone import menu.

### 1.3.0 — Native services and search by meaning

AD-7 services (trash, keychain, power, thumbnails, eject, iCloud) — `power` done and `caps` in the handshake
(2026-12-08, DESIGN §15.8); the job channel for trash, eject and thumb is designed there, not built; FSEvents instead
of polling (G2-17);
`fsapi` typed state and test mode (H-07); the extensions E1–E7 below; SharePoint through OneDrive (AD-10, E8).

* **Storage marks** (owner request: "make also some distinction (colour/graphic) for objects that are internet …
  essential"): done — every item shows whether it is only on this Mac, synced, online only, on a network share or on
  another disk (lists, sidebar, path bar, Get Info, preview, Tree and Net), with a legend and an "Only on this Mac"
  filter (DESIGN §15.7).
* **Leave guard** (owner concern: "if I connect to SharePoint somewhere else, no files and documents may be
  replicated there"): done — every write that would put local data into a synced folder or onto a share asks first
  (one dialog for copy, move, drop, Collect, extract, compress, sync, tags, packs, exports), rules need the
  destination allowed once, agents can't confirm, the allowed folders are listed in Settings › Privacy & Security;
  audit table in PRIVACY.md, canary test (DESIGN §23). Extended on the owner's decision of 2026-12-13: done — tags
  set by hand and by a folder rule ask on synced files, names Strom proposes ask inside a synced folder, and Tidy
  Folder is off for cloud folders unless Settings › Privacy & Security allows it (DESIGN §22.6, §23.2).
* **Snapshot review, search by meaning** (M1, m1, m5): done — a search by meaning is saved as a Smart Folder and
  run again by meaning (Save is offered only where a view has a saved form); its text search uses word forms and a
  document-type word filters only when nothing else is asked; result rows get their entries in one batch (DESIGN
  §19.19, §22.3).

Trackpad bridge (Swift, for E9): the shell forwards what a web page never sees, AppKit's `smartMagnify(with:)`,
`quickLook(with:)` and `swipe(with:)`, and as a fallback `magnify(with:)` and `rotate(with:)`, to
`StromSpaceCam.gesture(kind, x, y, value)`; and it plays the trackpad's haptics (`NSHapticFeedbackManager`) when
the Map asks (a tick on settling on an aisle and on each sort step). No new permission. Static review like every
Swift change, and a trackpad checklist printed by `check-strom.sh --full`, because nothing here can press a trackpad.
**Done in code (2026-12-08, `claude/v13-swift`, DESIGN §15.8), waiting for the trackpad:** `spacecam.js` and the
overrides in `StromWebView.swift`; magnify and rotate only where the page has no gesture events (WebKit has them);
haptics tick on a branch, thud on prune, level on a face change; a swipe turns Tree ↔ Net. The checklist is
`docs/MAC-CHECKLIST.md` §2, printed by `check-strom.sh --full`.

### 1.4.0 — Connections (moved into 1.3.0 on 2026-12-08)

* **SharePoint online** (decided 2026-11-26): AD-10, second part. **Open, the one item not in 1.3.0.** Settings ›
  Connections lists linked libraries with Sign out. Design written (DESIGN §15.8, 2026-12-08); building it needs a
  Microsoft 365 account to test.
* **Local connections** — done in 1.3.0 (moved by the owner; DESIGN §19.20): `.eml`, `.msg`, `.vtt`, `.ics`,
  `.vcf` as indexed items (people, threads, meetings in the graph); Settings › Intelligence › Connections with
  Detect. No accounts, no network. Agents (review blocker B1, done): people, threads and meetings only through a
  connection file the agent can see, named from those files, opaque ids, no addresses (DESIGN §19.20 "Agents").

## 3. Unfinished parts: finish or remove

| Part | Decision |
|---|---|
| Settings › Max workers (no effect) | done: the control is gone (key stays accepted) |
| Edit › Redo (no effect) | done in code (1.3.0, DESIGN §15.8): Redo acts in text fields and is dimmed in the file list; Mac test open (MAC-CHECKLIST §1). Real redo of file operations only if the owner asks |
| New windows open › Last folder (no effect) | done: the page saves the last folder and the next start opens it |
| Greyed AirDrop / Recents / Network in the sidebar | done: left out of the sidebar |
| Menu items never disabled | done in code (1.3.0, menu validation from the page, DESIGN §15.8); Mac test open (MAC-CHECKLIST §1) |
| Finder favorites: write "experimental", `move` missing | read-only until reading works on macOS 27; then finish |
| Import from iPhone: no Inbox folder, no instructions | web side done: the rule template creates "Strom Inbox" in iCloud Drive and explains it; native instructions need Swift (WP N) |
| Engine functions without UI (`mind/query`, link/unlink, ignores, max files per folder) | done (1.3.0): search by meaning and Find Similar on top of the query engine (`/api/mind/search`, `/api/mind/similar`), Link To… / Unlink with ⌘Z, the skip list and files per folder in Settings › Intelligence › Index (DESIGN §19.19) |
| Routes with no caller (`finder/prefs`, `mind/recluster`, `mind/proposals/run`, `packs`, `digest`) | done: `recluster`, `packs` and `digest` removed, `finder/prefs` already gone, `proposals/run` answers only in test mode; none reachable by agents (`TestRoutesWithNoCaller`) |
| Undo for Mind accepts (link, entity, merge, cluster, watch folder) | done: from the toast and the Proposals window, kept 30 days / newest 50 (DESIGN §21.5) |
| README/docs claims that are not true (gallery view, privacy badge, 13 of 15 tools, "agents only propose") | correct (1.1.3) |
| Xcode project, App Intents, universal build never built | needs full Xcode: owner decision. `release-mac.sh` now refuses to publish without them (Intel users would get an app that does not open) |
| Release gates of DESIGN §13 (race, WebKit smoke) | wire into the check scripts (1.1.3) |

## 4. Extensions that fit the philosophy

Build in 1.3.0 (completions of what exists):
E1 search by meaning in the search box (results are normal file rows) **(done: the Meaning scope, DESIGN §19.19)** · E2 Find Similar **(done)** · ~~E3 Collect results, an
entity or a cluster into a folder as copies, moves or aliases, with preview and one undo~~ (done, DESIGN §22) · E4 Czech/German/English
word forms and compounds in the model-free engine (B2-12; done: per-language keys, German compounds against the index vocabulary, passage index format 2; review 1 M2/M3 done: the upgrade converts vectors from what is stored and reads only what it must, at the lowest priority; the word index is built in the background, purges never wait) · E5 Strom health panel and redacted diagnostics (done: Settings › Health, DESIGN §12.6; review 1 m4: connections (kinds on, counts), upgrade progress and storage probe stalls done) ·
E6 export/import of the owner's configuration (rules, pins, workspaces, smart folders, settings) (done: DESIGN §12.7) · E7 "Forget this
folder" and "Delete Strom Mind data" (done: DESIGN §21.9) · E8 SharePoint through OneDrive (AD-10; done) · E9 **Tree and Net** (owner requests of 2026-11-27 and 28; replaces the
aisles and floors studied on the way; **done**: Tree and Net shipped in 1.1.4, the trackpad bridge of 1.3.0 waits for a
trackpad, see §2): the second face of E1, turned, climbed and entered with the trackpad. His
words: trackpad use is "absolutely imperative", "Minority report style", "something that does not exist yet", "space
and time and topics like in a 3/4d space", and "it should be like a brain - the more you work with something the
more it will be shown at the beginning as a highway to most used files and favorites". A switch at the top right:
"Folders | Tree | Net".
* **Tree**: the trunk is time, a branch is a topic (or a label, a person, a kind: chosen on the left), a leaf is a
  file at the height of its time, the roots are the places. **Net** (he chose "both, switchable"): the same files with
  no trunk, around the search in the middle; the more a file is used, the nearer the middle it sits.
* **It learns from use**: the way to a much used file is a highway, the way to a favorite is amber; files opened in
  the same sitting are wired together; a way that is no longer used fades over weeks, a favorite's way does not.
  At the beginning the highways are what is seen first. Typing shrinks both faces to what contains the typed part.
  On the right: most used and favorites for today, this week, all time. On the left: what a branch stands for.
* **One rule for the hands**: what you look at follows the fingers (two fingers turn and climb, a pinch brings the
  leaf under the fingers closer, a click goes there). Something is always on screen. The camera maths and the input
  rules moved into `web/static` (the design folder they came from was removed on 2026-11-29, see the note at the
  top).
* **Where use comes from**: Strom's own record of what is opened, moved and previewed through it is the base. A check
  script (`scripts/usage-check.sh`, owner runs it) measures how much macOS already knows (`kMDItemUseCount`,
  `kMDItemUsedDates`, Finder tags, authors) before any of it is relied on.
* Acceptance: every gesture works on a real MacBook trackpad in the app window; the same set is always available as
  a plain list for keyboard and VoiceOver; Reduce Motion makes every move instant; the layout comes from the engine
  and is capped at about 150 leaves in view. **Base without any model**: BM25 + lexical vectors + word forms (E4) for
  relevance, entity rules and lexical clusters for topics, matched terms as the "why". **A model only improves**:
  embeddings, plain-language topic names, one-line summaries, "ask about this branch". Privacy as everywhere: Off
  folders never appear, cloud-only files appear by name only. Files are real files (preview, Quick Look, drag out,
  context menu, Collect).

Accepted by the owner on 2026-11-28 (to be placed in releases): ~~**Tidy Folder** (a proposed structure for a messy
folder, shown whole, undone in one step)~~ (done in 1.3.0, DESIGN §22; on the owner's request of 2026-12-08 also with Finder tags instead of or as well as
folders: done in 1.3.0, DESIGN §22.5) · ~~**topics written as Finder tags**~~ (done in
1.3.0) · **⌘P jump by meaning** (done in 1.3.0, DESIGN §19.19) · ~~**save a narrowed tree as a smart folder**~~ (done in 1.3.0, also for a meaning search) · **hands in front of the camera** as an experiment (an optional switch, off by
default, on-device hand pose, nothing stored; after the tree is in the app; needs full Xcode; the Pilot of experimental
builds is the first step, a try in front of a real camera on a Mac is open) · local connections
(accepted 2026-11-26; done in 1.3.0). Declined: folders by example · per-client approval list of agents.

## 5. Owner decisions

Decided: indexing stays automatic (2026-11-26) · local connections: yes (2026-11-26; shipped in 1.3.0, which absorbed 1.4.0 on 2026-12-08) · built-in actions: keep
Convert to JPEG and Resize images; Open in VS Code and Git status become examples that are off by default
(2026-11-26; C-09, E-16) · ~~Jantar in the app in 1.2.0~~ (dropped 2026-11-29) · Off folders forget names too · the index is converted and
a copy kept on a format change · **no** local signing identity (macOS keeps asking for permissions after each build;
his choice) · **full Xcode: yes, he installs it** (universal build, App Intents for Shortcuts, XPC helper for
document parsing G1-12/G2-14 are planned for a later release; tell him when the install is needed) · minimum
macOS 13 (follows from his Mac running 27) (all 2026-11-28).

Open: whether anyone else will run Strom ("not decided", 2026-11-28). Until then: no Apple Developer Program, no
licence text, built as for one user. Signed and notarized releases (DMG, in-app updates, the Homebrew cask) wait for
this decision, because they need an Apple Developer ID.

Waiting for his hands: the tree on a real MacBook trackpad (does the tree coming round during a pinch help or disturb;
is the sideways pace right; does anything jump when a pinch starts during a flick); the 1.3.0 Swift additions,
compiled and tried with `docs/MAC-CHECKLIST.md`.

## 6. Open inputs

Finder favorites on macOS 27: output of `ls -la ~/Library/Application\ Support/com.apple.sharedfilelist/ | grep -i favorite`.
Review F did not finish (see §0).
