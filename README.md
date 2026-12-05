<div align="center">

# Strom

**A file manager for macOS that understands your files.**

A folder tree, tabs, dual panes, archives you open as folders, batch rename and folder sync, plus
**Strom Mind**: a local layer that learns which files belong together, without moving a single file.

[![Version](https://img.shields.io/badge/version-1.2.0-0a84ff)](CHANGELOG.md)
[![macOS](https://img.shields.io/badge/macOS-12%2B-111111?logo=apple)](#requirements)
[![License: MIT](https://img.shields.io/badge/license-MIT-34c759)](LICENSE)
[![Privacy](https://img.shields.io/badge/telemetry-none-5e5ce6)](PRIVACY.md)

[Install](#install) · [Features](#features) · [User guide](docs/USER_GUIDE.md) · [Privacy](PRIVACY.md) · [Changelog](CHANGELOG.md) · [Support](#support)

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/main-window-dark.png">
  <img src="docs/images/main-window.png" alt="Strom's main window: sidebar with Quick access, Meaning and This Mac, a folder in details view and the preview pane" width="900">
</picture>

</div>

## Why Strom

Finder shows you one folder at a time and leaves the rest to you. Strom adds the tools power users expect
from Windows Explorer and Total Commander, and **Strom Mind**, a meaning layer that works entirely on your Mac:

- **Everything a file manager needs.** A real folder tree, breadcrumbs, tabs, dual panes, archives you browse
  without extracting them, Multi-Rename, folder compare and sync, a disk usage map, and undo for every operation.
- **It learns how you work.** Strom Mind groups related files into clusters and topics, and the **Tree** and
  **Net** views show your most used files first. A file can belong to several topics while it stays in one
  place on disk.
- **Nothing changes without you.** Every suggestion goes to an inbox. Nothing changes on disk until you accept
  it, and every change can be undone with ⌘Z.
- **Private by design.** No account, no telemetry, no cloud. Strom reads no folder until you choose which
  ones it may read.
- **A native Mac app.** A Swift/AppKit app with a single Go engine (standard library only), a macOS 26 look,
  light and dark mode, and Quick Look, drag and drop, Share, Spotlight and Finder tags.

## Strom Mind at a glance

<table>
  <tr>
    <td width="50%"><img src="docs/images/tree.png" alt="The Tree view: a trunk of time from July to December, branches for Projects, Finance, Clients and loose files, the most used files highlighted, and a side panel with most used files, favorites and recent sessions"></td>
    <td width="50%"><img src="docs/images/net.png" alt="The Net view: the same files laid flat around the middle, the most used files nearest the centre, files opened together linked by blue lines"></td>
  </tr>
  <tr>
    <td><b>Tree.</b> The trunk is time, each branch is a folder, tag or kind of file, and every leaf is a file
    at the height of its date. The paths to the files you use most show up as highlighted highways.</td>
    <td><b>Net.</b> The same files laid flat around a centre. The more you use a file, the nearer the centre it
    sits, and files you open together are linked.</td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/clusters.png" alt="A cluster named Website Redesign open as a virtual folder, with a month timeline and document-type filters; the sidebar lists the clusters Invoice 2026, Website Redesign, Annual Report 2026 and Example Client A"></td>
  </tr>
  <tr>
    <td colspan="2"><b>Clusters.</b> Strom Mind finds files that belong together (a project, a client, a year of
    invoices) and shows each group as a virtual folder of the real files, with a timeline and filters. No file
    is copied or moved.</td>
  </tr>
</table>

## Features

| | |
|---|---|
| **Browse** | Folder tree, breadcrumbs, tabs, dual panes, details/list/icons views, preview pane, Quick Look, quick filter, Spotlight search (names and contents), smart folders (including Finder's saved searches), workspaces (named sets of tabs) |
| **Manage** | Copy and move with conflict handling and background jobs, undo history for every operation, Multi-Rename with tokens (including photo and video metadata), duplicates finder, checksums, Finder tags and favorites |
| **Archives** | Open zip, tar, 7z and rar archives as folders, with preview and copy-out, without extracting them |
| **Compare & sync** | Compare two folders by date, size or content (SHA-256); sync by mirror, update or two-way. Deleted items go to the Trash |
| **Disk usage** | A map of what takes up space, with Reveal, Quick Look and Move to Trash |
| **Strom Mind** | Meaning tree of topics and clusters, Related files with an explanation (⌥⌘R), Proposals inbox, learned working folders, Tree and Net views (⌥⌘T). No language model needed |
| **Automation** | Folder rules (move, copy, rename, tag, extract, compress, run a shortcut or script), your own action scripts, Apple Shortcuts, `strom://` links, the `strom` command |
| **macOS** | Native window and menus, drag and drop and clipboard with every app, Open With, Share and AirDrop, Eject, Connect to Server, iCloud Drive status, Finder Service, Dock menu, global shortcut, updates inside the app |

More screenshots and every feature in detail: **[User guide](docs/USER_GUIDE.md)**.

## Install

### Requirements

- macOS 12 Monterey or later, on Apple silicon (the Homebrew build; see [Building](docs/BUILDING.md) for Intel)
- [Homebrew](https://brew.sh) and the Command Line Tools: `xcode-select --install`

### With Homebrew

```sh
brew tap hub377/strom https://github.com/hub377/Strom
brew install --HEAD hub377/strom/strom-dev
ln -sfn /opt/homebrew/opt/strom-dev/Strom.app /Applications/Strom.app
open /Applications/Strom.app
```

This builds Strom on your Mac from the latest code on `main` (about a minute) and installs the app and the
`strom` command-line tool. The link puts Strom in `/Applications`, so Spotlight, Launchpad and the Dock find
it. If `/Applications/Strom.app` is already a copy (from a DMG or `build-strom.sh`), move it to the Trash
before running the `ln` line.

| Task | Command |
|---|---|
| Update to the latest version | `brew upgrade --fetch-HEAD strom-dev`, then quit and reopen Strom |
| Uninstall | `brew uninstall strom-dev` and delete the link `/Applications/Strom.app` |
| Remove all data | see [PRIVACY.md › Deleting everything](PRIVACY.md#deleting-everything) |

**Signed releases (coming soon).** After the first notarized release, Strom installs ready-built and keeps
itself up to date:
`brew install --cask hub377/strom/strom`.

To build from source, sign, notarize or publish a release, see **[Building and releasing](docs/BUILDING.md)**.

## Quick start

1. **Open Strom.** New windows open the folder Finder would open (change this in Settings › General › New
   windows open: Finder's choice, Home, the last folder or a folder you pick).
2. **Choose the folders Strom may read.** Strom Mind, Tree and Net work only inside the folders you choose.
   Strom asks on the first start, and you can change the choice in Settings › Intelligence › Index.
3. **Work as usual.** Open, copy and rename files. Strom learns which files you use together, and suggestions
   arrive in the inbox (the tray button at the top right).

| Shortcut | Action | Shortcut | Action |
|---|---|---|---|
| ⌘⇧P | Command palette | ⌥⌘T | Tree and Net |
| Space | Preview pane | ⌘Y | Quick Look |
| F5 / F6 | Copy / move to the other pane | ⌃M | Multi-Rename |
| ⌥⌘R | Related files | ⌘Z | Undo |
| / | Quick filter | F1 or ? | All keyboard shortcuts |

## Privacy

Strom collects no data: no analytics, no telemetry, no crash reporting and no account. It reads only the
folders you choose, keeps its index on your Mac, and connects to the internet only for update checks, and
only if you allow them. The full statement, including where every file is stored and how to delete
everything, is in **[PRIVACY.md](PRIVACY.md)**.

## Experimental features

Language models (Ollama, Apple's on-device model, cloud providers), **Chat with your files**, the gardener and
**agent access through MCP** (Claude Desktop, Claude Code and other MCP clients) are experimental. They are
**not included** in the Homebrew build or any normal build, and are compiled in only when you build with
`STROM_EXPERIMENTAL=1`. See **[Experimental features](docs/EXPERIMENTAL.md)** and **[Agents (MCP)](docs/MCP.md)**.

## Documentation

| Document | Contents |
|---|---|
| [User guide](docs/USER_GUIDE.md) | Every feature, with screenshots and keyboard shortcuts |
| [Building and releasing](docs/BUILDING.md) | Build from source, checks, signing, notarization, updates, publishing |
| [Experimental features](docs/EXPERIMENTAL.md) | Language models, Chat, the gardener |
| [Agents (MCP)](docs/MCP.md) | Connect Claude and other MCP clients (experimental builds) |
| [Privacy](PRIVACY.md) | What Strom stores, where, and how to delete it |
| [Changelog](CHANGELOG.md) | What changed in each version |
| [Design specification](docs/DESIGN.md) | The full technical specification |
| [Plan](docs/PLAN.md) | Roadmap and open work |

## Support

Found a bug or have an idea? [Open an issue](https://github.com/hub377/Strom/issues). For security issues,
see [SECURITY.md](SECURITY.md).

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) for how to build, test and submit a
change.

**Thanks** to the contributors:

- [@jvr-epiuse](https://github.com/jvr-epiuse): sort by date with folders mixed in, dark mode and the native Mac look
- [@schrfre](https://github.com/schrfre): the smoother Settings window, the Homebrew tap and install guide, hiding the Recovery and Preboot
  volumes like Finder, and the code map (graphify)

## License

Strom is released under the [MIT License](LICENSE).
