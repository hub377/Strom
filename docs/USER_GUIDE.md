# Strom user guide

This guide covers every feature of a normal Strom build (the one Homebrew installs). Features that exist only in
an experimental build are described in [Experimental features](EXPERIMENTAL.md).

The examples and screenshots use a demo home folder with made-up files.

**New in 1.3.0:** [search by meaning](#search-by-meaning), [Find Similar](#find-similar) and Jump by Meaning (⌘P) ·
[Collect, Tidy Folder and topic tags](#collect-tidy-folder-and-topic-tags) · [word forms](#word-forms) ·
[where your files are](#where-your-files-are) · [Cloud storage and SharePoint](#cloud-storage-and-sharepoint) ·
[mail, calendars, contacts and transcripts](#mail-calendars-contacts-and-transcripts-connections) ·
[Health and diagnostics](#health-and-diagnostics) · [moving your configuration](#moving-your-configuration-to-another-mac) ·
the [Edit menu](#11-macos-integration) in text fields, [Full Disk Access steps](#14-permissions-and-data) and
[trackpad gestures in the Tree](#9-tree-and-net).

**Contents**

1. [The window](#1-the-window)
2. [Browsing](#2-browsing)
3. [Working with files](#3-working-with-files)
4. [Archives](#4-archives)
5. [Multi-Rename](#5-multi-rename)
6. [Compare and sync folders](#6-compare-and-sync-folders)
7. [Disk usage](#7-disk-usage)
8. [Strom Mind](#8-strom-mind)
9. [Tree and Net](#9-tree-and-net)
10. [Automation](#10-automation)
11. [macOS integration](#11-macos-integration)
12. [Command line](#12-command-line)
13. [Settings](#13-settings)
14. [Permissions and data](#14-permissions-and-data)
15. [Keyboard shortcuts](#15-keyboard-shortcuts)
16. [Troubleshooting and known limitations](#16-troubleshooting-and-known-limitations)

---

## 1. The window

![Strom's main window with the preview pane open](images/main-window.png)

| Area | What it does |
|---|---|
| **Sidebar** | Quick access (pinned folders), Workspaces, Smart Folders, **Meaning** (Strom Mind: clusters, topics, people, threads and meetings), **Cloud** (iCloud Drive and your cloud storage: OneDrive, SharePoint libraries, Google Drive, Dropbox, Box and other apps that keep their folder in `~/Library/CloudStorage`, found automatically), This Mac (the folder tree, volumes) and Tags. Every section can be collapsed or hidden (Settings › Sidebar; Cloud also with **Cloud storage**) |
| **Toolbar** | Back, Forward, Enclosing Folder, Refresh, the breadcrumb path and the search field. On the right: the Proposals inbox and the **Tree** button |
| **Command bar** | New folder or file, Cut, Copy, Paste, Rename, Move to Trash, Undo, Sort, View, Preview pane, Dual pane, and the ⋯ menu for everything else |
| **File list** | The current folder in details, list or icons view |
| **Preview pane** | Text, images and file details of the selection (Space toggles it) |
| **Status bar** | Item count, selection size and the result of the last operation |

### Look and appearance

Settings › General › **Look**: **Mac** (the default) looks like a macOS 26 app, with a glass sidebar, the
toolbar in the title bar and system symbols. **Classic** is Strom's original window, with tabs on top and a
labelled command bar. **Appearance** is System (follows the Mac), Light or Dark, and applies at once to the
whole window, including menus, tools, Tree and Net, and Quick Look.

The sidebar has the size of Finder's: it follows System Settings › Appearance › **Sidebar icon size**
(Small, Medium, Large), in both looks. Change it there and Strom's sidebar follows as soon as you come back to
the window.

Strom also follows the rest of System Settings › **Appearance** and **Accessibility › Display**, in both looks, as
soon as you come back to the window:

* **Appearance** (Light, Dark, Auto), while Strom's own Appearance setting is System.
* **Accent colour**: the selected rows, the highlighted menu item, default buttons, switches and checkboxes, focus
  rings, progress bars, links, the symbols in the sidebar, and the Tree and Net. Multicolour is blue. With a light
  accent colour (Yellow, Green, Orange, Graphite) filled controls are a darker shade of it than in Finder, so
  that their white text stays readable.
* **Highlight colour**: the background of selected text.
* **Show scroll bars** and **Click in the scroll bar to**: the scroll bars are the Mac's own.
* **Increase contrast**: darker (in Dark: lighter) text, clear edges around buttons, fields and menus, and stronger
  colours.
* **Reduce transparency**: menus, dialogs and the toolbar buttons are solid instead of glass, and so is the sidebar.
* **Reduce motion**: no animations.
* **Differentiate without colour**: switches show I and O.
* A window that is not the active one shows its selection in grey, like every Mac window.

Wallpaper tinting applies to the glass sidebar only; the file list stays untinted.

![Strom in dark mode with two panes](images/dual-pane-dark.png)

---

## 2. Browsing

- **Folder tree and breadcrumbs.** The tree expands to the current folder. Click a breadcrumb segment, or its
  arrow, to jump to a parent or a sibling folder.
- **Tabs.** ⌘T opens a new tab; middle-click a folder to open it in a new tab. **Workspaces** save a named set
  of tabs (sidebar › Workspaces).
- **Views.** Details, list and icons, with thumbnails for images and documents.
- **Sorting.** The Sort menu sorts by name, date modified, kind or size. **Keep Folders on Top** is on by
  default; turn it off to sort folders and files together, so that Date modified shows the newest item first,
  whether it is a folder or a file.
- **Quick filter** (`/`) narrows the current folder as you type. **Select by typing** jumps to the first name
  that starts with the letters you type.
- **Search.** The search field has three scopes. **Names** and **Contents** search the current folder and its
  subfolders with Spotlight, by name or by file contents. **Meaning** searches every folder Strom Mind reads, by
  what the files are about (see [Search by meaning](#search-by-meaning)). Results show where each file lives.

![Searching the Documents folder for "invoice"](images/search.png)

- **Smart folders** save a search as a folder in the sidebar. Finder's saved searches appear there too. A search
  by meaning, a topic or a branch of the Tree can be saved as well ([Save as Smart
  Folder](#collect-tidy-folder-and-topic-tags)).
- **Hidden files** are shown or hidden from the ⋯ menu.

![Icons view with image thumbnails](images/icons-view.png)

### Cloud storage and SharePoint

The sidebar's **Cloud** section lists iCloud Drive and every cloud service that keeps its folder in
`~/Library/CloudStorage`: OneDrive, SharePoint libraries you sync, Google Drive, Dropbox, Box and others, with
readable names such as “OneDrive – ExampleOrg”. A service you add or remove shows up at once. Strom only looks at
the folder names, so nothing is downloaded, and a service that does not answer never holds up the sidebar. Collapse
or hide the section like the others, or turn it off in Settings › Sidebar › **Cloud storage**.

**SharePoint through OneDrive.** Libraries you sync with OneDrive (the library's **Sync** button, or **Add shortcut
to My files**) are normal folders in the Cloud section, labelled with their site. **Go › Open SharePoint Link…** (or
the command palette) opens a pasted SharePoint or Teams link in its synced folder and selects the file. If the
library isn't synced, Strom says so and offers **Open in Browser**, where you choose Sync or Add shortcut to My
files once. Right-click an item in a synced library for **Copy SharePoint Link** and **Open in SharePoint** (in your
own OneDrive: Copy OneDrive Link). Strom knows a library's address from OneDrive's settings on this Mac; when it can
only match a folder by its name ("Project Alpha - Documents"), it tells you the match isn't certain, and the two
menu items stay off with the reason as their tooltip. Sharing links that name the item only by a code
(`/:f:/s/…`) can't be followed locally: open them in the browser. No sign-in, nothing is sent anywhere, and files
that are only in the cloud are not downloaded. If you use the Mac App Store version of OneDrive, macOS may ask once
whether Strom may read OneDrive's data when you first open a link.

Files that exist only in the cloud are never downloaded in the background: Strom Mind, thumbnails, Duplicates,
Compare, checksums and the preview leave them alone until you open them or choose **Download Now** (the preview
shows a **Download** button).

### Where your files are

Strom shows at a glance whether an item is only on this Mac, also online, only online, or on another computer.
The mark sits right after the name, in every view, in search results, in the sidebar and in Tree and Net:

| Mark | Means |
|---|---|
| no mark | **On this Mac.** Stored only on this Mac's own disk, not synced anywhere. |
| cloud outline (blue) | **Synced.** A copy is on this Mac, and the same item is also stored online: iCloud Drive (including Desktop and Documents when iCloud keeps them), OneDrive, SharePoint, Google Drive, Dropbox, Box. |
| cloud with an arrow (blue), dimmed icon | **Online only.** The content is not on this Mac. Opening or copying it downloads it (or choose **Download Now**). Strom Mind skips files that are not on this Mac, and their preview and thumbnail wait until they are downloaded. |
| network drive (amber) | **Network share.** Stored on another computer (a server or NAS), not on this Mac. |
| no mark, disk named in the path bar | **Another disk.** A USB or Thunderbolt disk, SD card or disk image connected to this Mac: local, not online. |

- **Path bar.** At the end of the path a small label says where the folder you are in lives, for example
  “OneDrive – ExampleOrg”, “Network: Example Share” or “Disk: Example USB”. Click it for the explanation.
- **Get Info and the preview pane** have a **Stored** line: “On this Mac”, “On this Mac and online — synced with
  OneDrive – ExampleOrg”, “Online only, not downloaded”, “On a network share — not on this Mac”.
- **Hold the pointer** over a mark for the full sentence; VoiceOver reads it as part of the item.
- The colours repeat the shapes; nothing relies on colour alone.
- **Show Only Items on This Mac** (command palette, ⌘⇧P) hides online-only items and network shares in this window
  until you turn it off; a label “Only on this Mac ×” in the path bar reminds you and turns it off.
- **Groups follow the same marks.** A group that Strom Mind makes is never a mix: a group with the cloud mark
  holds only files in that cloud, a group with the network drive only files on that share, and a group without a
  mark only files on this Mac (see [Meaning in the sidebar](#meaning-in-the-sidebar)).
- The same explanation: command palette › **Where Your Files Are**, or Settings › General › Storage marks.

![A synced OneDrive folder: a cloud outline marks synced items, a cloud with an arrow and a dimmed icon marks items that are online only](images/storage-marks.png)

---

## 3. Working with files

- **Copy, move, duplicate, rename, new folder (F7), Move to Trash (⌦ or F8).** Large operations run as
  background jobs with progress. Name conflicts ask whether to replace, keep both or skip. A copy, a new
  archive or an extracted folder appears under its name only when it is complete (until then it is a hidden
  `.strom-…` item), so a paused job or a crash never leaves a half-written file that looks finished; after a
  crash Strom removes such leftovers at the next start. Cancelling a folder copy keeps the files already copied.
  Not covered yet: the new folder a folder rule's extract action creates.
- **Trash through Finder.** Items moved to the Trash can be restored with Finder's **Put Back**. If Finder can't
  do it (Strom may not control Finder, or Finder doesn't answer), Strom moves the item into the Trash of its own
  disk itself. An item on a disk without a Trash (a network share) stays where it is, with Finder's error; Strom
  never copies it to your Mac's disk instead. Pressing Cancel in Finder's "delete immediately" question leaves the
  item too.
- **Undo.** Every operation can be undone with ⌘Z. The history (⋯ › History) lists past operations.
  Undoing a copy (or anything else Strom created) moves it to the Trash only if it is unchanged. A folder
  with more than 20,000 items is too large to check, so undo leaves it where it is and says so.
- **Dual pane.** The Dual pane button shows two folders side by side. ⇥ switches between panes, **F5** copies
  and **F6** moves the selection to the other pane.

![Two panes: a project folder and its backup](images/dual-pane.png)

- **Context menu.** Right-click (or ⌃-click) for Open, Open With, Quick Look, Get Info, Show in Finder, Tags,
  Actions, Compress to ZIP, Checksums, Copy path and the Strom Mind commands.

![The context menu of a PDF](images/context-menu.png)

- **Duplicates** (⋯ › Tools) finds identical files by content. **Checksums** computes MD5, SHA-1 and SHA-256.
- **Tags and favorites.** Finder tags and Finder's favorites work both ways: what you set in Strom appears in
  Finder, and the other way round. ⌘Z takes back a tag change; tags set since, in Strom or Finder, stay.
- **Command palette** (⌘⇧P) runs any command by name.

![The command palette filtered to commands about folders](images/command-palette.png)


### Before anything leaves this Mac

Strom never uploads anything itself. But an item you put into a synced folder (iCloud Drive, OneDrive, SharePoint,
Google Drive, Dropbox, Box) is uploaded by that service, and an item on a network share can be opened by whoever
can open the share. So Strom asks first:

* **When.** Copy, move, paste, drag and drop, Collect into Folder, Extract, Compress and Sync ask when the
  destination is synced or on a share and the items are not in that service already. Tags ask when the files
  are synced, because a tag travels with its file and its name can tell a topic, a person or a project: tags
  you set by hand (**Tags** in the context menu, for one item or a selection), Write Topic as Finder Tag and
  Tidy Folder with tags. Only files that are synced and get something new count: "2 of these 5 files are synced
  with OneDrive – ExampleOrg: the tags go with them". Files on this Mac never ask, a file that carries exactly
  that tag already does not count, and removing a tag never asks. Names Strom proposes ask too when they are
  created inside a synced folder: the folders Tidy would make, a Collect folder named after a topic, and an
  accepted rename proposal. Names you type yourself (New Folder, Rename) are yours and are not asked. Saving the
  diagnostics, the Health report or the configuration asks when Downloads is synced, and a context pack asks when
  the pack folder is; both offer a folder of Strom's own instead (**Save on This Mac**, **Keep Packs on This Mac**).
* **What you see.** The service, the number of items and the folder, for example "3 items will leave this Mac:
  “Reports” is synced with OneDrive – ExampleOrg". **Cancel** is the default button; nothing is written before you
  answer. Previews (Collect, Tidy, tags) say it before you start.
* **Don't ask again for this folder.** Allows that folder and the folders inside it. Settings › Privacy & Security
  lists them under **Allowed without asking**; **Ask Again** takes one back. The list stays on this Mac and is not
  in a configuration export.
* **Folder rules.** A rule runs by itself, so Strom asks once, when you save or turn on a rule that moves, copies,
  extracts or compresses into a synced folder or share, or that tags files in one. A rule whose destination or
  folder you have not allowed does nothing there; Test and the rule log say why. Removing tags is not asked.
* **Tidy Folder is off for cloud folders.** See [Tidy Folder](#collect-tidy-folder-and-topic-tags).
* **When Strom does not ask.** Moving or copying inside one service, from a synced folder to this Mac, onto
  another disk connected to this Mac, renaming, new folders, the Trash, pinning, removing a tag, and linking a file
  to a topic: nothing new leaves this Mac.
* **Agents.** An agent (MCP) can't answer the question. What it asks for is refused unless you allowed the folder.

### Collect, Tidy Folder and topic tags

Each of these shows first what it will do, and nothing changes until you confirm. Collect and Tidy run as one
background job, and **one ⌘Z takes all of it back**: copies and aliases go to the Trash, moved files return to
where they were, and a folder Strom made for them goes to the Trash once it is empty again (a folder you have put
something new into stays). Nothing is ever replaced: a name that is taken gets a number ("Report 2.pdf").

- **Collect into Folder…** gathers files into one folder: the selection (context menu), or what a view lists
  (search results, a search by meaning, an entity or a topic: right-click the empty area, or **Collect** in the Strom
  Mind bar; an entity or a topic in the sidebar has it too). Choose where, an optional new folder, and whether
  Strom makes **Copies**, **Moves** them or makes **Aliases** (links to the originals; deleting a link never
  touches its file). The list shows every item, the number a taken name gets, what is left out and why, and
  which files are only in the cloud (copying them downloads them).
- **Tidy Folder…** (context menu of a folder, or of the empty area of the folder you are in) proposes folders
  for the loose files in a messy folder: by topic (what Strom Mind already knows, such as a customer or a
  project), by kind (Images, PDFs, Documents…) or by year. The proposal is shown whole: rename a folder, switch
  a folder or a single file off, then **Tidy**. Only files lying directly in the folder move, and only into
  folders inside it; subfolders, links and hidden items stay. Planning never opens a file, so files that are only
  in the cloud are sorted by their names and are not downloaded.

  **Cloud folders.** Tidy Folder is off for a folder that iCloud Drive, OneDrive, SharePoint, Google Drive,
  Dropbox or Box syncs, and for a folder on a network share: such folders are usually shared, and new folder
  names and tags would go with them. There the entry is greyed out and says "Tidy is off for cloud folders. Turn
  it on in Settings › Privacy & Security." (also in the command palette), and Strom Mind proposes no renaming or
  filing for such folders. To use Tidy there, switch on Settings › Privacy & Security › **Allow Tidy in cloud
  folders**. It is off by default, stays on this Mac and is not part of a configuration export. With it on,
  the preview says "This folder is synced with OneDrive – ExampleOrg: the new folder names go with it", and Strom
  asks before it starts (see [Before anything leaves this Mac](#before-anything-leaves-this-mac)).

  **Organise with** chooses the result: **Folders** (the files move), **Tags** (nothing moves: each file gets
  Finder tags) or **Folders and Tags** (both). **Tidy Folder with Tags…** in the command palette opens it with
  Tags chosen. Tags come from the same grouping: a topic Strom Mind knows (a project, a customer), the kind and
  the year, so a file can get, for example, "Project Alpha" and "2025". Strom keeps the set small and readable: at
  most three tags per file and about a dozen new tags per folder; forms of one word become one tag ("Invoice",
  "Invoices"), and a tag you already have (in Finder, or on files here) is used under its own name and colour
  instead of a second spelling of it. A kind or a year that every file shares is not proposed. The preview lists
  the proposed tags with how many files get each, and every file with its tags (and, with folders too, the folder
  it moves into). Rename or drop a tag, pick a colour for it (none by default), or switch a file off. A tag a file
  has already stays exactly as it is (shown dashed). **Tag** runs as one job, and **one ⌘Z** removes exactly the
  tags it added (and moves the files back): tags you set since stay. Afterwards the new tags appear in the
  sidebar's **Tags** section, and the toast's **Show** opens the files with the first tag. A folder whose privacy
  is Off gets no topic tags, only kinds and years.

  ![Tidy Folder with Tags: four proposed tags, and every loose file with the tags it gets](images/tidy-tags.png)

- **Write as Finder Tag…** (an entity or a topic in the sidebar, or **Tag** in the Strom Mind bar) adds the
  topic's name as a Finder tag to its files, so Finder, Spotlight and other apps see it too. The list shows
  which files already have the tag (they are left as they are). ⌘Z removes the tag again.
- **Save as Smart Folder…** (the **Save** button in the Strom Mind bar, the empty area's context menu or the
  command palette) keeps a search by meaning, an entity or a topic (in an experimental build also an Ask result) as
  a Smart Folder that asks Strom Mind again each time you open it; a search by meaning is searched again the same
  way. Find Similar
  results can't be saved (collect them into a folder instead). From the tree, see [Tree and Net](#9-tree-and-net).

Files in folders whose privacy is Off never appear in what Strom Mind offers here.

---

## 4. Archives

Double-click a **zip, tar, tar.gz, 7z or rar** archive to open it like a folder. You can preview the files
inside, copy them out, and use Quick Look, without extracting the archive first. Archives are read-only;
**Compress to ZIP** and **Extract here** are in the context menu.

![Inside a zip archive: folders and files, read-only](images/archive.png)

---

## 5. Multi-Rename

Select files and press **⌃M** (or ⋯ › Multi-Rename). Build the new names from a mask with tokens, find and
replace (with regular expressions), change case and set the counter. The preview shows every old and new name
before anything changes, and the whole rename is one undo step. A rename is all or nothing: if it can't finish,
for example because Strom quits or a network or USB disk goes away in the middle, Strom gives the items their old
names back. Items it can't reach at that moment are named in the message, and get their old names back when Strom
next starts with the disk connected. If you have renamed items of that rename yourself in the meantime, Strom
leaves the names in their folder as they are.

![Renaming twelve photos to "Trip 2026 - 01.png" and so on](images/multi-rename.png)

| Token | Meaning |
|---|---|
| `[N]` | the name without extension; `[N1-3]` characters 1 to 3 (also `[N2-]`, `[N-3-]`, `[N2,4]`) |
| `[E]` | the original extension (in the Extension field) |
| `[C]` | a counter (start, step and digits are set beside the mask) |
| `[YMD]`, `[hms]` | date and time modified (also `[Y]` `[M]` `[D]`, `[h]` `[m]` `[s]`) |
| `[P]` | the name of the enclosing folder |
| `[T]` | date taken, from photo metadata; falls back to the date modified (also `[TY]` `[TM]` `[TD]` …) |
| `[W]x[H]` | image or video width × height in pixels |
| `[Dur]` | duration of audio or video |
| `[Cam]` | camera model (also `[Artist]` `[Title]` `[Album]` for music) |

---

## 6. Compare and sync folders

**⋯ › Compare folders** (or the Compare tool with two panes open) compares two folders by name, date and size,
or by content (SHA-256). Filters show what is newer on either side, only on one side, different or
identical. Copy single items across, or press **Synchronize…** to plan a sync:

| Mode | What it does |
|---|---|
| **Mirror** | makes the right side an exact copy of the left; items only on the right go to the Trash |
| **Update** | copies new and newer items in one direction |
| **Two-way** | copies the newer item in both directions |

The plan is shown before it runs. Each pair is checked again just before it is copied, so a file that changed
in the meantime is never overwritten by mistake.

On a Mac disk, names that differ only in upper and lower case (`Report.pdf` and `report.pdf`) are the same
item, so compare and sync treat them as one: a file renamed only in case is not copied again and never
deleted from the other side, and the other side keeps its old spelling, also when newer content is copied
over it.

![Comparing a project folder with its backup](images/compare.png)

---

## 7. Disk usage

**⋯ › Tools › Disk Usage** maps what takes up space in a folder. Click a block to go deeper, or select it
and use **Reveal in Strom**, **Quick Look** or **Move to Trash**. The legend colours files by kind.

![Disk usage map of a home folder](images/disk-usage.png)

---

## 8. Strom Mind

Strom Mind is a meaning layer over your files. It works on your Mac, without any language model, and **reads no
folder until you choose**: on the first start Strom asks which folders it may read. You can change the choice at
any time in Settings › Intelligence › Index › Choose….

Inside the chosen folders, Strom Mind builds a graph: files, the **entities** they are about (clients, projects,
people, years, document types) and how files relate (used together, versions, derived from, similar, moved
together). It learns from what you do and from the suggestions you accept or reject, and forgets connections you
no longer use.

Strom Mind finds files by what they are about in three ways, all without a language model:
[search by meaning](#search-by-meaning) in the search field, [Find Similar](#find-similar) and **Jump by Meaning**
(⌘P). The [Meaning section](#meaning-in-the-sidebar) of the sidebar shows what it has found, and
[links](#link-and-unlink) let you tell it what belongs together.

### Meaning in the sidebar

The **Meaning** section is a computed tree of **clusters** (groups of files that belong together, such as a
project), years and document types. A file can appear under several topics while existing once on disk. You can
pin, rename or hide branches. Click a cluster or an entity to see its files as a virtual folder, with a month
timeline and filters by document type.

**Groups on this Mac and groups in a cloud are kept apart.** Strom Mind never puts files on this Mac and files in
a cloud (iCloud Drive, OneDrive, SharePoint, Google Drive, Dropbox, Box) or on a network share into one cluster. A
topic that lives in both places shows as two clusters: “Project Alpha”, and “Project Alpha” with a **cloud icon**
and the name of its cloud (“OneDrive”). Clusters on this Mac come first, then each cloud, then network shares.
Hold the pointer over the cloud icon for the full name (“OneDrive – ExampleOrg”); VoiceOver reads it with the
cluster. The page of a cloud cluster shows the same mark and name above its files.

Projects, customers, people, years and document types are ideas, not places, so each stays one entry. When some of
its files are in a cloud, a small cloud mark says how many (“3 of 12 files are in OneDrive – ExampleOrg”), and its
page gets a **Where** filter: Everywhere, On this Mac, or one cloud.

After an update, clusters made earlier that mixed both places are split the next time Strom Mind regroups (within
the hour): the part on this Mac keeps the cluster, with its name and pin; the cloud part becomes a cluster of its
own and takes over the name you gave. A file you link to a cluster yourself stays there, wherever it is stored; the
cluster then says how many of its files are elsewhere. Tree and Net do the same with folders: a folder that exists
on this Mac and in a cloud is two branches, the cloud one named “Project Alpha (OneDrive – ExampleOrg)” with the
cloud mark.

![Clusters on this Mac and in clouds](images/cloud-groups.png)

Below the clusters, **People**, **Threads** and **Meetings** appear once Strom Mind has read mail, calendar,
contact or transcript files (see [Connections](#mail-calendars-contacts-and-transcripts-connections)).

![The Website Redesign cluster](images/clusters.png)

### Search by meaning

Choose **Meaning** in the search field (next to Names and Contents), or press ⌘⇧Space (in an experimental build,
⌘⇧Space opens Ask instead; see [Experimental features](EXPERIMENTAL.md)). Strom Mind then searches every folder it reads while you type, and finds files by their
names, by the people, projects and topics they are about and by the words in their text. Words like "last year"
narrow the search to a time. A kind of document on its own ("invoices") lists the files of that kind; next to
other words ("contracts penalty") it is one more word to look for, so notes that mention both are found as well
as contracts that mention a penalty. Other forms of a word count too (contract and contracts, smlouva and
smlouvy, Rechnung and Rechnungen), also inside the text of documents. The results are ordinary files: open them, drag
them, use their context menu. Next to each name Strom says **why** it matched, for example *matches “harbour”,
“budget” · in “Notes”*. Esc closes the results. A folder set to Off never appears, not even by name. **Collect**
and **Save** in the bar above the results gather them into a folder or keep the search as a Smart Folder.

![Search by meaning for "journal photo grid": notes, a sitemap and loose files, each with why it matched](images/meaning-search.png)

To see matches by meaning together with a normal name search, turn on **Add matches by meaning to name searches**
in Settings › Intelligence › Index: they are listed after the files whose names match, inside the current folder.

**Jump by Meaning** (⌘P) is the quick version: type what the file is about, then ↵ shows it in its folder and ⌘↵
opens it.

### Word forms

Search by meaning, Find Similar, file names and the names of people, projects and customers find the other forms
of a word in Czech, German and English: "smlouva" finds "smlouvy" and "smlouvě" (also typed without háčky and
čárky), "Vertrag" finds "Verträge", "invoice" finds "invoices" and "invoicing". German compound words are split:
"Rechnungsnummer" also finds a passage with "Rechnung" and "Nummer", and "Rechnung" finds "Stromrechnung". A file
with the word exactly as you typed it comes first, and highlighted words are shown as they are written in the file.
Names are found in other forms too ("Vzoráka" for the client "Vzorák"). Strom guesses each document's language from
its words; nothing is downloaded. Words whose vowels change (Czech "smlouva" and "smluv", English "mouse" and
"mice") are not joined.

### Find Similar

Right-click a file and choose **Find Similar** (also in the command palette and on files in the Meaning section).
Strom lists the files most like it, each with why: similar words, people, projects and topics they share, the same
cluster, or that you linked them or used them together.

### Link and unlink

**Link To…** (context menu or command palette) connects a file to another file or to a person, project or topic
(an existing one, or a new one you name). Select two files and choose **Link These Two Files** to link them at
once. The dialog also lists the links you made, each with **Unlink**. Links only tell Strom Mind what belongs
together; nothing changes on disk, and ⌘Z undoes a link or an unlink.

### Related and Why

- **Related** (⌥⌘R): what the selected file belongs to, its versions, what it came from and what you use with
  it, each with **Why?**
- **Why Is This Here?** explains why a file or folder is where it is, and what Strom Mind knows about it.

### Proposals inbox

Strom Mind suggests links, new projects, better names, better places and version clean-ups. Suggestions arrive in
the inbox (the tray button in the toolbar). **Nothing changes until you accept a suggestion**, and every accepted
change can be undone. Reject a suggestion, or choose "Never for this folder", and Strom adjusts what it suggests.

- **Moves, renames and clean-ups** are undone with ⌘Z, like any file operation.
- **Links, new entities, merges, projects and watched folders** are undone with **Undo**: in the message that
  appears after you accept, or in the list of recent accepts at the top of the inbox. Undo takes back only that
  accept; links you made yourself since stay. If the item changed since (for example you renamed it, merged it or
  linked more files to it yourself), Strom says why and leaves it as it is.
- Undo is possible for 30 days after you accept, for the last 50 accepts.

### Learned working folders

Strom notices folders outside the chosen ones where you really work, for example folders you open on several days
or where you create and rename files, and asks in the inbox whether to include them, with the evidence. It never
adds a folder by itself and never suggests system, hidden, app or cache folders.

### Privacy per folder

Every folder has a privacy level that its subfolders inherit. **Off** makes the folder invisible to Strom Mind:
its file names never reach search by meaning, the Tree or Net, and anything already derived from it is deleted at
once. The file manager still lists the files as usual. When you rename a folder or move it on the same drive, its
level goes with it as far as it is stricter than its new place: an Off or Local folder never becomes more open, but
a Cloud folder moved into a Local one is Local until you set it again. Details:
[PRIVACY.md › Strom Mind](../PRIVACY.md#strom-mind).

### What Strom Mind skips

Settings › Intelligence › Index › **Skip** lists what Strom Mind never reads: names such as `node_modules`,
patterns such as `*.tmp` (`*` and `?` match any characters) and folders (a path starting with `/` or `~`, with
everything inside it). Add your own and press **Skip**; Strom Mind forgets what it knew about them. The × stops
skipping one, **Restore Defaults** brings back the built-in list. **Files per folder** is the most files Strom Mind
reads in each folder it reads (200,000 unless you change it).

### Mail, calendars, contacts and transcripts (Connections)

Strom Mind reads mail you saved or exported (`.eml`, Outlook `.msg`), calendars (`.ics`), contacts (`.vcf`) and
meeting transcripts (`.vtt`) in the folders it reads, and makes **people**, **threads** and **meetings** from them.
No account and no network: only files on this Mac, under the same privacy levels as every other file (an Off
folder is never read).

- **People** appear in the sidebar under Meaning › People. A person is one e-mail address: two people with the
  same name but different addresses stay two people, and a name alone never links a file to anyone. A contact card
  with several addresses joins them. A person's page lists their mails, meetings, contact cards and the files you
  saved from their mails, with links to their threads and meetings.
- **Threads** group the replies of a conversation (by the messages' ids, or by subject when a reply lost them and
  shares a participant). The thread page lists the messages, oldest first, and the people in it; click a message
  to select it.
- **Meetings** come from calendar events and transcripts. A transcript joins the event of the same day with the
  same title. The meeting page shows the time, the place and the attendees. **Meetings by Date…** (in the command
  palette and in Settings) lists them by month.

Settings › Intelligence › **Connections** turns each kind on or off (off: the files stay ordinary, searchable
files, but no people, threads or meetings come from them), shows how many files Strom Mind found and where, and
**Detect** looks for such files in a folder you type, by name only. If Strom Mind does not read that folder yet,
**Let Strom Mind Read This Folder** adds it.

An agent you connected (MCP) sees a person, thread or meeting only when it may see at least one of the mail,
calendar, contact or transcript files it comes from, and only what those files say: never an e-mail address, an
attendee list, a place or the files you saved from a mail. A person whom those files name only by address is an
"Unnamed person" to the agent, and the agent finds people, threads and meetings by the id Strom gives it, not by a
name.

### Forget a folder, delete Strom Mind data

Two controls remove what Strom Mind has stored. Neither touches your files: they only delete Strom Mind's own data
on this Mac, and both ask before they do anything.

- **Forget this folder**: in Settings › Intelligence › Index, click **Forget…** next to a folder Strom reads, or
  choose **Forget in Strom Mind…** in the context menu of a folder (in the file list or the sidebar) that Strom
  reads or that lies inside one. Strom Mind forgets everything it knows about the files in that folder: their
  names and locations, their text and passages, links, entities found only there, proposals about them, what it
  learned from your decisions about them, what the Tree learned from them and chat conversations that cited
  them. Strom stops reading the folder. A folder inside one Strom reads is listed under **Forgotten folders** in
  the same pane; **Read Again** reads it again.
- **Delete Strom Mind data**: Settings › Intelligence › Index › **Delete Strom Mind Data…** deletes everything
  Strom Mind keeps (the index, passages, entities, links, proposals, learned working folders, what the Tree
  learned and, in a build with language models, chat history and the model request log) and starts Strom Mind again, empty. The folder choice is reset
  as well, so Strom reads no folder until you choose again. Privacy levels and model settings are kept.

On a Mac, Strom Mind's index is not part of your Time Machine backups, so a backup does not keep a copy of what
these controls delete.

### The first start after updating to 1.3.0

Strom Mind updates what it knows about each file from what it already has (names, folders and the text passages it
stored), without opening the files again. Only files whose text it does not have yet, and, once, your mail,
calendar, contact and transcript files (so that they become [connections](#mail-calendars-contacts-and-transcripts-connections)),
are read again, one at a time, only when the Mac is idle and on power. Its word index is rebuilt in the background
in the meantime (a few seconds to a minute): search by meaning and Find Similar answer at once, but say that matches
in the text of documents may be missing until it is done. Settings › [Health](#health-and-diagnostics) shows the
progress.

---

## 9. Tree and Net

**View › Tree** (⌥⌘T), or the **Tree** button, shows up to 1,500 of the most recently changed files of the
folders you chose. Switch between **Folders**, **Tree** and **Net** at the top right (⌥⌘1, ⌥⌘2, ⌥⌘3). Esc,
when nothing else is open, returns to Folders.

![Tree: time as the trunk, folders as branches, most used files highlighted](images/tree.png)

- **Tree.** The trunk is time (today at the top), a branch is a folder, a Finder tag or a kind of file (chosen
  on the left), a leaf is a file at the height of its date, and the roots are the places (Documents, Desktop,
  Downloads).
- **Net.** The same files without a trunk, around the centre. The more a file is used, the nearer the centre it
  sits.
- **It learns from use.** The way to a much-used file becomes a highway and the way to a favorite is amber.
  Files opened in the same sitting are linked, and a way you stop using fades over weeks.
- **Your Files** on the right: most used files and favorites for today, this week or all time, and your recent
  **Sessions** (files opened together).
- **A place is kept.** A branch keeps its side and a file its spot, so the picture does not shift when files
  come and go.
- **Hands on the trackpad.** Two fingers turn the tree and climb through time, a pinch brings the file under
  your fingers closer, and a click goes there. In the app, a double tap with two fingers (smart zoom) opens the
  file under your fingers or zooms in there, a firm press (force click) selects a file, and a three-finger swipe
  sideways switches between Tree and Net (with Swipe between pages set to three fingers in System Settings ›
  Trackpad). A Force Touch trackpad gives a light tick when the tree settles on a branch. With Reduce Motion turned
  on in macOS, the tree moves without animation.

![Net: the most used files nearest the centre, files opened together linked](images/net.png)

- **Save as Smart Folder.** When you have narrowed the tree (a branch in front, or words typed into Search),
  **Save…** at the bottom keeps it as a Smart Folder in Folders: it shows the files of that branch that contain
  your words, as the tree finds them, every time you open it.

The tree never changes files: it opens them and shows them in Folders. What it learns stays on your Mac, and
**Forget what I did here** deletes it.

---

## 10. Automation

### Folder rules

**Tools › Folder Rules…** watches folders while Strom is running and handles new files: move or copy (for
example into `~/Documents/Invoices/{YYYY}`), rename (`{YYYY}-{MM}-{DD} {name}` or Multi-Rename tokens; the new
name leaves out the extension, which the file keeps, and `[C]` is the first number that gives a name not yet
taken), add or remove tags, extract, compress, run a shortcut or an action script, or move to the Trash.

- **Apply to** decides whether a rule handles only the items that arrive after you turn it on (**New items only**,
  the default) or also the items already in the folder (**All items, also existing ones**). Turning on a rule
  for all items, or saving any change to an enabled rule for all items (it then handles every match again), asks
  first and says how many items match now.
- **Test** shows what the rule would do right now, without changing anything.
- **Run Now** applies the rule to existing items too.
- A rule handles an item once. It does not handle it again after Strom restarts, when you rename the rule, switch
  **Apply to** or **Include subfolders**, or turn it off and on, only when the item changes or when you change the
  rule's folder, conditions or actions.
  Rules don't feed each other either: what another rule makes of an item a rule has handled is not handled by the
  first rule again until it changes. An item a rule could not handle (see the **Log**), or a file Strom Mind found no place for, is tried again after Strom restarts.
- Every run can be undone with ⌘Z and is listed in the rule's **Log**. An item the undo puts back stays where it is: the rule leaves it alone until it changes (**Run Now** still handles it).
- A new rule starts disabled: turn it on after checking it.
- **Age** counts the days since the item arrived in the folder or last changed, whichever is later, so a file you
  have just copied or downloaded is never old, even when it brings an old date along.
- A rule extracts an archive only when its contents add up to at most 16 GB and leave 1 GB free on the disk;
  otherwise the archive stays and the **Log** says why. Use **Extract to folder** for bigger archives.
- Extract, Compress and Propose a place never download a file that is only in the cloud (iCloud or OneDrive
  placeholder). Such an item, or a folder that holds one, is skipped and the **Log** says why. Use **Download Now**, then the rule handles
  the file the next time it runs (or click **Run Now**).

**iPhone Inbox.** The template "iPhone Inbox (iCloud Drive)" creates the folder **Strom Inbox** in iCloud Drive when
you save the rule (iCloud Drive must be turned on). On your iPhone or iPad, tap **Share › Save to Files › iCloud
Drive › Strom Inbox**. When a file arrives on the Mac, Strom Mind proposes the folder it belongs in (Proposals Inbox); nothing moves
until you accept, unless you turn on auto-file. A file that is still only in iCloud gets its proposal once it has been
downloaded.

Rules are stored in `~/Library/Application Support/Strom/rules.json`, the items each rule has handled in
`rules-memo.json` next to it.

### Actions

Every executable file (or `*.sh`, `*.zsh`, `*.py` script) in the actions folder
`~/Library/Application Support/Strom/actions/` appears in the **Actions** context menu and the command palette.
**Show Actions Folder** creates the folder with a README and a sample script. Configure an action in its first
20 lines:

```sh
#!/bin/zsh
# strom-name: Resize images to 1600 px
# strom-applies: files          # files | folders | any | none
# strom-ext: jpg,jpeg,png,heic  # optional
# strom-icon: image             # optional
for f in "$@"; do sips -Z 1600 "$f" --out "${f%.*}-1600.${f##*.}"; done
```

| Item | Value |
|---|---|
| Arguments | the selected paths |
| Working directory | the current folder |
| Environment | `STROM_DIR`, `STROM_SELECTION` (newline-separated); `PATH` includes `/opt/homebrew/bin:/usr/local/bin` |
| Large selections | over 256 KiB of paths, `STROM_SELECTION` is not set; `STROM_SELECTION_FILE` names a file with one path per line instead (removed when the action ends). The arguments always hold every path |
| Limits | 120 s; the first 64 KiB of the output and of the errors are shown, the rest is discarded |
| Keys | ⌃⌥1 … ⌃⌥9 run the first nine actions |
| Result | paths the script prints (one per line) are selected when it finishes |

A program the script starts in the background (`cmd &`) keeps running when the script ends, but what it prints is
discarded; once you quit Strom, its next attempt to print fails, which stops most programs. Send its output to a
file (`cmd >log.txt 2>&1 &`) if you need it or the program should outlive Strom.

**Safety rules.** A script runs only if the script and the actions folder are owned by you and not writable by
group or others (symlinks are checked at their target). Otherwise the action is listed as blocked, with the
reason; fix it with `chmod go-w`. Strom never downloads or installs code. **Remove quarantine** always asks for
confirmation.

Built-in actions: Remove quarantine, Convert to JPEG and Resize images to 1600 px. Open in VS Code and Git status
are included as examples, off by default; turn them on in Settings › Advanced (**Show the example actions**). Git
status runs git with the folder's own repository settings, as typing `git status` in Terminal would (Strom turns off
the file-system monitor and hooks such a folder can name, but not every helper), so use it only in repositories you
trust.

### Apple Shortcuts

All your shortcuts are listed in the Actions menu (refreshed every 60 seconds; can be turned off in Settings ›
Advanced). Shortcuts whose names start with `Strom:` come first. Selected files are passed as input.

To open a folder in Strom from a shortcut or a Finder Quick Action, add **Run Shell Script** with input passed
as arguments:

```sh
/Applications/Strom.app/Contents/MacOS/strom-cli "$1"
```

### Links

| Link | Effect |
|---|---|
| `strom://open?path=~/Downloads` | opens the folder in a new tab (for a file: its folder, with the file selected) |
| `strom://reveal?path=/path/to/file` | shows the item in its folder |
| `strom://search?path=~/Documents&q=invoice&contents=1` | searches (names, or contents with `contents=1`) |

Use them from Shortcuts (**Open URLs**), launchers, notes or `open "strom://…"` in Terminal. A link can only
open, reveal or search: it never runs an action or changes files.

### Local API for scripts

The local API listens on 127.0.0.1 only and belongs to Strom's own window. The credential in
`~/Library/Application Support/Strom/instance.json` is for the command line and agents: it can check that Strom
runs (`GET /api/ping`), open or reveal a path in the window (`POST /api/remote {"cmd":"open"|"reveal","path"}`,
what `strom <path>` does) and use the agent routes, which see only the folders shared with agents. Everything
else, for example `POST /api/rename/mask`, answers 403 with `"code":"scope"`; use the Shortcuts actions (Rename
Files with Mask and the others) for that.

---

## 11. macOS integration

- Copy and paste, and drag and drop of files, with Finder and every other app; ⌥-drag copies instead of moving.
- **Quick Look** (⌘Y), **Open With**, **Share** (AirDrop, Mail and more), **Eject** (⌘E), **Connect to
  Server** (⌘K; file shares: `smb://`, `afp://` or `nfs://`; a password typed into the address is used for that
  connection only and is not kept in the recent servers), and live refresh when files change outside Strom.
- **iCloud Drive, OneDrive, SharePoint and other cloud storage** have their own sidebar section, and every item
  shows whether it is synced or online only: see [Cloud storage and SharePoint](#cloud-storage-and-sharepoint) and
  [Where your files are](#where-your-files-are). Files that exist only in the cloud are never downloaded in the
  background.
- **Edit menu.** Cut, Copy, Paste, Select All, Undo and Redo act on the text field you are typing in (also in open
  panels and in the Tree's search box) and on the selected files otherwise. Menu items that do not apply right now
  (Copy with nothing selected, Undo with nothing to undo, New Folder in a read-only folder) are dimmed.
- Finder › right-click › **Services** › **Open in Strom**. If it is missing, enable it once in System Settings ›
  Keyboard › Keyboard Shortcuts › Services.
- **Dock menu:** New Tab, Open Finder's Folder, pinned and recent folders.
- **Go › Open Finder's Folder** (⇧⌘F) opens the folder of the front Finder window.
- **Global shortcut** (Settings › Advanced; ⌃⌥⌘S, ⌃⌥⌘F or ⌃⌥⌘O, off by default) brings Strom to the front from
  any app; add ⇧ to open the front Finder window's folder.
- **Import from iPhone:** take a photo or scan a document straight into a folder.
- **Updates.** Strom from the GitHub releases can update itself: **Strom › Check for Updates…**, or once a day
  if you allow it when Strom asks on its second start. Builds made with Homebrew update with `brew upgrade`.

---

## 12. Command line

Homebrew installs the `strom` command. For a build from source:

```sh
scripts/install-cli.sh              # → ~/.local/bin/strom, or /opt/homebrew/bin/strom if writable
scripts/install-cli.sh --system     # → /usr/local/bin/strom (asks for sudo only if needed)
```

```sh
strom                               # opens the current folder
strom ~/Projects                    # opens the folder in a new tab of the running window
strom --reveal invoice.pdf          # shows the file selected, in a new tab
```

If Strom is running, the request goes to that window. If not, a new window starts in that folder. Once you have
used the window, a file shown opens in a background tab (one tab, reused until you look at it), and a message
offers **Show**: your own tab and selection stay as they were.

---

## 13. Settings

Open with ⌘, or **Strom › Settings…**.

![Settings › General](images/settings.png)

| Pane | Contains |
|---|---|
| **General** | Appearance, Look, New windows open, Default view, sorting, opening with a single click, Trash confirmation, **Storage marks** (what the marks mean) |
| **Sidebar** | which sections are shown, and their order; **Cloud storage** turns the Cloud section on or off |
| **Advanced** | global shortcut, Shortcuts list, the example actions, **Configuration › Export… / Import…**, and more |
| **Privacy & Security** | macOS permissions (with Full Disk Access status and **Show Steps…**), reset all settings |
| **Health** | how Strom is doing: version, data folder size, Strom Mind's index (including files not read because they are only in the cloud) and connections (which kinds are on, how many people, threads and meetings), store problems, the file watcher, volumes that stopped answering, folder rules, jobs; **Copy Diagnostics** and **Save Diagnostics…** |
| **Intelligence** | **Index** (which folders Strom reads, what is indexed, **Skip** list and files per folder, matches by meaning in name searches, Forget… per folder, Delete Strom Mind Data…), **Connections** (mail, calendars, contacts and transcripts) and **Privacy & Load** (privacy level per folder, when indexing runs, learned working folders). An experimental build adds Models, Tasks, Agents and Log |

### Health and diagnostics

Settings › **Health** (or **Strom Health** in the command palette) shows whether every part of Strom is working.
A yellow dot marks a problem. **Copy Diagnostics** puts a short report on the clipboard, **Save Diagnostics…**
saves it in Downloads. The report holds no file or folder names, no paths, no keys and no settings values: only
versions, counts, sizes and states. A folder that turns up in an error message is written as a code such as
`path#3fa2c1d0`, made for that one report. **What the report holds** in the pane lists everything in it.

After an update, Health also shows the work Strom Mind does once in the background (the word index being rebuilt,
how many files were updated without reading them and how many are read again), and it counts the times a check of
where your files are (a cloud provider or network volume) took too long.

![Settings › Health: Strom, data folder, Strom Mind, connections, stores, engine parts, file watcher, volumes, rules and jobs, with Copy Diagnostics and Save Diagnostics](images/health.png)

### Moving your configuration to another Mac

Settings › Advanced › Configuration:

- **Export…** saves your rules, pins, workspaces, smart folders and settings in one file in Downloads
  (`Strom-config-….json`). API keys are never in it. Tick **Include privacy levels** to add the privacy level of each
  folder; the file then contains the paths of those folders, including the ones set to Off.
- **Import…** shows the files it finds in Downloads (or type a path) and then what would change, section by section,
  and which folders don't exist on this Mac. Tick what to import. Imported rules arrive **turned off**: check them
  in Rules and turn them on there. Privacy levels are imported only when you tick **Import privacy levels**, and
  only where they make a folder more private; a folder that would become less private (for example Off → Local)
  stays as it is unless you also tick the box under the warning. An import never removes a privacy level.
- Before an import changes anything, your configuration is saved. **Undo** in the message after the import, or
  **Import…** › *Saved before earlier imports*, puts it back.

---

## 14. Permissions and data

macOS asks once for each protected location when you first open it: Desktop, Documents, Downloads, removable and
network volumes. Because moving to the Trash goes through Finder (so that **Put Back** works), macOS also asks once
whether Strom may control Finder. To browse everything without prompts, grant **Full Disk Access** in System
Settings › Privacy & Security. Strom's Settings › Privacy & Security shows the current status and links there.
**Help › Full Disk Access…** (or **Show Steps…** in Settings) shows the steps in a sheet, opens System Settings and
can show Strom in Finder, so you can drag it into the list. A "Permission denied" error means one of these
permissions is missing.

In the app, Strom Mind also follows macOS's Low Power Mode (it indexes as it does on battery) and pauses while the
Mac is running hot.

Where Strom keeps its settings, index, caches and logs, and how to remove all of it, is described in
[PRIVACY.md](../PRIVACY.md#what-strom-stores-and-where).

**Help › Export Diagnostics** writes a zip file to your Downloads folder with the version, logs and recent
messages, with tokens removed. Unlike the report in [Settings › Health](#health-and-diagnostics), its logs can
contain file names. It is never sent anywhere.

---

## 15. Keyboard shortcuts

Press **F1** or **?** in Strom for the complete list.

| Navigation | | Files | |
|---|---|---|---|
| ↵ | Open the selected item | F2 | Rename |
| ⌫ | Enclosing folder | ⌃M | Multi-Rename |
| ⇥ | Switch panes (dual pane) | F5 / F6 | Copy / move to the other pane |
| ⌘T | New tab | F7 | New folder |
| ⇧⌘F | Open Finder's folder | ⌦ / F8 | Move to Trash |
| ⌘K | Connect to Server | ⌘D | Duplicate |
| ⌘E | Eject | ⌘Z | Undo |

| View | | Tools | |
|---|---|---|---|
| Space | Preview pane | ⌘⇧P | Command palette |
| ⌘Y | Quick Look | ⌘, | Settings |
| ⌘I | Get Info | ⌥⌘R | Related files |
| / | Quick filter | ⌃⌥1 … 9 | Run action 1 to 9 |
| ⌥⌘T | Tree and Net | F1 / ? | Keyboard shortcuts |
| ⌥⌘1 / 2 / 3 | Folders / Tree / Net | ⌘P | Jump by meaning |
| | | ⌘⇧Space | Search by meaning |

| Mouse | |
|---|---|
| Middle-click a folder | open it in a new tab |
| ⌘-click / ⇧-click | add to the selection / select a range |
| Drag on empty space | select with a rectangle |
| ⌥-drag | copy instead of moving |
| Drag a folder to Quick access | pin it |

---

## 16. Troubleshooting and known limitations

**Strom does not open the first time.** A build that is not notarized is blocked once: try to open it, then
choose System Settings › Privacy & Security › **Open Anyway**.

**"Permission denied".** macOS has not given Strom access to that location. See [Permissions and
data](#14-permissions-and-data).

**A file is missing from search by meaning, Tree or Net.** Strom Mind reads only the folders you chose
(Settings › Intelligence › Index), never a folder set to Off, nothing on its Skip list, and no file that is only in
the cloud (download it first). Settings › Health counts the files it could not read, with the reason.

**Finder favorites are missing.** Finder favorites may not be readable on macOS 27. Settings shows the reason under
"Why are my Finder favorites missing?", with a **Copy details** button.

**Known limitations**

- If you start the engine yourself in a terminal, the link it prints (`STROM_URL=…?k=`) opens the window for as
  long as the engine runs. Anyone who can read that terminal can use it, so don't share the output.
- In a browser window (on Linux, or the engine without the app), the browser's own Reload asks you to open Strom
  again: start Strom again or open that link. The window keeps its access token in memory only, so that it never
  lands in the browser's files on disk. ⌘R (Ctrl+R) refreshes the folder and keeps the window.
- A build made with the Command Line Tools (including Homebrew) runs the app window on Apple silicon only; the
  engine inside is universal. An Intel build needs full Xcode.
- Shortcuts actions (App Intents) need a build with full Xcode.
- SharePoint libraries are reached only through OneDrive's sync on this Mac; Strom does not sign in to SharePoint.
- The Swift parts added in 1.3.0 (the Edit menu in text fields, menu dimming, the Full Disk Access sheet, trackpad
  gestures in the Tree, Low Power Mode) were written without a Mac and still need a test by hand
  ([Mac test checklist](MAC-CHECKLIST.md)).

To report a problem, paste the report from Settings › Health › **Copy Diagnostics** (no file names in it), or attach
**Help › Export Diagnostics** (logs, which can contain file names), and [open an issue](https://github.com/hub377/Strom/issues).
