<div align="center">

# Strom

**A file manager for macOS that understands your files.**

A folder tree, tabs, dual panes, archives you open as folders, batch rename and folder sync, plus
**Strom Mind**: a local layer that learns which files belong together and finds them by what they are about,
without moving a single file.

[![Version](https://img.shields.io/badge/version-1.3.0-0a84ff)](CHANGELOG.md)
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
- **It learns how you work.** Strom Mind groups related files into clusters and topics, finds files by what
  they are about, and the **Tree** and **Net** views show your most used files first. A file can belong to
  several topics while it stays in one place on disk.
- **It helps you tidy up.** Collect files into a folder, tidy a messy folder into folders or Finder tags, and
  keep a search as a Smart Folder, always with a preview first and one ⌘Z to take it back.
- **Nothing changes without you.** Every suggestion goes to an inbox. Nothing changes on disk until you accept
  it, and every change can be undone with ⌘Z.
- **Private by design.** No account, no telemetry, no cloud. Strom reads no folder until you choose which
  ones it may read, and it never downloads a file that is only in the cloud to learn about it.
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
    <td colspan="2"><img src="docs/images/clusters.png" alt="A cluster named Website Redesign open as a virtual folder, with a month timeline, document-type filters and the Collect, Tag and Save buttons; the sidebar lists clusters such as Invoice 2026, Website Redesign, Annual Report 2026 and Example Client A"></td>
  </tr>
  <tr>
    <td colspan="2"><b>Clusters.</b> Strom Mind finds files that belong together (a project, a client, a year of
    invoices) and shows each group as a virtual folder of the real files, with a timeline and filters. No file
    is copied or moved.</td>
  </tr>
</table>

## New in 1.3.0

<table>
  <tr>
    <td width="50%"><img src="docs/images/meaning-search.png" alt="The search field set to Meaning: files about &quot;journal photo grid&quot; from several folders, each with the words it matched and where it is"></td>
    <td width="50%"><img src="docs/images/tidy-tags.png" alt="Tidy Folder with Tags: proposed Finder tags with how many files get each, and every loose file with the tags it would get"></td>
  </tr>
  <tr>
    <td><b>Search by meaning.</b> Choose <b>Meaning</b> in the search field and Strom finds files by their names,
    the people, projects and topics in them and the words in their text, and says why each one matched.
    <b>Find Similar</b> lists the files most like one file, and <b>⌘P</b> jumps to a file by what it is about.</td>
    <td><b>Organise without losing anything.</b> <b>Collect into Folder</b> gathers files as copies, moves or
    aliases. <b>Tidy Folder</b> sorts a messy folder into folders, Finder tags, or both. Topics become Finder
    tags, and a search becomes a Smart Folder. Every step shows a preview first, and one ⌘Z undoes it.</td>
  </tr>
</table>

- **Other forms of a word.** Czech, German and English: "smlouva" finds "smlouvy", "Vertrag" finds "Verträge",
  "invoice" finds "invoices", and German compound words are split. No language model needed.
- **Where your files are.** A small mark on every item shows whether it is only on this Mac, synced with a
  cloud service, only online, or on a network share. Strom never downloads anything to find out.
- **Cloud in the sidebar.** iCloud Drive, OneDrive, SharePoint libraries, Google Drive, Dropbox and Box, found
  automatically. **Open SharePoint Link…** opens a SharePoint or Teams link in the folder OneDrive syncs it to.
- **Mail, calendars, contacts and transcripts.** Saved mail (`.eml`, `.msg`), calendars, contact cards and
  meeting transcripts become people, threads and meetings, made from files on your Mac only. No account.
- **Strom Health.** Settings › Health shows how every part of Strom is doing. The diagnostics report you can
  copy holds no file names, paths or keys.
- **Take your setup along.** Export rules, pins, workspaces, Smart Folders and settings to one file and import
  them on another Mac, with a preview of every change.
- **More at home on the Mac.** The Edit menu works in every text field, menus dim what does not apply, Help ›
  Full Disk Access… shows the steps, and the Tree answers smart zoom, force click and three-finger swipes.

Everything in [the changelog](CHANGELOG.md).

## Features

| | |
|---|---|
| **Browse** | Folder tree, breadcrumbs, tabs, dual panes, details/list/icons views, preview pane, Quick Look, quick filter, search by name, contents (Spotlight) or meaning, smart folders (including Finder's saved searches), workspaces (named sets of tabs), marks that show where each item is stored |
| **Manage** | Copy and move with conflict handling and background jobs, undo history for every operation, Multi-Rename with tokens (including photo and video metadata), duplicates finder, checksums, Finder tags and favorites |
| **Organise** | Collect into Folder (copies, moves or aliases), Tidy Folder into folders and/or Finder tags, topics written as Finder tags, Smart Folders from a search by meaning, a topic or a branch of the Tree |
| **Archives** | Open zip, tar, 7z and rar archives as folders, with preview and copy-out, without extracting them |
| **Compare & sync** | Compare two folders by date, size or content (SHA-256); sync by mirror, update or two-way. Deleted items go to the Trash |
| **Disk usage** | A map of what takes up space, with Reveal, Quick Look and Move to Trash |
| **Strom Mind** | Search by meaning, Find Similar, Jump by Meaning (⌘P), Czech, German and English word forms, meaning tree of topics and clusters, people, threads and meetings from mail, calendar, contact and transcript files, Related files with an explanation (⌥⌘R), Link To…, Proposals inbox, learned working folders, Tree and Net views (⌥⌘T). No language model needed |
| **Automation** | Folder rules (move, copy, rename, tag, extract, compress, run a shortcut or script), your own action scripts, Apple Shortcuts, `strom://` links, the `strom` command |
| **Cloud** | A Cloud section for iCloud Drive, OneDrive, SharePoint, Google Drive, Dropbox and Box; SharePoint and Teams links opened through OneDrive; online-only files never downloaded in the background |
| **macOS** | Native window and menus (the Edit menu works in every text field), drag and drop and clipboard with every app, Open With, Share and AirDrop, Eject, Connect to Server, Finder Service, Dock menu, global shortcut, trackpad gestures in the Tree, Low Power Mode, updates inside the app |
| **Care** | Settings › Health with a diagnostics report without file names, configuration export and import, Full Disk Access steps |

More screenshots and every feature in detail: **[User guide](docs/USER_GUIDE.md)**.

## Install

### Requirements

- macOS 12 Monterey or later, on Apple silicon (the Homebrew build; see [Building](docs/BUILDING.md) for Intel)
- [Homebrew](https://brew.sh) and the Command Line Tools: `xcode-select --install`

### With Homebrew

```sh
brew tap hub377/strom https://github.com/hub377/Strom
brew install hub377/strom/strom-dev
ln -sfn /opt/homebrew/opt/strom-dev/Strom.app /Applications/Strom.app
open /Applications/Strom.app
```

This builds the latest release of Strom on your Mac (about a minute) and installs the app and the
`strom` command-line tool. The link puts Strom in `/Applications`, so Spotlight, Launchpad and the Dock find
it. If `/Applications/Strom.app` is already a copy (from a DMG or `build-strom.sh`), move it to the Trash
before running the `ln` line.

| Task | Command |
|---|---|
| Update to the latest release | `brew update && brew upgrade strom-dev`, then quit and reopen Strom |
| Follow the newest code on `main` | `brew reinstall --HEAD strom-dev` once, then `brew upgrade --fetch-HEAD strom-dev` |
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
4. **Find by meaning.** Choose **Meaning** in the search field and type what a file is about, or press ⌘P.

| Shortcut | Action | Shortcut | Action |
|---|---|---|---|
| ⌘⇧P | Command palette | ⌥⌘T | Tree and Net |
| Space | Preview pane | ⌘Y | Quick Look |
| F5 / F6 | Copy / move to the other pane | ⌃M | Multi-Rename |
| ⌥⌘R | Related files | ⌘Z | Undo |
| ⌘P | Jump by meaning | ⌘⇧Space | Search by meaning |
| / | Quick filter | F1 or ? | All keyboard shortcuts |

## Privacy

Strom collects no data: no analytics, no telemetry, no crash reporting and no account. It reads only the
folders you choose, keeps its index on your Mac, and connects to the internet only for update checks, and
only if you allow them. Even the Cloud section, SharePoint links and mail, calendar and contact files work from
what is on your Mac, without signing in anywhere. The full statement, including where every file is stored and how to delete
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
| [Mac test checklist](docs/MAC-CHECKLIST.md) | What to try by hand on a Mac after building (menus, trackpad, Full Disk Access) |
| [Contributing](CONTRIBUTING.md) | How to build, test and submit a change |
| [Security policy](SECURITY.md) | How to report a vulnerability, and how the engine is protected |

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
