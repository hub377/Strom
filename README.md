# Strom 1.1.3

## How to install

You need Homebrew ([brew.sh](https://brew.sh)) and the Command Line Tools
(`xcode-select --install`).

```sh
brew tap hub377/strom https://github.com/hub377/Strom
brew install --HEAD hub377/strom/strom-dev
ln -sfn /opt/homebrew/opt/strom-dev/Strom.app /Applications/Strom.app
open /Applications/Strom.app
```

This builds Strom on your Mac from the newest code on `main` (about a
minute) and installs the app and the `strom` command. The link puts Strom into
/Applications, so it is found by Spotlight, Launchpad and the Dock. If
/Applications/Strom.app is already a copy (from `build-strom.sh` or a DMG),
move it to the Trash before the `ln` line.

**Get new features** whenever something was pushed to `main`:

```sh
brew upgrade --fetch-HEAD strom-dev
```

Quit and reopen Strom afterwards. To remove it: `brew uninstall strom-dev`
and delete the link `/Applications/Strom.app`.

**Released versions (coming).** Once the first notarized release is out, the
ready-built app installs without building, and updates itself:

```sh
brew tap hub377/strom https://github.com/hub377/Strom
brew install --cask hub377/strom/strom
```

This repository is the tap: `Formula/strom-dev.rb` builds from `main`;
`scripts/release-mac.sh` updates `Casks/strom.rb` with every release
(`scripts/homebrew-cask.sh`).

## About

**A file manager for macOS that understands your files.** Strom gives the Mac
what Finder never had — a Windows-Explorer/Total-Commander style tree,
breadcrumbs, tabs and dual panes, archives as folders, batch rename, folder
compare and sync — and adds **Strom Mind**: a self-evolving meaning layer
that learns how your files belong together, keeps order without forcing you
to pick one folder for everything, and lets Claude or any local model work
with your files safely.

Native macOS app (Swift/AppKit shell + a single Go binary, standard library
only). Local first: no account, no telemetry; AI runs on your Mac via
**Ollama** by default.

Spec: [docs/DESIGN.md](docs/DESIGN.md) · Privacy: [PRIVACY.md](PRIVACY.md) ·
Changes: [CHANGELOG.md](CHANGELOG.md)

## Install (from source)

You need the Command Line Tools (`xcode-select --install`) and Go
(`brew install go`). Full Xcode is optional (adds the Shortcuts actions).

```sh
unzip Strom-1.1.3-source.zip && cd strom
bash build-strom.sh           # builds, smoke-tests the new build, installs into /Applications (asks before quitting a running Strom) and starts Strom
bash check-strom.sh           # quick check on the Mac
bash check-strom.sh --full    # full check: adds the race detector and the Mac check
bash check.sh                 # one-command check; also runs on Linux
```

`check-strom.sh` writes its report to `dist/coding-check.txt` and copies it to
the clipboard. The Mac
check runs on a private temporary configuration and never touches your Strom
data, settings or running app. Checks that need the real app window are
reported as skipped.

For Strom Mind, install [Ollama](https://ollama.com) — Strom detects it and
offers the right models for your Mac (Strom › Settings › Intelligence). Without
Ollama Strom still works; Mind then uses its built-in lexical engine.

## What's in 1.1.3

**File management** — folder tree, tabs, dual panes (F5/F6 copy/move), details,
list and icons views, archives (zip, tar, 7z, rar) browsable without
extraction, Multi-Rename with tokens incl. photo/video metadata, folder compare
and **sync** (mirror/update/two-way, deletions go to the Trash), duplicates,
checksums, **disk usage map**, Spotlight search, smart folders (incl. Finder's
saved searches), **workspaces** (named tab sets), undo history for every
operation, Finder tags and favorites both ways, accessibility (VoiceOver, full
keyboard).

**macOS integration** — native window and menus, clipboard and drag & drop
with every app, Quick Look, Open With, Share/AirDrop, Eject, Connect to Server,
iCloud Drive status, Finder Service "Open in Strom", `strom://` links, Dock
menu, global shortcut, **Shortcuts actions** (with full Xcode), **Import from
iPhone** (take a photo or scan a document straight into a folder).

**Automation** — folder rules (move, copy, rename, tag, extract, compress,
run a shortcut or script, propose a place), user actions (scripts and
shortcuts, ⌃⌥1–9), iPhone Inbox via iCloud Drive.

## Chat with your files

Chat answers questions about what is inside your files. Ask in the Chat panel
and Strom finds the passages that answer the question and cites the files. The
default scope is the folder in view (All files at Home or on a volume root);
the **Answer from** menu switches to All files, a selection, an entity or a
cluster. Drop files or folders into the chat, or use **Add selection**, to ask
about just those. Click a citation number to open the file at that spot. With a
model, the model writes the answer. Without a model, Strom lists the most
relevant passages. **Settings › Intelligence › Index** shows what is indexed.

## Strom Mind

Strom reads no folder until you choose: on the first start it asks which
folders it may read, and you can change that at any time (Settings ›
Intelligence › Index › Choose…). Inside the folders you chose,
Strom Mind builds a **graph**: files, the entities
they're about (customers, projects, people, years, document types) and how
they relate (used together, versions, derived from, similar, moved alike).
It learns from what you do and from the proposals you accept or reject, and
forgets relations you no longer use.

* **Meaning** (sidebar): a computed tree of topics and projects — a file can
  appear under several topics while existing once on disk. Pin, rename or
  hide branches.
* **Related** (⌥⌘R): what the selected file belongs to, its versions, what it
  came from, what you use with it — each with **Why?**.
* **Proposals inbox**: links, new projects, better names, better places,
  version clean-ups. Nothing changes until you accept; every change can be
  undone (⌘Z).
* **Ask** (⇧⌘Space): "contracts with `<customer>` from 2026" → a virtual folder of the
  real files.
* **Context packs**: one click assembles CONTEXT.md + context.json for a
  project, entity or selection — to hand to an LLM.
* **Gardener**: a periodic review by the model of your choice that suggests a
  better structure (into the inbox).

**Learned working folders.** Strom notices folders outside the watched ones
where you really work — folders you open in Strom on several days, or where
you open, create, rename or move files — and asks in the inbox: "You often
work in ~/Work/Atlas — include it in Strom Mind?", with the evidence
("visited on 4 days, opened 6 files") and the privacy level it will get.
It never adds a folder by itself and never suggests ~/Library, hidden, app,
cache or Off folders; external drives need an extra confirmation. Accept,
Reject (asks again after 60 days at the earliest) or Never for This Folder;
Settings › Intelligence › Privacy & Load shows where each watched folder
came from, the never list and the "Suggest folders I work in" switch.

### Models (Settings › Intelligence)

Default: **Ollama** on this Mac, models picked by memory size —

| Mac memory | Quick tasks | Summaries & gardener | Meaning index |
|---|---|---|---|
| 8 GB | qwen3.5:4b | qwen3.5:4b (gardener on demand) | embeddinggemma |
| 16 GB | qwen3.5:4b | gemma4:12b | qwen3-embedding:0.6b |
| 32 GB+ | qwen3.5:4b | qwen3.8:27b | qwen3-embedding:0.6b |

Model names are settings — change them as better models appear. Other
providers: Apple's on-device model (Apple Intelligence, macOS 26+), LM Studio
or any OpenAI-compatible local server, and — opt-in — Claude (Anthropic API)
or OpenAI. API keys live in the macOS Keychain.

If Ollama is installed but not running, Strom starts it in the background when
Mind needs it (turn this off with "Start Ollama automatically when Strom needs
it"; **Start Ollama** / **Stop Ollama** are in Settings › Intelligence › Models).
Ollama keeps running after Strom quits, since other apps may use it, unless you
turn on "Stop Ollama when Strom quits". To use Strom without any model, turn off
**Use AI models**: Mind then uses only its built-in engine and rules.

**Privacy per folder:** *Off* (no AI), *Local* (default — local models only)
or *Cloud* (cloud providers allowed). Every model request is listed in the
transparency log (Settings › Intelligence › Log). Indexing runs when the Mac
is on power and idle by default.

### Claude and other agents (MCP)

Strom includes a [Model Context Protocol](https://modelcontextprotocol.io) server, so Claude (Claude Desktop, Claude Code) and other MCP clients can search and understand your files through Strom: find documents, ask questions like "contracts with `<customer>` from 2026", see what a file is related to and why, list recent changes, and build a context pack for a project.

An agent cannot change, move, rename or delete a file. When an agent suggests a change (link a file to a project, rename it, file it somewhere else), the suggestion lands in Strom's Proposals inbox and nothing happens until you accept it there.

#### Set it up

**Claude Code**

```sh
claude mcp add strom -- /Applications/Strom.app/Contents/MacOS/strom-server --mcp
```

**Claude Desktop:** open Strom › Settings › Intelligence › Agents and click **Add to Claude Desktop**. Strom shows you the change before it writes anything, and it backs up the old file first. You can also add this to `~/Library/Application Support/Claude/claude_desktop_config.json` yourself:

```json
{
  "mcpServers": {
    "strom": {
      "command": "/Applications/Strom.app/Contents/MacOS/strom-server",
      "args": ["--mcp"]
    }
  }
}
```

Then restart Claude Desktop. Other MCP clients use the same command: `strom-server --mcp` (MCP over stdio).

If Strom is running, the agent works with it. If Strom isn't running, the MCP server starts Strom in the background without a window, and stops it again when the agent disconnects.

#### Choose what agents can see

At first, agents see **nothing**. Strom shares only the folders you allow:

- **Watched folders only.** Agents see only the folders Strom watches (Settings › Intelligence; the folders you chose, none by default).
- **Each folder has a privacy level** (inherited by subfolders):
  - **Off:** no AI at all. The folder is invisible to agents.
  - **Local** (the default): only models on your Mac. Agents can't see these folders unless you turn on **Allow MCP clients for local-only folders** in Settings › Intelligence › Privacy & Load. This setting is off by default, because an MCP client may send what it reads to a cloud model.
  - **Cloud:** cloud models are allowed, so agents can see these folders too.

To share a folder with agents, set it to **Cloud**, or turn on the setting for your local-only folders. If an agent asks for something outside what you shared, it gets the same answer as for something that does not exist.

The rules for agents:

- An agent sees only folders whose privacy level is Cloud. It sees Local folders only when "Allow MCP clients for local-only folders" is on (Settings › Intelligence › Privacy & Load). It never sees Off folders and never hidden files or folders (names starting with a dot).
- A shared folder inside a folder that is not shared is listed to the agent as its own root.
- An agent can read names, summaries, extracted text and passages of files it may see. So text of files in shared folders can leave the Mac with the agent.
- An agent gets no counts, names, settings or evidence from folders it may not see.
- An agent cannot change, move or delete anything and cannot accept proposals. It can queue a proposal for a file it may see; Strom writes the proposal's title itself and shows which agent sent it; agent proposals that would trash or merge are refused.
- `strom_context_pack` made by an agent is a list of references: no file copies are written, at most 10 packs, each expires after 7 days.
- `strom_chat` works only with "Agents may use Strom's model" turned on (Settings › Intelligence › Agents).
- `strom_open` only asks Strom to show a file or folder the agent may see, and is rate-limited.

#### What agents can do

| Tool | What it does |
|---|---|
| `strom_search` | Find shared files by name, by content (Spotlight) or by meaning. Optional: a folder, an entity or an extension |
| `strom_ask` | Ask a question in plain language and get the matching files |
| `strom_related` | Show the files related to a file, each with the reason |
| `strom_explain` | Explain why a file or folder is where it is, and what Strom Mind knows about it |
| `strom_entities` | List customers, projects, people, topics, years and document types |
| `strom_entity` | Show one entity with its files and a timeline by month |
| `strom_clusters` | Show the groups of files Strom has found, such as projects |
| `strom_recent_changes` | List files created or changed since a time, such as `24h`, `7d` or `2026-11-01` |
| `strom_context_pack` | Make a context pack (a reference list in `CONTEXT.md`) for files, an entity, a cluster or a question |
| `strom_list` | List a shared folder, or all shared folders |
| `strom_read_summary` | Show a file's details, Strom's summary, and a short excerpt (up to 1000 characters) of a text file |
| `strom_propose` | Suggest a change. It goes to your Proposals inbox |
| `strom_open` | Show a file or folder in the Strom window |
| `strom_passages` | Find passages in shared PDFs, Office files, e-mails and text files that answer a question, with their location |
| `strom_chat` | Ask Strom's own model for an answer with numbered sources |

Agents can also read these resources: `strom://entity/<name>`, `strom://cluster/<id>` and `strom://pack/<name>`.

Strom never sends anything to an agent on its own. Agents get only the answers to their own requests, and only about the folders you shared.

## Reference

### Native app (macOS)

On a Mac with Xcode (or `xcode-select --install`) and Go (`brew install go`):

```sh
scripts/build-mac.sh      # → dist/Strom.app, dist/Strom.dmg, dist/Strom-mac.zip
scripts/mac-check.sh      # builds and checks everything; report in dist/mac-check.txt
```

`Strom.app` then has its own window, menu bar and Dock icon (Swift/AppKit
shell in `macos/Sources` + the Go server `Contents/MacOS/strom-server`).
Without a Developer ID the first launch needs System Settings › Privacy &
Security › **Open Anyway**. `STROM_NATIVE=0 scripts/build-mac.sh` builds the
browser-window variant instead. Web Inspector for debugging:
`defaults write cz.strom.app WebInspector -bool YES`, then Safari › Develop.

In the native app Strom works with the rest of macOS: Copy/Paste and drag &
drop of files with Finder and other apps, Open With, Share (AirDrop, Mail…),
Eject (⌘E), Connect to Server (⌘K), iCloud Drive status, Spotlight search
(names, or file contents with the Contents scope) and live refresh when files
change outside Strom.

## Build

Requires Go 1.24+ (no network access needed, except once to fetch Sparkle when `macos/sparkle-public-key` has a key; see Updates).

```bash
go vet ./... && go test ./...   # unit tests
scripts/build-mac.sh            # → dist/Strom.app, dist/Strom-mac.zip,
                                #   dist/strom-linux-amd64, dist/SHA256SUMS
```

`Strom.app` contains binaries for Apple silicon and Intel; a small launcher
picks the right one. The version comes from `main.go`; the build number
(`CFBundleVersion`) from `$STROM_BUILD` or `git rev-list --count HEAD`.
The bundle includes `Info.plist` privacy purpose strings and
`Contents/Resources/PrivacyInfo.xcprivacy`.

### Signing and notarization

Run the build on a Mac to sign:

| Environment | Result |
|---|---|
| nothing set | ad-hoc signature (`codesign -s -`); Gatekeeper will ask on first launch |
| `STROM_SIGN_IDENTITY="Developer ID Application: Name (TEAMID)"` | signed with the hardened runtime and a secure timestamp (`codesign --force --options runtime --timestamp`), binaries first, then the bundle |
| plus `STROM_NOTARY_PROFILE=<profile>` | zipped, submitted with `xcrun notarytool submit --keychain-profile <profile> --wait`, stapled with `xcrun stapler staple`, then zipped again |

Create the notary profile once with
`xcrun notarytool store-credentials <profile> --apple-id … --team-id …`.
No entitlements are needed (no JIT, no sandbox exceptions). On Linux the
script builds everything but skips signing.

Verify a download with `shasum -a 256 -c SHA256SUMS`.

### Updates

The Strom from the [GitHub releases](https://github.com/hub377/Strom/releases)
updates itself with [Sparkle](https://sparkle-project.org) 2.10.1. On its
second launch it asks whether to check automatically (once a day); **Strom ›
Check for Updates…** checks at any time. An update is downloaded in the
background, installed when Strom quits (or at once from the update window)
and Strom is relaunched. Sparkle accepts it only when the feed and the archive
carry the EdDSA signature of `macos/sparkle-public-key` and the new app has the
same Developer ID; what is sent is in [PRIVACY.md](PRIVACY.md#updates). Strom
1.1.4 and earlier have no updater: install the first release with it from the
DMG once.

The updater is built in only when `macos/sparkle-public-key` holds a key.
`scripts/build-mac.sh` then downloads the pinned Sparkle release once
(`scripts/fetch-sparkle.sh`, checked against its SHA-256, cached in
`~/Library/Caches/Strom-build`), links the shell against it and embeds and
signs `Sparkle.framework`. A build that is not the Developer ID release
(`build-strom.sh`, any ad-hoc build) checks only when asked, never by itself.

| Environment | Effect |
|---|---|
| `STROM_UPDATES=0` | build without the updater |
| `STROM_REQUIRE_UPDATES=1` | fail instead of building without it (the release script sets this) |
| `STROM_SPARKLE_PUBLIC_KEY`, `STROM_SPARKLE_FEED_URL` | another key or feed, for testing an update locally |

**One-time setup (whoever publishes releases).** On the Mac that will sign
releases:

```sh
"$(scripts/fetch-sparkle.sh)/bin/generate_keys" --account strom
```

creates the key in the login keychain and prints the public key. Put it into
`macos/sparkle-public-key` (below the comment), commit and push. Back up the
private key (`generate_keys --account strom -x <file>`, then keep the file
somewhere safe and delete it). Never replace it: installed copies accept only
updates signed with this key, so a lost key means everyone has to reinstall
from the DMG.

**Publishing a release.** Bump `version` in `main.go`, add its section
(`## 1.2.0 — …`) to `CHANGELOG.md` (it becomes the release notes and the text
of the update window), commit and push. Then:

```sh
STROM_SIGN_IDENTITY="Developer ID Application: Name (TEAMID)" \
STROM_NOTARY_PROFILE=<profile> scripts/release-mac.sh
```

It refuses to start unless the tree is clean, the commit is on GitHub, the
tag `v<version>` is free, the build number (the commit count) is above the
published one and the keychain key matches `macos/sparkle-public-key`. It then
runs `build-strom.sh --no-install` (tests included) with signing and
notarization, checks the result, writes the signed `appcast.xml`
(`scripts/generate-appcast.py`), uploads `Strom.dmg`, `Strom-mac.zip`,
`appcast.xml` and `SHA256SUMS` as a draft, checks the uploads, publishes the
release as the latest and checks the feed and archive again without a GitHub
login, as an installed Strom sees them. `STROM_RELEASE_REPO` publishes
elsewhere (default `hub377/Strom`).

## Run

```bash
open dist/Strom.app                  # macOS
go run . --no-browser --start ~      # development: open the printed URL
```

| Flag | Meaning |
|---|---|
| `--start <path>` | initial folder (`~` supported); without it the **New windows open** setting decides (Finder's choice, Home, last folder or a custom folder) |
| `--port 0` | port (0 = random; a normal app launch uses a stable port 47321–47330) |
| `--no-browser` | do not open a window |
| `--idle 90s` | exit when no window has sent a heartbeat for this long; an open event stream counts as alive (`0` = never; default `0` with `--no-browser`) |
| `--test` | test mode: open/reveal/terminal only log, Trash = `$STROM_TRASH`, all data under `$STROM_CONFIG` |
| `--version` | print the version |
| `--reveal`, `[path]` | CLI mode, see below |

On start Strom prints `STROM_URL=http://127.0.0.1:PORT/` on stdout. The
server listens on 127.0.0.1 only; every API call needs the per-launch random
token injected into the page.

### First launch and Gatekeeper

A notarized build opens normally. An ad-hoc signed or unsigned build is
blocked the first time: Control-click `Strom.app` → **Open** → **Open**
(on macOS 15 and later: try to open it once, then **System Settings →
Privacy & Security → Open Anyway**).

### Privacy prompts

macOS asks once per protected location when you first browse it: Desktop,
Documents, Downloads, removable and network volumes. Moving items to the
Trash goes through Finder (so **Put Back** works), so macOS also asks once
whether Strom may control Finder. To browse everything without prompts
(including other apps' data such as Mail), grant **Full Disk Access** in
System Settings → Privacy & Security; Strom's Settings → Privacy & Security
shows the current status and links there. A "Permission denied" error in
Strom means one of these permissions is missing.

### Where Strom keeps its data

| What | macOS | Linux |
|---|---|---|
| Settings | user defaults domain `cz.strom.app` (`defaults read cz.strom.app`) | `~/.config/Strom/cz.strom.app.json` |
| Pins, actions, `instance.json` | `~/Library/Application Support/Strom/` (0700) | `~/.config/Strom/` |
| Thumbnail cache (max. 200 MB) | `~/Library/Caches/cz.strom.app/thumbs` | `~/.cache/strom/thumbs` |
| Log (1 MB × 3, no file contents or tokens) | `~/Library/Logs/Strom/strom.log` | `~/.local/state/strom/strom.log` |

See [PRIVACY.md](PRIVACY.md) for how to remove everything.

## Command line (`strom`)

```bash
scripts/install-cli.sh              # → ~/.local/bin/strom, or /opt/homebrew/bin/strom if writable
scripts/install-cli.sh --system     # → /usr/local/bin/strom (asks for sudo only if needed)
strom                               # = strom .  (current folder)
strom ~/Projects                    # opens the folder in a new tab of the running window
strom --reveal invoice.pdf          # goes to the folder and selects the file
```

The installer never needs administrator rights unless you ask for
`--system`. A running Strom writes `instance.json` (port, token, pid; mode
0600) to its Application Support folder and removes it on exit. `strom`
finds it, checks `/api/ping` and sends the request to `/api/remote` (silent,
exit code 0). If Strom is not running, a new window starts in that folder.

## Actions

Actions folder: `~/Library/Application Support/Strom/actions/`
(`$STROM_CONFIG/actions` in test mode). **Show Actions Folder** creates it
with a README and the sample script `Resize images.sh`.

Every executable file (or `*.sh`, `*.zsh`, `*.py` script, run by extension or
`#!` line) is an action in the **Actions** context menu and the command
palette. Configure it in the first 20 lines:

```sh
#!/bin/zsh
# strom-name: Resize images to 1600 px
# strom-applies: files          # files | folders | any | none
# strom-ext: jpg,jpeg,png,heic  # optional
# strom-icon: image             # optional
for f in "$@"; do sips -Z 1600 "$f" --out "${f%.*}-1600.${f##*.}"; done
```

Arguments = selected paths, working directory = current folder, environment
`STROM_DIR` and `STROM_SELECTION` (newline-separated), `PATH` extended with
`/opt/homebrew/bin:/usr/local/bin`, 120 s time limit, output capped at
64 KiB.

### Safety rules

* A script runs only if **the script and the actions folder are owned by you
  and not writable by group or others** (symlinks are checked at their
  target and its folder). Otherwise the action is listed with the reason
  (`"blocked"`) and refused. Fix with `chmod go-w` on the folder and scripts.
* Strom never downloads or installs code; it only runs scripts you put in
  the actions folder.
* **Remove quarantine** always asks for confirmation (it skips the
  Gatekeeper check) and only acts on the selected items. It recurses only
  when the selection is a single `.app` bundle.

Built-in actions: Remove quarantine (`xattr`), Convert to JPEG and Resize
images to 1600 px (`sips`), Open in VS Code, Git status, Copy folder tree as
text.

### Apple Shortcuts

* All your shortcuts are listed (refreshed every 60 s; can be turned off in
  Settings → Advanced). Names starting with `Strom:` come first and are shown
  without the prefix. Selected files are passed as input
  (`shortcuts run "<name>" -i <path> …`).
* Open in Strom from a shortcut or a Finder Quick Action: add **Run Shell
  Script** with input passed "as arguments":

  ```sh
  /Applications/Strom.app/Contents/MacOS/strom-cli "$1"
  ```

  For a Quick Action: new shortcut → Details → **Use as Quick Action**
  (Finder; input Files and Folders) → add the script above.

### Selecting the result, action keys

A script that prints paths of existing files (one per line, `~/…` or
`file://` also work) gets those files selected when it finishes; the same
happens with files a shortcut returns or that the built-in image actions
create. ⌃⌥1 … ⌃⌥9 run the first nine actions of the Actions list (the key is
shown next to each action).

## Automation

### Folder rules

Tools › **Folder Rules…** watches folders while Strom is running and handles
new files: move or copy (into folders such as `~/Documents/Invoices/{YYYY}`),
rename (`{YYYY}-{MM}-{DD} {name}.{ext}` or Multi-Rename tokens), add or
remove tags, extract, compress, run a shortcut or an action script, or move
to the Trash. **Test** shows what the rule would do right now without
changing anything; **Run Now** applies it to existing items too; every run
can be undone with ⌘Z and is listed in the **Log**. A new rule starts
disabled — turn it on in the list after checking it. Rules are stored in
`~/Library/Application Support/Strom/rules.json`.

### Links, Services, Dock, global shortcut (native app)

| Link | Effect |
|---|---|
| `strom://open?path=~/Downloads` | open the folder in a new tab (a file: its folder, with the file selected) |
| `strom://reveal?path=/path/to/file` | show the item in its folder |
| `strom://search?path=~/Documents&q=invoice&contents=1` | search (names, or contents with `contents=1`) |

Use them from Shortcuts (**Open URLs**), Raycast, Alfred, notes or `open
"strom://…"` in Terminal. A link can only open, reveal or search — never run
an action or change files.

* Finder › right-click › **Services** (or Quick Actions) › **Open in Strom**.
  If it's missing, enable it once in System Settings › Keyboard › Keyboard
  Shortcuts › Services.
* Dock icon › right-click: New Tab, Open Finder's Folder, pinned and recent
  folders.
* Go › **Open Finder's Folder** (⇧⌘F). The first time macOS asks to allow
  Strom to control Finder.
* Settings › Advanced › **Global shortcut** (⌃⌥⌘S, ⌃⌥⌘F or ⌃⌥⌘O, off by
  default) brings Strom to the front from any app; with ⇧ added it opens the
  front Finder window's folder.

### Server API for scripts

`POST /api/rename/mask` renames with the Multi-Rename syntax (preview, or
`"apply": true` for an atomic rename with one undo step). The local API needs
the token from `~/Library/Application Support/Strom/instance.json`.

## Known limitations in 1.1.3

* Another program running on this Mac can get the engine's access token from
  its start page and then use Strom's access to files. A web page cannot. Fixed
  in 1.2.0.
* Finder favorites may not be read on macOS 27. Settings shows the reason
  under "Why are my Finder favorites missing?", with a Copy details button.
* Built with the Command Line Tools, the app window runs on Apple silicon only
  (the engine inside is universal). An Intel build needs full Xcode.
* The Mac check skips the checks that need the app window until 1.2.0.
