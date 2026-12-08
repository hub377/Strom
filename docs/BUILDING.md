# Building and releasing Strom

This document is for developers and whoever publishes releases. To simply install Strom, see the
[README](../README.md#install).

**Contents:** [Architecture](#architecture) · [Requirements](#requirements) · [Build and install on a Mac](#build-and-install-on-a-mac) ·
[Checks](#checks) · [Development server](#development-server) · [Build variants](#build-variants) ·
[Signing and notarization](#signing-and-notarization) · [Updates (Sparkle)](#updates-sparkle) ·
[Publishing a release](#publishing-a-release) · [Documentation screenshots](#documentation-screenshots)

## Architecture

| Part | Where | What |
|---|---|---|
| Engine | `main.go`, `internal/` | One Go binary, standard library only. Serves the embedded interface and a JSON API on `127.0.0.1` with a random per-launch token |
| Interface | `web/static/` | HTML, CSS and JavaScript, embedded in the engine |
| Mac app | `macos/Sources/` | Swift/AppKit app: window, menus, Dock, Quick Look, drag and drop, and the bridge to native services |
| Tooling | `scripts/`, `build-strom.sh`, `check*.sh` | Build, test, smoke test, release |
| Homebrew tap | `Formula/strom-dev.rb` | Builds the latest release tag on the user's Mac (`--HEAD`: `main`); bump `tag` and `revision` with each release |

Go packages: `fsapi` (file operations and the HTTP API), `mind` (Strom Mind), `ai` (language models,
experimental), `mcp` (agents, experimental), `finder`, `platform`, `cli`, `appdirs`. The full specification is
[DESIGN.md](DESIGN.md).

## Requirements

- Go 1.24 or later (`brew install go`). The first build of the Mac app downloads the pinned Sparkle release for
  the updater once (see [Updates](#updates-sparkle)); offline, the updater is left out and the build says so.
  `STROM_UPDATES=0` builds without the updater and without any network access
- On a Mac: the Command Line Tools (`xcode-select --install`). Full Xcode is optional for your own builds; it
  adds the Shortcuts actions (App Intents) and an Intel build of the app window. Publishing a release needs it
- For the browser smoke tests: Python 3 with Playwright (`pip3 install playwright`) and Chrome or WebKit

## Build and install on a Mac

```sh
git clone https://github.com/hub377/Strom.git strom && cd strom
bash build-strom.sh           # builds, smoke-tests the build, installs into /Applications and starts Strom
```

`build-strom.sh` asks before it quits a running Strom. `--no-install` builds without installing. The engine's
tests (`go test`) run the first time a version is built on this Mac; `--all-tests` runs them every time and also
fails when the window part of the smoke test cannot run, instead of reporting it as skipped (the release script
uses it). The full build log is `dist/build.log`.

To build only the app bundle and archives:

```sh
scripts/build-mac.sh          # → dist/Strom.app, dist/Strom.dmg, dist/Strom-mac.zip,
                              #   dist/strom-linux-amd64, dist/SHA256SUMS
```

`Strom.app` contains the engine as one universal binary (`strom-server`: Apple silicon and Intel merged with
`lipo`, or `scripts/fatmerge` off a Mac); macOS runs the part for its processor. The version
comes from `main.go`; the build number (`CFBundleVersion`) comes from `$STROM_BUILD` or
`git rev-list --count HEAD`. The bundle includes the `Info.plist` privacy purpose strings and
`Contents/Resources/PrivacyInfo.xcprivacy`.

| Built with | Minimum macOS | App window |
|---|---|---|
| Command Line Tools (`swiftc`) | 12.0 | Apple silicon only |
| Full Xcode (`xcodebuild`) | 13.0 | Universal, with Shortcuts actions |
| `STROM_NATIVE=0` (browser-window variant) | 11.0 | Opens in the browser |

## Checks

```sh
go vet ./... && go test ./...        # unit tests (also on Linux)
bash check.sh                        # one-command check; also runs on Linux
bash check-strom.sh                  # quick check on the Mac
bash check-strom.sh --full           # adds the race detector and the Mac check
python3 scripts/smoke_normal.py      # browser smoke test of a normal build
python3 scripts/smoke_guards.py      # destructive actions need a deliberate act (browser)
python3 scripts/smoke.py             # full browser smoke test (experimental engine)
python3 scripts/mcp_smoke.py         # agents (MCP) smoke test
```

`check-strom.sh` writes its report to `dist/coding-check.txt` and copies it to the clipboard. The Mac check runs on
a private temporary configuration and never touches your Strom data, settings or running app. Checks that need
the real app window are reported as skipped. `--full` ends with what only hands can check (menus, the trackpad in
the Tree, Full Disk Access): the **[Mac test checklist](MAC-CHECKLIST.md)**, which also lists what changed in the
Swift shell for 1.3.0.

Release verification (see [PLAN.md](PLAN.md#2-releases-and-work-packages)): `go vet` for Linux and
`GOOS=darwin`, `go test -count=1 ./...`, the same with a symlinked `TMPDIR`, `go test -race` on changed packages,
both smoke tests, and finally `check-strom.sh --full` on a Mac.

## Development server

```sh
go run . --no-browser --start ~      # prints STROM_URL=http://127.0.0.1:PORT/ — open it in a browser
open dist/Strom.app                  # the built app
```

| Flag | Meaning |
|---|---|
| `--start <path>` | initial folder (`~` supported); without it the **New windows open** setting decides |
| `--port 0` | port (0 = random; a normal app launch uses a stable port 47321–47330) |
| `--no-browser` | do not open a window |
| `--idle 90s` | exit when no window has sent a heartbeat for this long (`0` = never; default `0` with `--no-browser`) |
| `--test` | test mode: open, reveal and terminal only log; Trash is `$STROM_TRASH`; all data under `$STROM_CONFIG` |
| `$STROM_CONFIG` | a private configuration, honoured however the engine starts (also `--shell` from Strom.app): app data, `instance.json`, caches, logs and settings (a JSON file, never the `cz.strom.app` defaults) live in that folder; the engine stays off the stable ports and never hands a path to the installed app; the app shell (1.2.0 Trust) then keeps no web data and saves no window frame |
| `--version` | print the version |
| `--reveal`, `[path]` | command-line mode (see the [user guide](USER_GUIDE.md#12-command-line)) |

The server listens on 127.0.0.1 only, and every API call needs the per-launch token injected into the page.
Web Inspector in the app: `defaults write cz.strom.app WebInspector -bool YES`, then Safari › Develop.

## Build variants

| Environment | Effect |
|---|---|
| `STROM_EXPERIMENTAL=1` | builds in the experimental features: language models, chat, the gardener, agents (MCP) and the camera Pilot. See [EXPERIMENTAL.md](EXPERIMENTAL.md) |
| `STROM_NATIVE=0` | builds the browser-window variant instead of the native app |
| `STROM_UPDATES=0` | builds without the updater |
| `STROM_REQUIRE_UPDATES=1` | fails instead of building without the updater (set by the release script) |
| `STROM_SPARKLE_PUBLIC_KEY`, `STROM_SPARKLE_FEED_URL` | another update key or feed, for testing an update locally |
| `STROM_BUILD` | the build number |

A normal build contains no model, chat, agent or camera code: the engine refuses those routes, `--mcp` refuses to
start, and the app does not ask macOS for the camera. `scripts/mac-check.sh` verifies this.

## Signing and notarization

Run the build on a Mac to sign it:

| Environment | Result |
|---|---|
| nothing set | ad-hoc signature (`codesign -s -`); Gatekeeper asks on first launch |
| `STROM_SIGN_IDENTITY="Developer ID Application: Name (TEAMID)"` | signed with the hardened runtime and a secure timestamp, binaries first, then the bundle |
| plus `STROM_NOTARY_PROFILE=<profile>` | zipped, submitted with `xcrun notarytool submit --keychain-profile <profile> --wait`, stapled, and zipped again |

Create the notary profile once with
`xcrun notarytool store-credentials <profile> --apple-id … --team-id …`. The Developer ID signature carries one
entitlement, `com.apple.security.automation.apple-events`: the hardened runtime blocks Apple Events without it,
and Strom sends them to Finder (Move to Trash with Put Back, Finder favorites). An experimental build also gets
`com.apple.security.device.camera` (the Pilot). There is no JIT and no sandbox; Sparkle's helpers keep their own
entitlements. Re-sign by hand only with the same entitlements. The ad-hoc signature has none. On Linux the script
builds everything but skips signing.

Verify a download with `shasum -a 256 -c SHA256SUMS`.

## Updates (Sparkle)

Strom from the [GitHub releases](https://github.com/hub377/Strom/releases) updates itself with
[Sparkle](https://sparkle-project.org) 2.10.1. On its second launch it asks whether to check automatically (once a
day); **Strom › Check for Updates…** checks at any time. An update is downloaded in the background, installed when
Strom quits (or at once from the update window), and Strom relaunches. Sparkle accepts an update only when the
feed and the archive carry the EdDSA signature of `macos/sparkle-public-key` and the new app has the same
Developer ID. What is sent is described in [PRIVACY.md › Updates](../PRIVACY.md#updates). Strom 1.1.4 and earlier
have no updater: install the first release with it from the DMG once.

The updater is built in only when `macos/sparkle-public-key` holds a key. `scripts/build-mac.sh` then downloads the
pinned Sparkle release once (`scripts/fetch-sparkle.sh`, checked against its SHA-256, cached in
`~/Library/Caches/Strom-build`), links the app against it, and embeds and signs `Sparkle.framework`. A build that
is not the Developer ID release (`build-strom.sh`, any ad-hoc build) checks only when asked, never by itself.

**One-time setup (whoever publishes releases).** On the Mac that will sign releases:

```sh
"$(scripts/fetch-sparkle.sh)/bin/generate_keys" --account strom
```

This creates the key in the login keychain and prints the public key. Put it in `macos/sparkle-public-key` (below
the comment), commit and push. Back up the private key (`generate_keys --account strom -x <file>`, keep the file
somewhere safe, then delete it). **Never replace the key:** installed copies accept only updates signed with it,
so a lost key means everyone has to reinstall from the DMG.

## Publishing a release

1. Bump `version` in `main.go`.
2. Add its section (`## 1.3.0 — …`) to `CHANGELOG.md`. It becomes the release notes and the text of the update
   window.
3. Update the version badge and any version numbers in `README.md`, and regenerate the screenshots if the
   interface changed (see below).
4. Commit and push, then run, with full Xcode selected (`sudo xcode-select -s /Applications/Xcode.app`):

```sh
STROM_SIGN_IDENTITY="Developer ID Application: Name (TEAMID)" \
STROM_NOTARY_PROFILE=<profile> scripts/release-mac.sh
```

The script refuses to start unless it would build the normal native app with full Xcode (`STROM_EXPERIMENTAL`
unset or `0`, neither `STROM_NATIVE=0` nor `STROM_XCODEBUILD=0`, `xcodebuild -version` works), the tree is clean,
the commit is on GitHub, the tag `v<version>` is free, the build number is above the published one, and the
keychain key matches `macos/sparkle-public-key`. It then runs `build-strom.sh --no-install --all-tests` with
signing and notarization (the engine's tests and the smoke test, window part included, on this very commit) and
checks the result: build number, feed and key, Sparkle, both `Strom` and `strom-server` universal (Apple silicon
and Intel), the Shortcuts actions (`Metadata.appintents`) present, no camera usage text and `--mcp` refused (a
normal build), the notarization tickets and Gatekeeper; the released app runs on macOS 13 or later (the
`xcodebuild` build). Then it writes the signed `appcast.xml` (`scripts/generate-appcast.py`), uploads
`Strom.dmg`, `Strom-mac.zip`, `appcast.xml` and `SHA256SUMS` as a draft, checks the uploads, publishes the
release as the latest, and checks the feed and archive again without a GitHub login, as an installed Strom sees
them. `STROM_RELEASE_REPO` publishes elsewhere (default `hub377/Strom`). `scripts/homebrew-cask.sh` updates
`Casks/strom.rb` for the Homebrew cask.

## Documentation screenshots

The images in `docs/images/` are generated, not hand-made:

```sh
python3 scripts/docs_screenshots.py                     # → docs/images/
python3 scripts/docs_screenshots.py --only tree,net     # just some of them
sudo python3 scripts/docs_screenshots.py --home /Users/demo   # tidier breadcrumbs (the folder must not exist)
python3 scripts/docs_screenshots.py --binary dist/Strom.app/Contents/MacOS/strom-server --only health   # a built engine
```

The script builds a normal engine, creates a demo home folder with made-up English names (no real people or
companies), records some file use so that Tree and Net have something to show, starts the engine in test mode on a
private configuration, and photographs the views in Chromium at 1280 × 800 (2×): the main window (light and dark),
dual pane, Compare, Multi-Rename, icons, an archive, search, search by meaning, disk usage, the command palette,
the context menu, Settings, Health, Tidy Folder with tags, Tree, Net and a cluster. Your own files and settings are
never read. Keep demo data fictional when you extend it. The Health screenshot shows the engine's version, so take
it again after the version bump (`--only health`). `storage-marks.png` (synced and online-only files)
is made separately, not by this script.
