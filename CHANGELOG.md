# Changelog

Strom uses semantic versioning; the build number (`CFBundleVersion`) is the
commit count of the release. Details: [docs/DESIGN.md](docs/DESIGN.md).

## Unreleased

* **New: Strom follows the Mac's Appearance and Accessibility settings.** The accent colour and the highlight colour
  of System Settings › Appearance now colour selections, the highlighted menu item, default buttons, switches,
  focus rings, progress bars, the sidebar symbols and the Tree and Net, in both looks, and change as soon as you
  come back to the window. Scroll bars are the Mac's own (Show scroll bars, Click in the scroll bar to). Reduce
  transparency makes every menu, dialog and toolbar button solid; Differentiate without colour puts I and O on
  switches; a window that is not active shows its selection in grey.
* **Fixed: Increase contrast in Dark made grey text unreadable** (dates, types, shortcuts and section titles got the
  dark grey meant for Light). Light and Dark now each have their own stronger values, and the accent colour gets
  more contrast too.
* **Fixed: design details in the Mac look.** White text on a light accent colour (Yellow, Green, Orange) was hard to
  read; the default button in Dark was pale; the destructive button in Dark was pink with dark text; the Tree and
  Net were always blue; neighbouring selected rows had gaps and rounded corners between them; with Appearance set
  to Light or Dark the page (and the Tree) could flash in the other one while loading.
* **Fixed: a menu no longer keeps a second item marked.** In the context menu and the Sort, View, More and
  breadcrumb menus exactly one item is highlighted, as in a macOS menu. An item with a submenu (Tags, Actions, Copy
  path) that the pointer only crossed stayed marked next to the item under the pointer, and its submenu opened by
  itself; an arrow key and the mouse could each mark an item in the More and View menus; and in a menu or a command
  palette list long enough to scroll, the arrow keys lost their place to whatever lay under the resting pointer.
  A menu that has just opened has no highlight until the pointer moves or a key is pressed.
* **New: Strom asks before anything leaves this Mac.** Strom never uploads anything itself, but a file put into a
  folder that iCloud Drive, OneDrive, SharePoint, Google Drive, Dropbox or Box syncs, or onto a network share, is
  no longer only on this Mac. Before a copy, move, paste, drop, Collect, extract, compress or sync does that with
  items that are not in that service already, Strom now asks, naming the service and the number of items; Cancel
  is the default. The same applies to Finder tags written by Tidy Folder and Write Topic as Finder Tag onto synced
  files, to context packs when the pack folder is synced, and to the diagnostics, Health and configuration
  exports when Downloads is synced (Strom offers a folder of its own instead). A folder rule whose destination is
  synced must be allowed once when it is saved; otherwise it does nothing and says why. "Don't ask again for this
  folder" is kept per folder and can be taken back in Settings › Privacy & Security. Nothing is asked when nothing
  leaves: moving inside one service, copying to this Mac or another disk, renaming, pinning, or linking a file to
  a topic. Agents can never answer for you. PRIVACY.md lists every case.
* **New: Tidy Folder is off for cloud folders.** A folder that iCloud Drive, OneDrive, SharePoint, Google Drive,
  Dropbox or Box syncs, or that is on a network share, is usually shared with others. Tidy Folder (Folders, Tags,
  Folders and Tags) is no longer offered there: the menu and palette entries are greyed out and say "Tidy is off
  for cloud folders. Turn it on in Settings › Privacy & Security.", the engine refuses it, and Strom Mind no
  longer proposes renaming or filing for such folders. Settings › Privacy & Security › **Allow Tidy in cloud
  folders** switches it on (off by default, kept on this Mac, not part of a configuration export). Folders on
  this Mac are tidied as before.
* **New: Strom asks before a tag or a name it proposes goes with a synced file.** A Finder tag travels with a
  synced file, and its name can tell a topic, a person or a project. Setting a tag by hand (**Tags** in the
  context menu, for one item or a selection) now asks when a synced file gets a tag it does not carry yet or another
  colour, naming how many of the selected files are synced ("2 of these 5 files are synced with OneDrive –
  ExampleOrg: the tags go with them"). Files on this Mac never ask, and removing a tag never asks. A folder rule
  that tags synced files must be allowed once when it is saved; otherwise it tags nothing there and says why.
  The same question comes before names Strom proposes are created in a synced folder: the folders Tidy makes
  (when Tidy is allowed there), a Collect folder named after a topic, and an accepted rename proposal. Names you
  type yourself (New Folder, Rename) are not asked. "Don't ask again for this folder" works as before.
* **New: cloud groups.** Strom Mind no longer puts files on this Mac and files in a cloud into one cluster. Files
  in iCloud Drive, in each OneDrive, SharePoint, Google Drive, Dropbox or Box folder and on each network share form
  clusters of their own, shown with a **cloud icon** (a network drive for shares) and the name of the cloud in the
  Meaning sidebar, on the cluster's page and in Tree and Net; clusters on this Mac come first. A topic that lives in
  both places is two clusters ("Project Alpha" and "Project Alpha" marked OneDrive). Projects, people, years and
  document types stay single and say how many of their files are in a cloud ("3 of 12 files are in OneDrive –
  ExampleOrg"), with a **Where** filter on their page. Existing mixed clusters are split the next time Strom Mind
  regroups: the part on this Mac keeps the cluster, its name and pin; the cloud part takes over the name you gave.
  Agents see the same separation, and the cloud's name only when its folder is in their scope. Nothing is read or
  downloaded for this.
* **Fixed: the sidebar was smaller than Finder's.** On macOS 26 and later Finder's sidebar has taller rows and
  larger icons; Strom's now has the same, and it follows System Settings › Appearance › **Sidebar icon size**
  (Small, Medium, Large) like Finder: row height, icons, text, section titles and the folder tree's indent
  change with it, in both looks and in Tree and Net (on macOS 13–15 with that version's sizes). Change the setting
  while Strom runs and the sidebar follows when you come back to the window.
* **Fixed: Homebrew needed `--HEAD`.** `brew install hub377/strom/strom-dev` now builds the latest
  release (1.3.0) without extra options, and `brew update && brew upgrade strom-dev` updates it.
  `--HEAD` still builds the newest code on `main`.

## 1.3.0 — Search by meaning, Tidy Folder, connections, where your files are

* **New: the Edit menu works in every text field, and menus show what applies.**
  Cut, Copy, Paste, Select All, Undo and Redo act on the text field that has
  the focus, also in open panels and sheets and in the Tree's search box,
  instead of on the selected files. Menu items that do not apply now (Copy
  with nothing selected, Undo with nothing to undo, New Folder in a read-only
  folder) are dimmed.
* **New: Help › Full Disk Access…** shows the steps in a sheet, opens System
  Settings and shows Strom in Finder to drag into the list, also when the
  System Settings link lands on the wrong page.
* **New: more of the trackpad in the Tree.** Smart zoom (two-finger double
  tap) opens or zooms in, force click selects a file, a three-finger swipe
  switches Tree and Net, and a Force Touch trackpad ticks when the tree
  settles on a branch.
* **New: Strom Mind follows Low Power Mode and heat.** In the app, indexing
  slows down in Low Power Mode as on battery and waits while the Mac is hot.
* **Fixed: smaller glitches in the window and its dialogs.** A disabled
  default button (Save, Copy to Right, Save and Show) showed as an empty grey
  capsule in the Mac look; it now reads like any disabled button. A long alert
  message or path ran out of both sides of the alert. Error and warning toasts
  drew a colour stripe along their round end. The command palette boxed a
  square focus ring inside its search field. A long context menu ran off the
  bottom of a short window; it now scrolls. Focusing the search field cut the
  last folder of the path in half instead of folding the path. With the
  preview and the Related or Chat panel open in a narrow window, the file list
  shrank to a sliver, and beside a side panel the Size column could be cut
  off. The palette said "New hTML page" and "New rich Text document".
* **New: see where your files are.** Every item now shows where its data
  lives, everywhere it appears (lists, icons, search results, the sidebar, the
  path bar, Get Info, the preview pane, Tree and Net): no mark for items only
  on this Mac, a cloud outline for items synced with iCloud Drive, OneDrive,
  SharePoint, Google Drive, Dropbox or Box, a cloud with an arrow and a dimmed
  icon for items that are online only, and a network drive for items on a
  network share. The path bar names the service, share or disk of the folder
  you are in; Get Info says “Stored: …” in words; the tooltip of an
  online-only item adds that Strom Mind skips files that are not on this Mac.
  Shapes, tooltips and VoiceOver text carry the meaning, not colour alone.
  “Where Your Files Are” (command palette, Settings › General, a click on the
  path bar label) explains the marks, and “Show Only Items on This Mac” hides
  online-only and network items in a window. Strom only looks at paths and the
  flags it already reads, so nothing is downloaded to tell.
* **New: SharePoint through OneDrive.** **Go › Open SharePoint Link…** (also in
  the command palette) takes a SharePoint or Teams link — a plain address, a
  sharing link with the path in it (`/:f:/r/…`, `/:w:/r/…`), a library view
  (`AllItems.aspx?id=…`) or a Teams file link — and opens the folder OneDrive
  syncs it to, with the file selected. A library that is not synced gets the
  one step to do in the browser (Sync, or Add shortcut to My files) and a
  button that opens the link there. Right-click an item in a synced library
  for **Copy SharePoint Link** and **Open in SharePoint**; synced libraries in
  the Cloud section show their site and address. Strom learns which library
  sits where from OneDrive's own settings on your Mac; when only a folder name
  matches, it says so and offers no address. No sign-in, nothing leaves your
  Mac, cloud-only files are never read, and agents never see these addresses.
* **New: Cloud in the sidebar.** Like Finder, the sidebar shows your cloud
  storage in its own section: iCloud Drive (moved there from Quick access) and
  every provider macOS keeps in `~/Library/CloudStorage` — OneDrive, synced
  SharePoint libraries, Google Drive, Dropbox, Box — with readable names such
  as “OneDrive – ExampleOrg”. A provider you add or remove shows up at once.
  Strom only looks at the folder names, so nothing is downloaded, and a
  provider that does not answer never holds up the sidebar. Collapse or hide
  the section like the others, or turn it off in Settings › Sidebar › Cloud
  storage.
* **New: Strom Health.** Settings › Health shows how Strom is doing: version
  and uptime, data folder size, Strom Mind's index (files, passages, files
  not read because they are only in the cloud, last scan), connections (which
  kinds are on, how many people, threads and meetings, numbers only), store
  problems, engine parts that stopped, the file watcher, volumes that stopped
  answering, storage checks that took too long, folder rules, jobs, and the
  progress of the one-time work after the update. **Copy Diagnostics** and
  **Save Diagnostics…** give a report without file or folder names, paths,
  keys or settings values; the pane lists exactly what it holds.
* **New: export and import your configuration.** Settings › Advanced ›
  Configuration saves rules, pins, workspaces, smart folders and settings in
  one versioned file (privacy levels only when you tick the box; never API
  keys) and imports it on another Mac with a preview of every change and of
  folders that don't exist there. Imported rules arrive turned off, an import
  never makes a folder less private unless you tick a second box, and the
  configuration you had is saved first, so Undo puts it back.
* **New: word forms in Czech, German and English.** Search by meaning, Chat,
  file names and entity names find the other forms of a word without any
  model: "smlouvy" and "smlouvě" for "smlouva" (with or without háčky and
  čárky), "Verträge" for "Vertrag", "invoices" for "invoice"; German compound
  words are split ("Rechnungsnummer" also finds "Rechnung" and "Nummer",
  "Rechnung" finds "Stromrechnung"). Exact words still come first, and the
  highlighted words are the ones written in the source. The first start after
  the update converts the index in place, without reading your files again:
  Strom Mind updates what it knows about each file from what it already has,
  and rebuilds its word index from the stored passages in the background
  (search answers at once meanwhile and says that matches in the text of
  documents may be missing for a moment; setting a folder to Off or forgetting
  it never waits). Only files whose text it does not have yet, and, once, your
  mail, calendar, contact and transcript files, are read again, one at a time,
  only when the Mac is idle and on power. A copy of the old index is kept until
  the new one is saved, and Settings › Health shows the progress.
* **New: search by meaning.** The search field has a third choice, **Meaning**,
  next to Names and Contents. It searches every folder Strom reads as you type
  and finds files by their names, the people, projects and topics in them and
  the words in their text, in other forms of each word too. Results are normal
  file rows, and each says why it matched (the words it matched, what it is
  about, its cluster). A kind of document on its own ("invoices") lists the
  files of that kind; next to other words ("contracts penalty") it is one more
  word to look for. It works without any language model. Settings ›
  Intelligence › Index can also add matches by meaning below a name search. In
  a build without models, ⌘⇧Space opens Meaning.
* **New: Find Similar.** Right-click a file (or use the command palette) to
  list the files most like it, with why: similar words, the people, projects
  and topics they share, the same cluster, files you linked or used together.
* **New: Jump by Meaning (⌘P).** A quick way to a file when you remember what
  it is about but not its name. ↵ shows it in its folder, ⌘↵ opens it.
* **New: Link To… and Unlink.** Link a file to another file, a person, a
  project or a topic, or select two files and choose Link These Two Files.
  Links and unlinks are undone with ⌘Z like any other change.
* **New: what Strom Mind skips.** Settings › Intelligence › Index lists the
  names, patterns and folders Strom Mind never reads, where you can add and
  remove them, and how many files it reads at most in each folder.
* **New: Collect into Folder.** Gather the selection, search results, an
  entity, a topic or Ask results into one folder as copies, moves or aliases.
  A preview shows every item, numbered names for taken ones and what is left
  out; it runs as one job and one ⌘Z takes it all back. Nothing is replaced.
* **New: Tidy Folder.** Strom proposes how to organise the loose files of a
  messy folder (by topic, kind or year), shown whole. Choose **Folders** (the
  files move into new folders inside it), **Tags** (nothing moves: each file
  gets a few Finder tags from what Strom already knows about it, such as a
  project or customer, its kind and its year) or **Folders and Tags**. Forms of
  one word become one tag, and tags you already have are reused rather than
  made again. Rename or switch off what you like, give a tag a colour, then one
  job does it and one ⌘Z puts everything back (it removes exactly the tags it
  added). Only the folder's own files move, only into folders inside it;
  planning reads no file; new tags show in the sidebar's Tags section.
* **New: topics as Finder tags.** Write an entity's or a topic's name as a
  Finder tag onto its files, with a preview; ⌘Z removes it again.
* **New: Smart Folders from meaning.** Save a search by meaning, an entity, a
  topic or a narrowed Tree/Net view (a branch, typed words) as a Smart Folder
  that shows the current files each time it opens; a search by meaning is
  searched again by meaning, so it shows what the search showed. Find Similar
  results have no saved form (collect them into a folder instead). In an
  experimental build an Ask result can be saved too.
* **New: mail, calendars, contacts and transcripts as people, threads and meetings.** Strom Mind reads
  `.eml`, Outlook `.msg`, `.ics`, `.vcf` and `.vtt` files in the folders it reads (no account, no network) and
  shows people (one per e-mail address, never matched by name alone), threads and meetings in the sidebar, each
  with its own page. Settings › Intelligence › Connections turns each kind on or off and detects such files in a
  folder you choose; Meetings by Date lists meetings by month. Their text is searchable too. In an experimental
  build, an agent sees a person, thread or meeting only when it may see one of the files it comes from, named only
  from those files (a person without a name there is an "Unnamed person"), never with an e-mail address, an
  attendee list or a place, never linked to a file saved from a mail, and under an id that spells no name.
* **Credit.** The README and this changelog name [@jvr-epiuse](https://github.com/jvr-epiuse), who
  contributed sort by date, dark mode and the native Mac look in 1.2.0.
  They also name [@schrfre](https://github.com/schrfre), who contributed the smoother Settings window,
  the Homebrew tap and install guide, hiding the Recovery and Preboot
  volumes like Finder, and the code map (graphify).
* **Fixed: sidebar items spilled out below the rounded sidebar.** In the Mac
  look on macOS 26, a long sidebar (for example an opened Macintosh HD or
  Library folder) drew its last items below the rounded bottom edge of the
  glass sidebar, over the window frame. The sidebar now scrolls inside the
  glass panel only, and its scroll bar stops short of the rounded corner.
* **Fixed: rows showed through the status bar of the inactive pane.** In dual
  pane, the dimmed status bar of the pane you are not working in was
  see-through, so the rows scrolling under it showed through its text. The
  bar is solid again; only its text is dimmed.
* **Fixed: a folder rule redid a run you had just undone.** When you pressed
  ⌘Z after a rule moved, renamed or trashed an item, the item came back, but
  the rule saw it as a new item and handled it again: a move or rename a few
  seconds later, a trash a minute later. A rule now leaves an item that an
  undo put back alone until the item changes, also while a long undo is
  still going on. Run Now still handles it.
* **Fixed: experimental controls in a normal build.** Make Context Pack…, the
  Context Pack button, Run Gardener Now, Chat with Your Files and Open Chat no
  longer appear in a build without language models, where they only led to an
  error. The normal-build smoke test checks the menus, the command palette and
  the Proposals window.
* **Fixed: `strom <path>` did nothing while an agent's engine ran.** With
  an agent's engine (no window) running, `strom <path>` and a plain `strom`
  handed the folder to that engine and exited without showing anything. They
  now start Strom with a window, which takes the data folder over as opening
  the app does. Requests waiting for a window are now limited to the newest
  32 and dropped after 2 minutes.
* **Fixed: unreadable privacy levels were forgotten after a restart.** When
  the privacy levels could not be read, Strom Mind paused and agents saw
  nothing, but only until Strom was quit or updated: the next start treated
  the moved-aside file as a fresh install and put every folder, Off ones
  included, at Local. Strom now stays paused across restarts until you
  restore the file or choose Start Over, and a missing file with a good
  safety copy loads that copy. Delete Strom Mind Data no longer deletes the
  privacy file's safety copies, so it can't undo this either.
* **Fixed: Strom Mind froze when a network share stopped answering.** With a
  privacy level set on a folder on a network share that dropped off without
  being ejected, every privacy check, and with it Strom Mind and chat,
  waited for that share. Strom now waits at most 2 seconds for such a
  folder, keeps its level, and leaves it alone for 30 seconds before asking
  again (and never asks again while the first question has not been
  answered). This also holds for the folder check behind Ask and the
  gardener, and for agents' requests, which no longer wait 2 seconds each.
* **Fixed: a renamed or moved folder lost its privacy level.** Renaming an
  Off or Local folder (in Finder or in Strom), or moving it on the same
  drive, made it inherit the level of its new parent within seconds, so a
  Cloud parent could let Strom Mind read it and send its text to a cloud
  model, and let agents list and read it. The folder now keeps its level
  for Strom Mind, models and agents, also after a restart; a remembered
  level only ever makes the new place stricter. Agents are now judged by
  the same identity rules as Strom Mind, so a hard link in a Cloud folder
  to a file of an Off folder is hidden from them too.
* **Fixed: Ollama's cloud models counted as "on this Mac".** A model such as
  `example:120b-cloud` runs through the Ollama on your Mac, but Ollama sends
  the request on to its online service. Strom treated it as a local model,
  sent it the content of Local folders and logged the request as staying on
  this Mac. Such models (a `-cloud` or `:cloud` tag, or a model Ollama lists
  as remote) are now cloud models: only Cloud folders are sent to them, the
  Log marks the requests as leaving this Mac, they count against the cloud
  token budget, and Settings names them. Before Strom sends the content of
  a Local folder to a model it has not seen in Ollama's list of models in
  the last minute, it asks Ollama for that list, also when Ollama is just
  starting (for this request, another one or Strom Mind) and sends
  nothing until the started Ollama has answered.
* **The access token no longer reaches other programs.** The window's token
  is only in the page when it was opened with a launch key: the app's own
  link, or the `STROM_URL=…?k=` link the engine prints in the terminal. A
  browser window the engine opens gets a key that works once and for 2
  minutes. Opened any other way, the page asks you to open Strom from the app.
  `instance.json` now holds only a separate key for the command line and
  agents (MCP), which reaches the command-line and agent routes and nothing
  else. **Changed:** scripts can no longer call the rest of the local API
  with the token from `instance.json`; use the Shortcuts actions instead
  ([user guide](docs/USER_GUIDE.md)).
* **One engine per data folder.** A second Strom engine on the same data
  folder no longer runs beside the first. Opening the app while an agent's
  engine runs takes that engine's place; opening it twice shows the window
  that is already open.
* **Data files survive crashes and damage.** Every file Strom writes is
  saved in a way a crash can't half-write, and each settings file keeps its
  previous copy. A damaged file is set aside and the previous copy is used; a
  file saved by a newer Strom is read but never overwritten. A banner says
  what happened. If the privacy settings can't be read, Strom Mind stays
  paused and agents see nothing, until you restore them or start over.
* **Clean shutdown.** Quitting stops running copies (removing partly copied
  files), saves everything and then exits, within about 3 seconds. A crash in
  one background part is written to the log and no longer takes the whole
  engine down. Help › Export Diagnostics now includes a redacted status
  report.
* **Programs Strom starts.** Strom starts other programs only from fixed
  system locations, with a minimal environment, and stops each one together
  with anything it started. API keys and passwords are never on a command
  line, so they no longer show in the process list.
* **Strom Mind is more robust.** When a model fails, files are indexed
  without it and retried later, with growing pauses instead of retrying in a
  loop. A watched folder on an unplugged drive or a disconnected share is
  kept until it is back. Folders reached through a link work. Office files
  and PDFs that unpack to huge sizes are refused. Old proposals, rejections
  and chats are trimmed. A bare year like "2024" is always a year. Settings
  warns about saved Claude model names that are retired.
* **Agents see less.** Agent answers from chat and passages no longer include
  counts of what was hidden from them. A file with several hard links gets the
  strictest privacy level of its drive.
* **File operations.** Renaming a folder can no longer replace a folder that
  appears at the target at the same moment. Folder rules skip files that are
  only in the cloud instead of downloading them, and try again once they are
  downloaded. Connect to Server accepts only smb, afp and nfs. The iPhone
  Inbox rule creates "Strom Inbox" in iCloud Drive. "New windows open › Last
  folder" works. `STROM_CONFIG` now keeps everything in that folder however
  Strom starts.
* **Undo for Strom Mind accepts.** An accepted link, new entity, merge,
  cluster or watched folder can be undone from the toast and from the
  Proposals window, once. Undo reverts exactly what that accept changed:
  links you made yourself afterwards stay. It explains why it can't undo when
  the item was removed, renamed, pinned or merged since. Undo data is kept for
  30 days and for the newest 50 accepts.
* **Forget this folder.** "Forget in Strom Mind…" in a folder's context menu
  and in Settings › Intelligence › Index makes Strom Mind forget everything it
  derived from the folder's files (names, text, links, entities, proposals,
  chats that cited them) and stop reading it. Forgotten folders can be read
  again. Your files are not touched.
* **Delete Strom Mind data.** Settings › Intelligence › Index deletes
  everything Strom Mind keeps and starts it again, empty; it reads nothing
  until you choose folders. Privacy levels and model settings stay.
* **No Time Machine copies of the index.** On macOS, what Strom Mind derives
  from your files is excluded from Time Machine, so a backup never holds what
  you told it to forget. Your settings stay in the backup.
* **API contract.** `/api/system` reports `apiVersion` (1) and
  `capabilities`, an always-complete set of true/false keys. Every JSON error
  carries a stable `code` next to the message. The routes
  `/api/mind/recluster`, `/api/mind/digest` and `/api/mind/packs` had no
  caller and are removed. `/api/mind/proposals/run` answers only in test mode.
  See [docs/DESIGN.md](docs/DESIGN.md) §4.
* **Fixed: Multi-Rename masks in the engine and the window agree.** 91 shared
  test cases now run against both. Counters that start at `0x10`, very large
  or small numbers, special upper- and lower-case letters (ﬁ, İ, the Greek
  final sigma) and trimmed metadata now give the same name in both places.
* **Fixed: a new rule could vanish in the Rules window.** A rule started from
  a template while the list was still loading is no longer replaced by the
  first saved rule.
* **Fixed: agents could open an Off folder by spelling it differently.** On
  a Mac drive that ignores upper and lower case, an agent that asked for
  `…/Shared/finance` instead of `…/Shared/Finance` got the listing and the
  text of an Off folder (or of a Local one, or of the context pack folder)
  inside a shared folder. The same happened when the Off level was set on a
  link to the folder and the agent asked for the folder itself. Agents are
  now judged by the real folder, by the same privacy check as Strom Mind,
  whatever the spelling or accents. A hand edit of the privacy settings file
  that opens a folder now reaches agents only after Strom starts again, as it
  does for Strom Mind.
* **Fixed: agents' questions failed after Strom restarted.** When the Strom
  app took over from an agent's engine, or Strom was quit or restarted,
  `strom_ask`, `strom_passages`, `strom_chat` and semantic search kept
  calling the engine that was gone and failed until the agent happened to
  list or search files. When the Strom app was quit and opened again, every
  tool of the agent failed ("invalid token") until the agent was restarted.
  They now go on through the running Strom (or start one) at once; a
  question whose connection broke after it was sent is still not asked
  twice.
* **Fixed: the window's token reached the browser's files.** In a browser
  window (Linux, or the engine without the app), Chrome wrote the window's
  access token to its profile folder: in the saved session, through the PDF
  preview's address and through cached thumbnails. Any program of yours could
  read it there and use the whole local API. The page now keeps the token in
  memory only, shows PDFs without it in their address, and thumbnails are no
  longer cached by the browser. The browser's own Reload therefore asks you to
  open Strom again (start it again or open the terminal link); ⌘R (Ctrl+R)
  still refreshes the folder. In the Strom app a reload works as before.
* **Fixed: Checksums and Compare Folders hung on a named pipe.** A FIFO in
  the selection, or on both sides of a compare with "compare contents", kept
  the dialog spinning for good. It is now reported as not a regular file and
  the rest of the result comes back.
* **Fixed: three renames could still replace a file another program had
  just created.** Multi-Rename (and its rollback after an error), undoing a
  rename and Extract Here checked that the name was free and then renamed,
  so an item another program put there in between was replaced without a
  trace. They now never replace anything: Extract Here and the rollback of
  Multi-Rename take the next free name (the rollback names it in the
  error); Multi-Rename and Undo stop and say that the name is already taken.
* **Fixed: Undo could put back the wrong item from the Trash.** After the
  Trash was emptied and another item with the same name was trashed, undoing
  an older "Move to Trash" (or a copy, sync or rule that replaced an item)
  moved that other item into the old folder. Undo now checks that the Trash
  still holds the very item Strom moved there and otherwise says it is no
  longer in the Trash.
* **Fixed: Undo History could undo more steps than you confirmed.** A copy
  that finished or a folder rule that ran while "Undo 3 steps?" was open was
  undone as a fourth step. Undo now stops and asks you to check the list
  again when a step was added after the list was shown. The context menu's
  "Undo <step>" item likewise undoes only the step it names.
* **Fixed: a job waiting for your decision vanished when the window
  reloaded.** A copy waiting on a name conflict, or a paused job, lost its
  dialog and its Cancel button after the page reloaded, kept one of the two
  job slots and could leave later copies stuck at "Preparing…" until Strom
  restarted. The window now shows such jobs again, with their dialog and
  buttons, as soon as it reconnects.
* **Fixed: a folder could be copied into itself over and over.** With a
  destination typed in another case (`~/documents/projects` for
  `~/Documents/projects`) or reached through a firmlink path, copying
  Documents into it was not recognised as copying a folder into itself: the
  copy wrote dozens of nested copies until the path was too long, and could
  fill the disk. Sync accepted two such nested folders in the same way. Both
  now say the folder can't be copied into itself, or that the two folders
  are inside each other. Moving an item into its own folder by another
  spelling no longer renames it to "name 2".
* **Fixed: Mirror sync could delete a backup after a rename that only
  changed upper and lower case.** Renaming `report.pdf` to `Report.pdf` and
  then mirroring with "delete extra items" planned a copy and a delete; the
  copy was skipped and the delete moved the backup's only copy to the
  Trash. Compare Folders and Sync now treat names that the disk sees as one
  item (case, and accents written in two ways) as one row, and a sync never
  deletes an item it copies under another spelling. Newer content is
  written under the backup's own spelling, so the backup keeps its names
  and Undo puts the old file back under its old name.
* **Fixed: Open in VS Code and Git status were always on.** The user guide
  called them examples that are off by default, but both were in the Actions
  menu and on the ⌃⌥ keys. They are now off until you turn them on in
  Settings › Advanced. Git status no longer runs the file-system monitor or
  hooks that a folder's own `.git` settings name, so a downloaded project can
  no longer start a command of its choosing that way.
* **Fixed: a Connect to Server password was kept in plain text.** A password
  typed into the address (`smb://name:password@server/share`) was saved with
  the recent servers in the preferences file, passed on the command line of
  `defaults` and shown in the list, the address field and the message. Recent
  servers are now kept and shown without the password, and passwords an
  earlier version saved are removed when Strom starts. macOS asks for the
  password the next time.
* **Fixed: a folder name with a control character broke all settings.** On
  macOS, opening a folder whose name holds a control character (for example
  from a downloaded archive) saved it as the last folder, and from then on no
  setting could be read or changed until Settings › Reset. Such a folder is
  no longer remembered as the last folder, and settings that already hold
  such a name are read again, with the character replaced.
* **Fixed: undoing a large copy could trash your edits.** Undo of a copy
  with more than 20,000 items checked only the first 20,000 for changes, so
  it moved a copy you had edited since to the Trash. Undo now leaves such a
  copy where it is and says it is too large to check. The same applies to
  folders created by copy jobs, Sync and folder rules.
* **Fixed: content search found nothing in a folder typed in another
  case.** A folder opened as `~/documents` instead of `~/Documents` (typed in
  the path bar, or as a smart folder's scope) dropped every Spotlight hit, so
  content searches and smart folders that search contents stayed empty. Hits
  are now matched to the folder itself, whatever its spelling.
* **Fixed: renaming to another spelling of the same name.** On a disk that
  treats two spellings as one name in more ways than upper and lower case
  (for example two encodings of an accented letter), renaming an item to
  the other spelling failed with “already exists”. The item is now renamed.
  A second hard link of the same file still counts as taken.
* **Fixed: proposals showed agents the names of clusters made from hidden
  files.** When an agent proposed a link to a cluster that also holds files it
  may not see, the title, the result after you accepted it and the undo record
  named the cluster by its full label or your own name for it, and proposals
  from the gardener carried its wording to the agent. Agents now see the label
  they see everywhere else, no undo record, and no detail, evidence or cluster
  name that the gardener, a model or you wrote.
* **Fixed: link suggestions named hidden files to agents.** The evidence of a
  suggested link ("related file … is about …") could name files in folders
  that are not shared with agents, for example a Local file you opened
  together with a shared one. Agents now read only the related files they can
  see, and the counts and group names of a suggested topic come from those
  files, too.
* **Fixed: agents saw context packs made from a hidden folder.** A context
  pack made from a folder lists no files, and agents saw such a pack, with the
  folder's name and your purpose text, even when the folder was not shared
  with them. Agents now see only packs that list files, all of which they may
  see.
* **Fixed: agents could find out an entity's earlier names.** After you
  renamed or merged an entity, agents could still search for it and look it
  up by its old name, so trying parts of a name told them the old one, even
  when it came from files they may not see. The entity's id, which is made
  from its first name, also showed the old name in every answer. Agents now
  find entities only by the name they see, and know a renamed entity by an id
  made from its new name; a cluster label or a suggestion's text that still
  names the old one is worked out again or left out for them. What an agent
  wrote itself, such as a suggestion's text or a context pack's name, comes
  back to it exactly as written, so it cannot use it to test a guessed old
  name.
* **Fixed: agents saw suggestions made from files they may not see.** A
  suggested link that only hidden files supported was listed to agents, and
  the confidence of suggested links, topics and places counted related files
  in folders not shared with them. Suggestions of a new file name or a new
  entity that the gardener, a model or you wrote were listed with that name.
  Agents now see a link only when at least two files they can see support it,
  with confidence worked out from those files, and no longer see new names
  that others wrote.
* **Fixed: Move to Trash copied items from other disks onto your Mac.** When
  Finder could not move an item to the Trash (no permission to control
  Finder, no answer, or Cancel in its "delete immediately" question), Strom
  copied the item into the Trash on your Mac's disk, with no progress and no
  way to stop it, which could fill the disk. Now Strom only renames the item
  into the Trash of its own disk; on a disk without a Trash (a network share)
  and after Cancel in Finder the item stays where it is.
* **Fixed: jobs stuck behind a disk that stopped answering.** When a network
  volume went offline during two copies, Cancel left both jobs running and
  every later copy, move, trash, extraction or compression waited forever.
  Now a cancelled job that can't stop within 3 seconds is shown as cancelled
  and the next job starts; it finishes stopping when the disk answers again.
* **Fixed: hidden leftovers after a crash.** A move to another disk, a
  replace or an extraction that was cut off by a crash, a forced quit or a
  power cut left a hidden `.strom-…` copy in the destination folder that took
  space for good. Strom now notes these while they exist and cleans up at the
  next start; an item that was being moved goes back where it came from.
* **Fixed: half-written copies looked finished.** A copy, a new archive or an
  extracted folder was written under its final name, so a paused job, a crash
  or a pulled drive left a truncated file that looked complete. Folder rules
  and sync acted on it, and because it was dated "now", sync rated it newer
  than the original: "update" kept the broken backup for good and "two-way"
  copied it back over the good original. Now these items are written under a
  hidden name and appear only when complete (not yet the folder a folder
  rule's Extract action creates); Compare and sync never list Strom's own
  temporary items, even with hidden items shown. If another app creates the
  same name while a copy or sync is still writing, a copy that then fails or
  is cancelled never deletes, lists or undoes that app's item, and when the
  unfinished copy itself goes missing the message says the copy was
  interrupted.
* **Fixed: folder rules moved folders that were still being filled.** A rule
  for folders (for example "kind is folder → move") waited for files to stop
  growing but not for folders, so it moved a folder that Finder, an unzip or a
  sync app was still copying into, and the rest of the files went nowhere.
  Now a rule leaves a folder alone until nothing in it has changed for a
  moment, and handles it on its next run.
* **Fixed: a failed replace by moving to another disk could lose files.**
  If the original folder could only partly be removed and the item being
  replaced could not go to the Trash, Strom deleted the moved copy, and the
  files already gone from the original were lost. Now the moved copy is kept
  next to the old item (for example as "Photos 2") and the message says so.
* **Fixed: a crafted tag attribute could exhaust memory.** A file whose
  Finder tags had been crafted to point many entries at the same data (it can
  arrive in an archive, on a disk or a share) made Strom use gigabytes of
  memory each time its folder was shown. Tag values above 64 KB are no longer
  read, Strom stops decoding any property list that asks for far more work
  than its size allows, and a tag value that names one long tag over and over
  is refused instead of being listed once per mention.
* **Fixed: tagging a symbolic link tagged the file it points to.** Tagging
  or untagging a link, from the menu or a folder rule, changed the file the
  link points to, which could be in another folder or on another volume, and
  the link showed that file's tags. Tags now apply to the link itself.
* **Fixed: overlapping tag changes could lose a tag.** Two tag changes on
  the same files at the same time (two menu clicks on a large selection, a
  Shortcut, a folder rule) could each keep only their own tag, while both
  reported success. Tag changes on an item now wait for each other, and a
  change stops when the window that asked for it has gone.
* **Fixed: tag changes could not be undone.** Adding or removing a tag from
  the context menu or with the Add Tags and Remove Tags shortcuts left
  nothing in the undo history, so ⌘Z undid an older, unrelated operation
  instead. Each tag change is now one undo step.
* **Fixed: undoing a rule's tags removed tags set since.** Undoing a folder
  rule that had added or removed tags wrote back the whole old tag list, so
  tags added afterwards, in Strom or Finder, were lost, also on another file
  that had taken the name. Undo now takes back only what the rule changed,
  and refuses when the file was replaced.
* **Fixed: pinning a Finder favorite moved it in Finder's sidebar.** With
  "Show Finder favorites" off, pinning a folder that was already a Finder
  favorite moved it to the bottom of Finder's sidebar; it now stays where it
  is. Unpinning an item Finder could not find (iCloud Drive, a moved folder)
  did nothing visible and stopped Strom from changing Finder's sidebar for 5
  minutes. Strom now says why, and the next pin works.
* **Fixed: an interrupted Multi-Rename could hide your files.** When Strom
  quit, crashed or lost a network or USB disk in the middle of a Multi-Rename
  (or Rename Files with Mask), the items were left under hidden names such as
  `.strom-rename-9a03…`: the folder looked empty and nothing recorded the old
  names, while the error said "Rolled back". Items whose new name is free are
  now renamed directly, only swaps pass through a temporary name, and a record
  of the rename in Strom's data folder gives every item its old name back, at
  the latest when Strom next starts with the disk connected. Strom checks that
  each item is still the same file and leaves a folder alone where you renamed
  items of it yourself in the meantime. An error now names the items that
  could not get their old names back.
* **Fixed: a folder rule's rename gave files a second extension.** The mask
  shown by the rule editor and the user guide, `{YYYY}-{MM}-{DD} {name}.{ext}`,
  renamed `invoice.pdf` to `2026-12-07 invoice.pdf.pdf`. The mask is the name
  without the extension, which the file keeps; a mask that ends in `.{ext}`
  no longer adds it twice. The editor and the guide now show
  `{YYYY}-{MM}-{DD} {name}`.
* **Fixed: `[C]` in a folder rule's rename was always 1.** Every file got the
  same name (`Scan 1`, `Scan 1 2`, …), and with "Replace" each new file sent
  the previous one to the Trash. `[C]` is now the first number that gives a
  free name: `Scan 1`, `Scan 2`, `Scan 3`.
* **Fixed: folder rules read brackets in file names as rename tokens.**
  `{name} done` renamed `T-Shirt [M].pdf` to `T-Shirt 12 done.pdf` (12 being
  the month). A file's own name is now kept as it is.
* **Fixed: a rule's Test showed other dates than Run Now.** After a planned
  move, Test looked for the date taken, picture size or camera at the path the
  file would get, found nothing and used the modification date, while Run Now
  used the photo's date taken. Test now reads them from the file itself.
* **Fixed: Rename Files with Mask could run Strom out of memory.** A long mask
  or find and replace text (for example in an imported shortcut) made the
  engine build names of hundreds of megabytes. It now stops at 1 KB and marks
  the name as too long, and refuses mask, find and replace texts over 4 KB.
* **Fixed: `strom` without a folder did not open the current folder.** The
  `strom` command that install-cli.sh and Homebrew install opened the New
  windows folder (or a browser window) instead of the folder you were in. It
  now opens the current folder, as `strom .` does; `--start` still wins.
* **Fixed: build log in the shared /tmp.** `build-strom.sh` wrote its log to
  `/tmp/strom-build.log`, a fixed name that another account on the same Mac
  could point elsewhere. The log is now `dist/build.log` in the source
  folder, and the build shows when the updater was left out.
* **Fixed: a release could leave Intel Macs out, or be an experimental
  build.** The release script published whatever the release Mac built: with
  only the Command Line Tools an app window for Apple silicon only and without
  the Shortcuts actions, and with `STROM_EXPERIMENTAL=1` set the build with
  language models, agents and the camera. It now refuses both: a release is
  built with full Xcode, runs on Apple silicon and Intel (macOS 13 or later)
  and has the Shortcuts actions, and it is always the normal build.
* **Fixed: a small crafted PDF could crash Strom.** A PDF page made of
  millions of nested brackets ended the engine with a stack overflow when
  Strom Mind indexed it, and again after every restart. An array inside an
  array is now skipped without being read, and the file is read like any
  other.
* **Fixed: small crafted PDFs could use gigabytes of memory or keep reading
  past the time limit.** Nested arrays, a content stream listed thousands of
  times on a page, one long array shared by thousands of pages, an object
  stream whose header claims millions of objects, overlapping object-stream
  entries, a ToUnicode CMap whose few lines stand for millions of codes or
  that holds millions of empty entries, a long /Differences array, and an
  unbalanced font dictionary are now read within fixed limits. One font's
  CMap can no longer use up what the other fonts of the file need. A CMap
  range with a one-byte destination no longer makes the whole PDF unreadable.
* **Fixed: small crafted spreadsheets and presentations could use gigabytes of
  memory.** An .xlsx whose cells all repeat one long shared string, an .ods
  cell repeated 50 times, or a slide listed thousands of times no longer
  builds all of that text: reading stops once 4 times the 2 MB text limit is
  gathered. A sheet, slide or notes page listed again is read once, a
  workbook keeps at most about 2 million shared strings, and reading a
  workbook stops at its time limit. What is indexed is unchanged.
* **Fixed: action output could fill the disk.** What an action script
  printed went to a hidden temporary file that grew without limit (only the
  first 64 KiB were shown), and a program the script left running in the
  background kept writing into it. Output past 64 KiB is now discarded as it
  arrives and nothing is stored. A background program's output also no longer
  overwrites the script's own output in the result window. What such a
  program prints is discarded too, and once Strom quits its next attempt to
  print fails, which stops most programs: send its output to a file
  (`cmd >log.txt 2>&1 &`) if it should keep running.
* **Fixed: Quick Look copies of archive items stayed behind.** Showing a
  file from inside an archive in Quick Look left a copy in the temporary
  folder for a day, or until macOS cleaned it up if Strom quit first, and
  every new Quick Look of it made another copy. The copy is now removed when
  the Quick Look window closes, when Strom quits, and after a crash at the
  next start.
* **Fixed: thumbnails could download iCloud documents.** In the icons view
  with Quick Look thumbnails, a Keynote, Pages or Numbers document (or another
  package) that "Optimize Mac Storage" had moved to iCloud was handed to Quick
  Look for its thumbnail, which could start downloading it. Such items now
  show their type icon and the cloud badge, like other files that are only in
  the cloud.
* **Fixed: large selections were missing from the action docs.** For a
  selection whose paths add up to more than 256 KiB, an action gets
  `STROM_SELECTION_FILE` (a file with one path per line) instead of
  `STROM_SELECTION`. No document said so, and a script that read only
  `STROM_SELECTION` saw nothing selected. The help in the Actions window,
  the user guide, DESIGN and the README written into a new actions folder
  now describe it.
* **Fixed: the tree showed files of folders set to Off.** A chosen folder set
  to Off, or lying inside an Off folder, still gave Tree and Net the files
  directly in it, and what the tree had learned about a folder's files
  (opens, favorites, files opened together) stayed after the folder was set
  to Off. Now nothing set to Off reaches the tree, and setting a folder to Off
  deletes at once what the tree learned about its files.
* **Fixed: a slow share was taken for one that does not respond.** Opening a
  folder with many subfolders on a slow network share or disk could keep the
  folder tree busy past the 10-second limit for a hung volume: Strom said the
  volume isn't responding and refused every folder on it for 30 seconds. Now
  only the listing itself counts. After 2 seconds the tree stops checking
  which subfolders have folders of their own and shows the rest as
  expandable.
* **Fixed: folder names ending in a space.** "Forget in Strom Mind…" on a
  folder whose name ends with a space forgot the folder of the same name
  without the space (or nothing), and kept reading the one you chose. A
  watched folder, the last folder and the folder new windows open in lost
  the space the same way. Such paths are now kept exactly as they are.
* **Fixed: "internal error" for a path through a file.** A path whose parent
  is a file (`report.txt/x`, for example from an old link or shortcut) gave
  500 `internal`, and so did a path through a loop of symbolic links. They
  now give 404 `not_found` and 400 `invalid`, as
  [docs/DESIGN.md](docs/DESIGN.md) §4 says.
* **Fixed: holding Delete trashed one item after another.** Holding Delete, F8
  or ⌘⌫ a little too long moved the selected item to the Trash and then, as
  the key repeated, each item selected after it. A held key now trashes once;
  press it again for the next item.
* **Fixed: a held Return could confirm a question before it was read.** When
  Return pressed a button that asks first (Move to Trash in Find Duplicates, a
  sync that deletes, Delete in Folder Rules), the key's repeat confirmed the
  question at once. The dialog now answers only a new press of Return.
* **Fixed: a drag from another web page could move files.** In a browser
  window, a drag that carried Strom's own drag type with any file paths was
  accepted: dropped on a folder it moved those files there, dropped on Chat it
  attached them. Only rows dragged from Strom's own list are dropped now.
* **Fixed: a file shown from the command line or by an agent took over the
  window.** `strom --reveal` and an agent's "show in Strom" replaced the folder
  and selection of the tab you were using, so your next key press could act on
  that file. The file now opens in a new tab; once you have used the window,
  the tab opens in the background (one tab, reused until you look at it) and a
  toast offers Show.
* **Fixed: turning on a folder rule for all items acted without asking.** A
  rule set to "All items, also existing ones" handled every matching item
  already in the folder as soon as its switch was turned on, while the status
  said it applied to new items only. Turning it on, or saving a change to an
  enabled rule for all items, now asks first and says how many items match;
  the status says it includes existing ones.
* **Fixed: Off deleted too much, or too little.** Setting a folder to Off also
  deleted what Strom Mind knew about a folder inside it that you had kept at
  Local or Cloud, including your own links, accepted proposals and copies in
  context packs. Off chosen through a link, or with the folder's name typed in
  another case, deleted nothing at once. Now Off deletes exactly the files
  that are Off, whichever way the folder was named, and the check at start-up
  also removes their names, change-log lines and pack copies.
* **Fixed: confirmed names outlived Off and Forget.** A customer, project or
  person found only in a folder you then set to Off or forgot stayed in Strom
  Mind once you had confirmed it, and could be sent to a cloud model as if
  you had typed it in. Such names are now deleted with the folder's files,
  and a name without any file behind it is never sent to a model.
* **Fixed: chat history kept answers from folders set to Off.** Earlier answers
  drawn from a folder you then set to Off stayed in the conversation, with the
  quoted text and file names, and were sent along with follow-up questions.
  Now Off removes them from the conversation, and an earlier answer goes with
  a follow-up only to a model that the folders it came from still allow.
* **Fixed: the search index kept words of forgotten files.** After Forget or
  Off, Strom Mind's search index on disk still held the paths of the files and
  every word of their text until a rare clean-up. It is now cleaned at once.
* **Fixed: decisions about forgotten files kept their paths.** Rejected
  suggestions, "never for this folder" choices, suggestions to move files into
  the folder, undo data of a merge and what Strom noticed about folders you
  visit still named the files and folders after Forget or Off, and a name
  suggested for one of those files stayed in what Strom learned. They are now
  deleted with the rest.
* **Fixed: Off was not completed after a restart.** When Strom Mind was not
  running as a folder was set to Off, was stopped before the deletion
  finished, or kept data from an older version, conversations, change-log
  lines, pack copies and older copies of its index could keep what came from
  that folder. Strom Mind now completes the deletion when it starts, and Off
  also deletes the copies of the index set aside earlier.
* **Fixed: a chat answer could bring back a deleted conversation.** When an
  answer was still being written while you deleted its conversation, cleared
  the history, forgot or turned Off a folder it drew on, or deleted Strom
  Mind's data, the finished answer saved the conversation again, sources
  included. Such an answer is now shown but not saved.
* **Fixed: an Off or forgotten folder could come back after a restart.** If
  Strom Mind's periodic save was still writing when you set a folder to Off
  or used Forget this folder, that older save could land last and put the
  folder's names, summaries, vectors and passage text back on disk, where the
  next start loaded them again. Saves of the index and of the passage index
  now run one at a time, so the newest state is the one kept.
* **Fixed: quitting while Strom Mind was busy lost recent changes.** If
  Strom Mind was in the middle of a file (waiting for a model or reading a
  long PDF) when you quit, it waited for that file before saving, the
  3-second shutdown ran out and Strom exited without saving. What changed
  since its last periodic save (up to half a minute: proposals you rejected,
  entities you renamed, links you removed, recent indexing) was lost, and
  temp copies of files opened from archives stayed behind. Strom Mind now
  saves first and then stops, and the temp copies are removed first.
* **Fixed: a file being read when its folder was set to Off or forgotten
  was indexed anyway.** If Strom Mind was still reading a file (a large PDF
  can take half a minute) when you set its folder to Off or used Forget this
  folder, the file's text was stored for chat after the folder had been
  cleared, and kept until the next check up to 10 minutes later; a forgotten
  file could even be quoted in chat. Strom Mind now checks the folder again
  after reading the file and before storing anything, and keeps nothing.
* **Fixed: a folder rule could take a paused Safari download apart.** A rule
  that includes subfolders went into Safari's "….download" folder and could
  move or extract the unfinished file inside it, which broke the download.
  Rules now never look inside a download in progress.
* **Fixed: folder rules repeated their actions after a restart.** A rule
  handled again, at every launch, the items it had already handled since it
  was turned on: a rename that adds a prefix added it once more and a copy
  made another copy. Renaming a rule, or turning it off and on, did the same.
  Strom now remembers what each rule has handled (`rules-memo.json`) and only
  handles an item again when it changes or when the rule's folder,
  conditions or actions change.
* **Fixed: iPhone Inbox files that arrived in the cloud got no proposal.** A
  file still only in iCloud was handed to Strom Mind as a placeholder it
  can't read, so the place was guessed from the name or not found, and the
  file was never looked at again after it downloaded. The rule now skips such
  a file, says so in the Log, and proposes a place once it has been
  downloaded.
* **Fixed: two folder rules could rename or move a file in an endless loop.**
  Two rules whose actions matched each other's results, for example one
  adding a prefix and one adding a suffix, or one moving files from folder A
  to B and one from B to A, kept handling the same file, filling the undo
  history. A rule now leaves alone what another rule made of its own result,
  so each rule acts once.
* **Fixed: "Clean up old downloads" could trash a file that had just
  arrived.** The rule condition labelled "days since modified" counted from
  the file's creation date, which a Finder copy, a download that keeps the
  server's date or an unpacked archive can set years back; such a file went
  to the Trash seconds after it arrived, and a file edited yesterday still
  counted as old. Age now counts from when the item arrived or last changed,
  whichever is later, and the editor says so ("Age (days since added or
  changed)").
* **Fixed: a folder rule on a network share could keep Strom from opening.**
  When the share had stopped answering (after sleep or a network change),
  Strom waited for it before showing its window, and saving the rules, even
  to turn that rule off, waited too. Rules are now set up in the background:
  the window opens at once, the rules can be saved at once, and the folder
  rules start working once the share answers again.
* **Fixed: a folder rule could fill the disk by extracting an archive.** The
  extract action had no limit on the total size and no check of free space,
  so a small archive that unpacks to a huge size, landing in Downloads with
  the "extract and trash" template on, was written until the disk was full,
  and quitting did not stop it. A rule now extracts an archive only when its
  contents add up to at most 16 GB and leave 1 GB free; otherwise the
  archive stays and the Log says why. Quitting stops an extraction and
  removes the half-extracted folder.
* **Fixed: folder rules told Strom Mind about files of Off folders.** A
  "Propose a place" rule on a folder set to Off, and its Test button too,
  gave Strom Mind the file's name and location, which could then show in the
  Tree and in a proposal. Such a file now gets "No suggestion" and Strom Mind
  keeps nothing about it, also for a folder below an Off folder. What older
  versions kept this way outside your watched folders is forgotten at start.
* **Fixed: files you linked to a cluster could lose the link.** When the
  hourly regrouping no longer found a cluster you had linked files to
  (yourself or by accepting a suggestion), it removed the cluster together
  with your links, and Undo of that accept then failed. Such a cluster now
  stays, with your links.
* **Fixed: agents could fill the Proposals inbox.** An agent sending many
  proposals could take all 30 places in the inbox, after which the gardener's
  suggestions and an iPhone Inbox rule's place proposals were silently
  dropped, and the agent was told its proposal was a duplicate. All agents
  together now keep at most 10 proposals open and are told when the inbox has
  no room; a "Propose a place" rule always gets its proposal in, as
  documented.
* **Fixed: Strom Mind stopped saving after a full disk.** When the disk was
  full or the data folder could not be written, one failed save of the
  passage index made Strom Mind think it had nothing left to save, so
  later saves and the save at quit wrote nothing, and the next start read
  every file again. Strom Mind now tries again at the next save and at quit,
  and a banner says when its index could not be saved.
* **Fixed: Strom Mind mixed up folders after a batch rename.** When
  Multi-Rename shifted or swapped folder names (Chapter 1 → Chapter 2,
  Chapter 2 → Chapter 3, or Archive → Archive 2023 and Current → Archive),
  Strom Mind listed some files in the wrong folder until its next full scan,
  and after 10 minutes forgot files it wrongly thought were gone, along with
  the links you had made to them. Each folder's files now follow that folder.
* **Fixed: old text stayed in Strom Mind after renaming only the case of a
  name.** On a Mac, renaming "Report.txt" to "report.txt" or "Projects" to
  "projects" left the text of the old name in the chat index for good, so
  chat could still quote it, and Forget in Strom Mind on the renamed folder
  did not remove it. A folder typed in another case in the path bar was also
  indexed a second time. Strom Mind now drops the old name's text within ten
  minutes, Forget and Off remove it at once, and a folder typed in another
  case is indexed under its real name.
* **Fixed: the window's token could reach the browser.** Open Image in New
  Window or Open Video in New Window on the preview handed its address, with
  the window's token, to the default browser and its history; Copy Video
  Address and Copy Image put it on the clipboard, and dragging the preview
  picture into a browser, a text field or a folder carried it along. The
  Strom app now opens no address on this Mac outside its window and no longer
  offers those items (nor Download, or Share for a video), and the preview's
  picture, video and the thumbnails can no longer be dragged out.
* **Fixed: opening a file when Strom was not running.** `strom report.pdf`,
  `strom --reveal invoice.pdf`, a Quick Action or a `strom://open` link for a
  file started Strom in the home folder or the saved tabs, with nothing
  selected. It now opens the file's folder with the file selected, as when
  Strom is already running, and a folder opened this way gets its own tab.
* **Fixed: the camera stayed on after the window reloaded (experimental
  builds).** When the window reloaded while Pilot ran (after the page crashed
  or the engine restarted), the camera light stayed on while the window showed
  Pilot as off. The camera now goes off with the page that started it.

### Documentation

* **New documentation.** A new README with screenshots, a complete
  [user guide](docs/USER_GUIDE.md), [Building and releasing](docs/BUILDING.md),
  [Experimental features](docs/EXPERIMENTAL.md), SECURITY.md and
  CONTRIBUTING.md.
* **Corrected.** The documentation now separates what a normal build has from
  what only an experimental build (`STROM_EXPERIMENTAL=1`) has: language
  models, Chat, the gardener and agents (MCP). Claims that 1.2.0 fixed the
  token limitation and keys in the process list are corrected; both fixes ship
  in this release instead (see above). The MCP guide no longer says that Documents, Desktop and
  Downloads are read by default.
* **Screenshots are generated.** `scripts/docs_screenshots.py` builds a normal
  engine, creates a demo home folder with made-up names and photographs the
  main views into `docs/images/`, now also search by meaning, Tidy Folder with
  tags and Strom Health.
* **Documentation for 1.3.0.** The README says what is new, the user guide has
  the new features in its structure (Cloud storage and SharePoint, word forms,
  the first start after the update, Health, configuration export) with an
  index of what is new, and PRIVACY.md lists every new file Strom keeps.

## 1.2.0 — Date sorting, dark mode, native look, updates, quieter in the background

* **Sort by date, with folders mixed in.** The toolbar's Sort menu has
  **Keep Folders on Top** (on by default, as before; the same setting as
  Settings › General › Sorting). Switch it off and folders and files are
  ordered together, so Date modified shows the newest item first whether it
  is a folder or a file. Choosing Date modified starts with **Newest First**;
  the menu says Newest First / Oldest First instead of Ascending / Descending
  for dates. Items changed at the same moment are ordered by name.
  Contributed by [@jvr-epiuse](https://github.com/jvr-epiuse).
* **Dark mode.** Settings › General › **Appearance**: System (follows the
  Mac, the default), Light or Dark. It applies at once to the whole window,
  its menus, Settings, the tools, Strom Mind, Chat, Tree and Net, and to the
  title bar and Quick Look. It replaces 1.1.4's hidden `defaults write …
  Appearance` key, whose value is taken over once. Contributed by
  [@jvr-epiuse](https://github.com/jvr-epiuse).
* **A native Mac look.** Settings › General › **Look**: **Mac** (the default)
  looks like a Mac app of macOS 26, with a glass sidebar, the toolbar in the
  title bar and system symbols; **Classic** is Strom's window as before, with
  tabs on top and a labelled command bar. The switch applies live, and
  Appearance works in both looks. The native look was contributed by
  [@jvr-epiuse](https://github.com/jvr-epiuse).
* **Updates inside the app.** Strom from the GitHub releases can update
  itself: **Strom › Check for Updates…**, or once a day in the background if
  you allow it when Strom asks on its second start (nothing is checked before
  you answer). Updates must be signed with Strom's own key. Details: PRIVACY.md
  › Updates.
* **Smoother Settings.** The Settings window opens and closes with a
  spring animation, and its height follows the pane you switch to instead
  of jumping. Each pane opens at its remembered size. All of it is off
  with Reduce Motion. Contributed by [@schrfre](https://github.com/schrfre).
* **Strom does much less while you're not using it.**
  * Strom Mind's duplicate check (every 15 minutes) no longer reads up to
    3,000 files (2 GB) again each time: it remembers each file's checksum
    and reads only new or changed files.
  * While Mind waits for you to be idle or for power, it checks less and
    less often (up to once a minute) instead of every 5 seconds; each check
    started `pmset` and `ioreg`.
  * Folders are watched with FSEvents instead of being re-read every
    2 seconds to catch files that are edited in place.
  * A hidden, minimized or covered window stops watching its folders, and
    the Finder favorites check pauses; Strom refreshes what it shows when the
    window comes back.
  * The app no longer pings its server every 5 seconds or checks the Dock
    menu every 2 seconds and Mind every 30 seconds: they update when
    something changes. In a browser, three menu hooks no longer poll
    forever.
* **Fixed:** a search could hang the Mind's passage index (a second read
  lock while the indexer waited to write).

## 1.1.4 — Tree and Net in the white look, tests in the build

* **Tree and Net are the new ones (Strom Tree 2), in the same white macOS look
  as the rest of Strom.** The dark green tree and its design files are gone
  from the app and from the source. View › Tree (⌥⌘T) opens it over the
  window with its own toolbar; Folders in its view switch, ⌥⌘T, or Esc when
  nothing else is open goes back.
  * **A place is kept.** A branch keeps its side and lane and a file its spot
    (worked out from its path and date, kept in Strom's data folder), so
    files do not move when others come and go.
  * **Readable at every distance:** branch names with count and last change,
    then the three most used files of each branch, then rows. Front view
    (0 or Home), a Legend, "Changed since…", a time rail.
  * **Related** shows a file with the files opened in the same sitting;
    **Sessions** lists the last sittings. The card says why a file looks the
    way it does; a wrong link can be removed for good, one file's history
    forgotten.
  * Branches are **folders, tags and kinds**: what the disk has. Nothing is
    worked out from the files.
  * The tree shows up to 1,500 files (was 420) and does not change files:
    it opens them and shows them in Folders.
* **Strom reads no folder until you choose.** There are no default folders any
  more. On the first start Strom asks "Choose the folders Strom reads" and
  lists the folders of your home folder to tick; you can add any other
  folder. Strom Mind, Tree and Net work only inside what you ticked. Choose
  again at any time: Settings › Intelligence › Index › Choose…, or the button
  the tree shows while nothing is chosen. A folder you untick is no longer
  read and what was read from it is forgotten; "Read No Folders" is a choice
  too. After the update from an earlier version, the folders it read by
  default (Documents, Desktop, Downloads) are dropped and what was read from
  them is forgotten until you choose. "Suggest folders I work in" is off
  unless you switch it on.
* **White by default.** The window, its menus and the tree are white also
  when the Mac is in Dark mode. `defaults write cz.strom.app Appearance
  system` follows the Mac, `dark` is always dark.
* **Tests are part of the build.** `build-strom.sh` smoke-tests the new build
  before it installs anything (`scripts/smoke_build.py`): the engine on a
  private temporary home, then the window's page in the Mac's own web engine,
  where the app tests itself. The first build of a version also runs the
  engine's own tests. If anything fails, nothing is installed. Needs only
  Xcode's command-line tools, Go and python3; no Playwright.
* **Locked down a little more.**
  * A request that changes something and comes from a foreign web page is
    refused even with the right token (a second lock behind the token).
  * The window hands only web, mail and System Settings links to the Mac; no
    other kind of address leaves it.
  * The tree's test hooks exist only while the engine runs with `--test`;
    the app you use has none.
  * What the tree learns is checked before it is kept (no times in the
    future, bounded sizes) and stays readable only by you.

## 1.1.3 — Safety

A review of 1.1.2 (eleven reports in `docs/review/`, plan in `docs/PLAN.md`)
found problems that could lose data or expose files. This release fixes the
ones that need no change to the Mac app itself; the build cannot fail on
Swift because no Swift changed. Security of the access token and the
architecture work follow in 1.2.0.

* **The Mac check no longer touches your data.** `check-strom.sh --full` and
  `build-strom.sh --check` used to replace all folder rules with a test rule
  and then save an empty list. The check now runs on a private temporary
  configuration, refuses to start on the real one, and reports checks it
  cannot run as skipped. `build-strom.sh` asks before quitting a running
  Strom, quits only the copy in /Applications and swaps the app with a
  rename and rollback.
* **Strom Mind proposals cannot trash the wrong file.** "Older version"
  proposals offer the Trash only for byte-identical copies and check the
  files again when you accept; numbered and dated series (Invoice 2024-01 to
  04, Scan 1 to 3) are never versions of each other. No merges of different
  identifiers (PRJ-101 / PRJ-102). A proposal that no longer matches the
  files says so and changes nothing.
* **File operations.** Replace keeps the old file until the new one is
  complete. Undo works after moving to the Trash through Finder. Sync checks
  each pair again before it writes and never overwrites a newer file from an
  old plan. Moves never overwrite. External tools run with a time limit.
* **Privacy levels follow the real file.** Another spelling of a path (upper
  and lower case, accents) or a link in a shared folder no longer changes a
  folder's level. A model server on another computer counts as leaving the
  Mac: it gets only folders set to Cloud. Names from Off folders no longer
  reach any model prompt. Setting a folder to Off deletes at once what Strom
  Mind derived from it.
* **Cloud-only files stay in the cloud.** Indexing, thumbnails, Duplicates,
  Compare, checksums and preview no longer download iCloud or OneDrive
  placeholders. Preview offers Download instead.
* **Agents (MCP).** Every route an agent can call decides by the real file
  behind an id; no names, counts or evidence from folders the agent may not
  see; proposals only for visible files, never Trash or merge, with a title
  written by Strom and the agent's name on the card; context packs made by
  an agent are reference lists without copies. A new test drives every agent
  tool and route against an Off folder.
* **Window.** Sidebar section headers always respond (the Smart Folders
  header could lose the click while the list redrew), work from the
  keyboard, and sections can be hidden. A smart-folder view has Close.
  Removed controls that did nothing: Max workers, the greyed AirDrop /
  Recents / Network entries. "New windows open: Last folder" works. File
  names show hidden direction characters. Settings explains why Finder
  favorites are missing.
* **Texts.** PRIVACY.md, README and the MCP documentation now say what the
  app does, including the automatic indexing by Strom Mind and the known
  limitation of the access token until 1.2.0.

## 1.1.2 — Strom learns where you work

* **Learned working folders.** Strom Mind notices folders outside the
  watched folders where you really work — you open them in Strom on 3 or
  more days within two weeks, or open, create, rename or move 3 or more
  files there (macOS "last opened" dates of files there count too) — and
  **proposes** watching them in the inbox: "You often work in ~/Work/Atlas —
  include it in Strom Mind?", with the evidence ("visited on 4 days, opened
  6 files") and the privacy level the folder will have ("Local — local
  models only"). Activity spread over the subfolders of one project
  proposes the project folder. Nothing is added without you.
* **Accept** adds the folder (marked "learned") and indexes it in the
  background, so Chat can answer from it. **Reject** keeps it quiet for 60
  days; **Never for This Folder** for good. At most two such suggestions are
  open at a time.
* **Never suggested:** anything outside your home folder (external drives
  and network mounts only with an extra confirmation), ~/Library, apps and
  packages, hidden, node_modules/.git/build/cache folders, the Trash, Off
  folders, Strom's own folders, folders already watched; a folder with more
  than 200,000 files is replaced by its busiest subfolder.
* **Settings › Intelligence › Privacy & Load:** "Suggest folders I work in"
  (on by default; off forgets what Strom noticed), the watched folders with
  where each came from (Default / Added by you / Learned) and the "Never
  suggest" list, each with a remove button.
* Agents (MCP) never see these suggestions and can't accept them. What
  Strom notices stays on this Mac (`learn.json`: folder paths, times and
  kinds of activity — no file names or contents) and never reaches a model.

## 1.1.1 — Chat fixes

* **No more example questions from test data.** The empty chat suggests
  generic questions first ("What is this folder about?", "Find where … is
  mentioned") and then ones learned from your own files: the folder you
  are in, recently used files, the topics your files are about. Nothing
  from folders set to Off.
* **Drag & drop into Chat.** Drop files or folders (from Strom's list, or
  from Finder and other apps in the Strom app) onto the chat panel — they
  appear as chips above the input ("Quotes · folder · 12 files", × to
  remove) and answers come only from them. The paperclip attaches the
  selection; "Ask About This File…" attaches the file too.
* **Answers about files that weren't read yet.** Chat now reads the files
  of the current folder, the attachments and files you name on the spot —
  also outside the watched folders — and shows "Reading 3 files…". Large
  folders: the first 200 files right away, the rest in the background.
  Questions that name a file ("summarize the harbour notes") find it even
  with a typo. Off folders are still never read.
* **Clear explanations instead of empty answers:** "This folder is set to
  Off", "Strom couldn't read X (reason)", "No text found (scanned PDF?)",
  "unsupported file type", with an **Index this folder** button.
* **Chat starts in This folder** when a folder is shown (All files only on
  Home and similar places).
* **Ollama answers fixed:** long prompts were silently cut by Ollama's
  small default context, so the model often said it found nothing — the
  context is now sized to the prompt; slow Macs no longer time out while
  the model loads (waits up to 10 min for the first word, 2 min between
  words); answers come in the language of your question (Czech, German,
  English…); thinking blocks of reasoning models are hidden; earlier
  answers in the conversation no longer confuse the source numbers.
* When Ollama isn't running, the model fails mid-answer or "Use AI models"
  is off, Chat shows the most relevant passages and says why.

## 1.1.0 — Chat with your files

Ask questions about the *contents* of your files and get answers with
sources — with Ollama (default), any configured model, or no model at all.

* **Reads whole documents:** PDF (PDFKit in the app, a built-in extractor
  otherwise), Word, Excel, PowerPoint, OpenDocument, RTF, HTML, e-mail,
  text — split into passages with page/sheet/slide/heading locations.
* **Hybrid search** (BM25 keyword index + vectors + the Strom Mind graph),
  max 3 passages per file, scope: all / this folder / selection / entity /
  cluster / Ask result.
* **Answers stream** with numbered citations that open the file at the
  passage; unsupported questions get "I couldn't find this in your files".
  **Without a model** (or with Use AI models off) you get the most relevant
  passages instead.
* **Privacy:** Off folders are never read; a cloud model never gets passages
  from Local folders (shown as "N sources skipped"); every request in the
  transparency log; chat history only on your Mac (can be turned off/cleared).
* **MCP:** `strom_passages` (Claude grounds its own answers in your files)
  and `strom_chat` (off unless you allow agents to use Strom's model).
* Fixed: tests no longer leave Strom Mind running in the background.

UI (web, DESIGN §20.9):

* **Chat panel** (View › Chat, **⌥⌘J**, sidebar Meaning › Chat, row menu
  "Ask About This File…"): ask about the contents of your files and get a
  streamed answer with numbered citations. Click a citation or a source to
  open the file in a tab, selected, with the preview showing the cited
  passage highlighted (PDFs open at the cited page).
* Sources list under every answer (file, page / sheet / slide / section,
  snippet with your words marked); Copy answer, Make Context Pack from the
  sources, Show Sources as a virtual folder; Stop button (Esc) while it
  writes.
* **Scope chip**: All files, This folder, Selection, or the entity, cluster
  or Ask result you are looking at (defaults to the current context).
* **Model indicator** ("Ollama · gemma4:12b", ☁ for cloud) and
  **"No model — passages only"**: without a model (or with "Use AI models"
  off) Chat shows the most relevant passages instead of an answer. A note
  says when passages from local-only folders were skipped for a cloud model.
* **History**: earlier conversations (open, delete, Clear History); New chat.
* Ask mode in the search field gets **Answer / Find files**; ⇧⌘Space in the
  Ask field sends the question to Chat.
* Settings › Intelligence › **Index**: what was read, files that couldn't be
  read and why, Rebuild Index; Keep chat history, passages per answer.
  Agents: **"Agents may use Strom's model"** (off by default). Tasks: "Chat
  answers" route.
* Accessibility: the conversation is a polite live region; citations are
  buttons named like "Source 2: Contract.pdf, page 4"; everything works from
  the keyboard (F6 reaches the panel, arrows move between sources).
* Smoke tests: 117 checks (real docx/xlsx/PDF/txt fixtures and a broken
  docx, streaming fake Ollama/OpenAI/Anthropic answers, citations, extractive
  mode, folder scope, cloud skip, history, index status, MCP
  `strom_passages`).

## 1.0.1 — Ollama starts by itself, works fully without models

* **Ollama auto-start:** when Ollama is installed but not running, Strom
  starts it in the background (the Ollama app hidden, or `ollama serve`)
  when Mind needs it; at most one attempt every 2 minutes, gives up after 3
  failures. Status in Settings › Intelligence and the onboarding card:
  Running / Starting… / Installed — not running (Start Ollama) / Not
  installed. Setting "Start Ollama automatically when Strom needs it".
* **Stop Ollama** button (asks first if Strom didn't start it — other apps
  may use it); a manual stop is respected until you start Ollama again or
  relaunch Strom. Optional "Stop Ollama when Strom quits" (only an Ollama
  Strom started).
* **Use AI models** master switch: off → no model requests at all and no
  Ollama starts; Strom Mind keeps working on its built-in engine and rules.
* MCP: folders behind a symlink (macOS `/var` → `/private/var`) now get
  their privacy level correctly — fixes the agent-visibility tests on macOS.
* Strom Mind: cluster numbering and proposal order no longer depend on the
  disk layout (deterministic across runs).
* `check-strom.sh` tells "Ollama installed but not running" apart from
  "not installed"; Go tests never start your real Ollama.
* Smoke tests: 106 checks (start, auto-start, stop, not installed, no-model
  mode).

## 1.0.0 — Strom Mind

The first full release: everything from 0.1–0.8 plus **Strom Mind**, a
self-evolving meaning layer over your files that people and LLMs can use.

Strom Mind (engine):

* A local **graph** of files, entities (customers, projects, people, topics,
  years, document types) and relations (used together, versions, derived
  from, similar, moved alike, your own links). It learns from Strom's
  operations, the file watcher and macOS's "last used"/"where from" data;
  unused relations fade (90-day half-life); your links never do.
* **Proposals** (links, new entities and projects, better names and places,
  version clean-ups) that adapt to what you accept or reject; **Why is this
  here?** explanations; computed **meaning tree**; **context packs**;
  **gardener** reviews.
* **Models:** Ollama by default (models chosen by the Mac's memory), Apple's
  on-device model, LM Studio/OpenAI-compatible local servers, and opt-in
  Claude (Anthropic) or OpenAI; a built-in lexical engine when no model is
  available. Task routing with fallbacks, per-folder privacy (Off / Local /
  Cloud), transparency log, Keychain for API keys, load policy (on power and
  idle by default).
* **MCP server** (`strom-server --mcp`) for Claude Desktop, Claude Code and
  other agents: search, ask, related, explain, entities, clusters, recent
  changes, context packs, list, summaries — read-only plus proposals that
  you accept in Strom. Folders agents may see are enforced on the server.

Window (web UI):

* **Meaning** section in the sidebar: Inbox (open proposals), then Clusters,
  Customers, Projects, People, Topics, Years and Document types, loaded as
  you expand them. Topics that appear in more than one place are shown in
  italics. Right-click to pin, rename, hide or show hidden topics, or to make
  a context pack. Clicking an entity or cluster opens it as a **virtual
  folder**: the real files from all folders, listed like any search result
  (copy, rename, Quick Look and Trash act on the real files), with a
  month-by-month timeline and document-type filters.
* **Related** panel (⌥⌘R) for the selected file: contexts, versions, derived
  files, files used together and similar files, each with a “Why?”, plus
  “Why is this here?”. The row context menu gets Show Related, Why Is This
  Here? and Make Context Pack….
* **Proposals inbox** (toolbar button with a badge, or the sidebar Inbox):
  accept or reject; “Never for This Folder”. Accepting a move or rename uses
  the normal file operations, so ⌘Z undoes it. Run Gardener Now is also
  here.
* **Ask** (⇧⌘Space, or Ask in the search field): ask a question in plain
  language. The answers open as a virtual folder that also shows how Strom
  understood the question.
* **Make Context Pack…** writes `CONTEXT.md` + `context.json` (optionally
  with links to or copies of the files) to ~/Documents/Strom Context Packs.
  **Copy as Context** puts the CONTEXT.md text on the clipboard without
  writing anything.
* **Settings › Intelligence**, in five sections:
  * Models: Ollama status and address, hardware tier, recommended models with
    their sizes and Download buttons, model overrides, providers, and API key
    fields (write-only).
  * Tasks: provider and model per task, plus gardener schedule and Run Now.
  * Privacy & Load: watched folders, privacy per folder, MCP access to
    local-only folders, and load policy.
  * Agents: the MCP snippets for Claude Code and Claude Desktop with Copy
    buttons, and an **Add to Claude Desktop…** button that shows the
    config diff first and writes a backup.
  * Log: the transparency log of every model request.
* First-run **onboarding card** in the Meaning section. It finds Ollama and
  shows the models recommended for this Mac with download progress, or
  offers **Use without models**.
* Rules: new action “Propose a place (Strom Mind)” and the template
  **iPhone Inbox (iCloud Drive)**.
* Smoke tests: a fake Ollama server (tags, chat, embed, pull) and 16 new
  checks; 100 checks in total.

Native app:

* **Import from iPhone or iPad** (Continuity Camera): File › Import from
  iPhone or iPad, or right-click a folder › Import from iPhone… — Take
  Photo, Scan Documents or Add Sketch on the phone; the picture is saved in
  the folder as “2026-11-24 Scan.pdf” / “… Photo.jpg” (never overwriting:
  “… 2”, “… 3”) and selected.
* **Apple on-device model** (macOS 26+, Apple Intelligence on): Strom can use
  Apple's built-in model as a local provider. Without it — older macOS,
  Intel, Apple Intelligence off — Strom simply reports it as unavailable.
* New menu items: View › Related (⌥⌘R), Go › Ask Strom… (⇧⌘Space), Tools ›
  Proposals Inbox, Make Context Pack…, Run Gardener, Strom › Intelligence
  Settings…; Dock menu › Ask Strom…. Tools › Multi-Rename… is now ⌃M (⌥⌘R
  belongs to Related).
* The Dock icon shows the number of open proposals; notifications when
  indexing finishes or new proposals arrive while Strom is in the background
  (allowed in System Settings › Notifications; builds without a Developer ID
  may get none).
* `check-strom.sh` / `mac-check.sh`: v1.0 section (Ollama detection, MCP
  smoke test, Apple model registration, weak linking of FoundationModels,
  manual Import-from-iPhone checklist).

## 0.8.2 — Tests no longer touch your real settings

* Go tests on macOS used the real defaults domain `cz.strom.app` (and could
  reach Finder's preferences): they now always use temporary files.
* Finder favorites: a newer favorites file format (`.sfl4`+) is picked up
  when `.sfl3` is missing.

## 0.8.1 — Fixes from the first Mac build

* Native app: fixed the Swift compile error (`pendingPaths`) left over from
  0.7 — opening Strom with a folder makes it the start folder again.
* Tests that failed only on macOS: temp folders under `/var` → `/private/var`,
  the real Finder "new window" preference leaking into a test, the
  quarantine/FinderInfo test values macOS rejects, and a Quick Look test that
  didn't wait for macOS's first-run check of a new executable.
* `check-strom.sh` shows why each failing Go test failed.

## 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map

* **Undo History** (Edit › Undo History…, ⌥⌘Z): every undoable step with
  time, source (folder rule) and affected files; pick a step to undo it
  together with everything after it.
* **Workspaces**: File › Save Tabs as Workspace… (⌥⌘S) keeps the open tabs
  (both panes in dual mode) under a name; the new Workspaces section in the
  sidebar opens them again (replacing the tabs, or “Open in Addition”),
  updates, renames and deletes them.
* **Smart Folders**: saved searches in the sidebar (name/text, kinds, tags,
  modified within, minimum size, in a folder). “Save” next to search results
  keeps the search; Finder’s own saved searches are listed too (read-only).
* **Synchronize Folders** (Compare Folders › Synchronize…): mirror, update or
  two-way; a plan shows every copy and deletion with the reason, you pick the
  rows, and it runs as a background job. Deleted and replaced items go to the
  Trash; ⌘Z undoes the whole synchronization.
* **Disk Usage** (Tools): a treemap of a folder with the largest items in a
  list; click a folder to zoom in, ⌫ to zoom out; Reveal, Quick Look and Move
  to Trash from the map.
* **Metadata in Multi-Rename**: `[T]` date taken (`[TY] [TM] [TD] [Th] [Tm]
  [Ts]`), `[W]` `[H]` pixel size, `[Dur]` duration, `[Cam]` camera, `[Artist]
  [Title] [Album]`. **Folder rules** gain the conditions Date taken, Width,
  Height and Duration, the target tokens `{T} {TY} {TM} {TD}` and a “Photos →
  Pictures/{TY}/{TY}-{TM}” template.
* **Accessibility**: F6 / ⇧F6 move between address bar, sidebar, file list(s)
  and preview (⌃F6 in dual-pane mode, where F6 moves files); VoiceOver hears
  the folder name and item count after navigating and the number of search
  results; all dialogs are checked automatically for names, titles and focus.
* `check-strom.sh`: one command on the Mac that runs the Go tests, type-checks
  the Swift sources, builds the Xcode project and (with `--full`) builds,
  launches and checks the app; the report is copied to the clipboard.

Native app:

* **Shortcuts actions** (built with full Xcode): Open Folder in Strom, Get
  Selected Files in Strom, Get Current Folder in Strom, Move Files, Copy Files
  (Keep Both / Replace / Skip), Rename Files with Mask, Compress Files,
  Extract Archive, Add Tags, Remove Tags, Find Files, Move Files to Trash and
  Run Strom Action (choose any of Strom's actions). Changes go through Strom,
  so they can be undone there. Builds made with only the Command Line Tools
  keep working without these actions (the build says which kind it made).
* **Native Quick Look**: ⌘Y / File › Quick Look opens the macOS Quick Look
  panel; ↑/↓ move through the folder, Space or Esc closes it.
* Menu items for Undo History… (⌥⌘Z), Save Tabs as Workspace… (⌥⌘S), New
  Smart Folder…, Synchronize Folders… and Disk Usage…;
  `strom://workspace?name=…` opens a saved workspace.
* The native app needs macOS 13 when built with Xcode (macOS 12 with the
  Command Line Tools build).

## 0.7.0 — Automation

* **Folder rules** (Tools › Folder Rules…): when files appear in a folder,
  Strom can move, copy, rename, tag, extract, compress, run a shortcut or
  script, or move them to the Trash. Conditions on name, extension, kind,
  size, age, date added and tags; Test shows what would happen without
  changing anything; Run Now; a log; ⌘Z undoes a rule run. Starter templates
  for screenshots, downloaded archives, old downloads and PDF invoices.
  Rules run while Strom is running.
* **strom:// links** (native app): `strom://open?path=…`,
  `strom://reveal?path=…`, `strom://search?path=…&q=…[&contents=1]` — for
  Shortcuts ("Open URLs"), launcher apps, notes and scripts. Links can only
  open, reveal or search; they never run actions or change files.
* **Finder Service "Open in Strom"** (right-click › Services / Quick Actions).
* **Dock menu**: New Tab, Open Finder's Folder, pinned and recent folders.
* **Go › Open Finder's Folder** (⇧⌘F) opens the front Finder window's folder.
* **Global shortcut** (Settings › Advanced, off by default): ⌃⌥⌘S, ⌃⌥⌘F or
  ⌃⌥⌘O brings Strom forward from any app; with ⇧ it opens Finder's folder.
* **Actions**: ⌃⌥1…⌃⌥9 run the first nine actions; files a script or
  shortcut produces (or prints as paths) are selected afterwards; shortcuts
  get their output collected (`shortcuts run -o`).
* `POST /api/rename/mask`: the Multi-Rename mask engine on the server (preview
  and atomic apply with one undo step) for scripts and automation.

## 0.6.0 — macOS integration

* **Clipboard with other apps**: ⌘C/⌘X in Strom put real files on the system
  pasteboard (paste them in Finder, Mail, Word…); ⌘V in Strom pastes files
  copied in Finder or any other app.
* **Drag & drop with other apps**: drag files out of Strom into Finder, Mail
  or any app; drop files from other apps onto a folder, a row or the sidebar
  (copy; inside Strom move, ⌥ copies).
* **Live refresh**: folders shown in any pane or the tree update by
  themselves when files change outside Strom (FSEvents-style watching via
  kqueue with a polling fallback; inotify on Linux).
* **macOS integration**: Open With (app list with icons and "Other…"),
  Share (AirDrop, Mail, Messages…), Eject (⌘E) for removable and network
  volumes, Connect to Server… (⌘K, hands smb/afp/nfs/ftp URLs to macOS),
  iCloud Drive status (cloud-only / downloading) in the list.
* **Spotlight search**: name search in the current folder uses Spotlight
  (falls back to a folder walk); new Contents scope searches inside files.
* Fixed: a live refresh that overlapped a navigation could briefly show the
  previous folder's files.

## 0.5.0 — Native app

* **Native macOS app**: own window, menu bar (Strom, File, Edit, View, Go,
  Tools, Window, Help) and Dock icon. A small Swift/AppKit shell shows the UI
  in the system WebKit; no browser is opened. Built automatically by
  `build-mac.sh` on a Mac with Xcode or the Command Line Tools.
* Folders dropped on the Dock icon, "Open With › Strom" and `strom <path>`
  open in a new tab; ⌘W on the last tab closes the window; quitting stops the
  server (no leftover processes).
* Standard macOS shortcuts in the menus (⌘M minimizes; Multi-Rename moved to
  ⌥⌘R in the native app, Ctrl+M still works); text editing in fields uses the
  native Cut/Copy/Paste/Undo.
* `Strom.dmg` (drag to Applications) on macOS builds, signed and notarized
  when a Developer ID is configured.
* `scripts/mac-check.sh`: one-command acceptance check on a Mac (window, menu
  bar, lifecycle, quarantine, tags, Finder favorites, user defaults,
  thumbnails, Trash, signing) with a report in `dist/mac-check.txt`.
* The Chrome/Safari window remains as a fallback (`STROM_NATIVE=0`).

## 0.4.0 — Polish & robustness

* Long copy, move, Trash, extract and compress operations run as jobs with
  progress, pause and cancel; a conflict dialog offers replace / skip /
  keep both, "apply to all".
* Icon view with thumbnails (`/api/thumb`: Quick Look on macOS, built-in
  PNG/JPEG/GIF decoding elsewhere and inside archives; 200 MB cache) and
  Quick Look (⌘Y).
* Settings window (⌘,) with General, Sidebar, Advanced and Privacy & Security
  panes; changes apply immediately; stored in the user defaults domain
  `cz.strom.app`. Appearance follows the system.
* Keyboard help (F1), relative dates, English user interface.
* Security: quarantine is propagated to files extracted from downloaded
  archives; extended attributes are kept on copy/move; "Remove quarantine"
  needs confirmation and acts only on selected items; actions refuse scripts
  writable by others or not owned by you.
* Mac app hygiene: data in Application Support (0700), caches in
  `~/Library/Caches`, rotating log in `~/Library/Logs` (no tokens or file
  contents), privacy purpose strings and `PrivacyInfo.xcprivacy`, Developer
  ID signing with the hardened runtime and notarization in `build-mac.sh`,
  `SHA256SUMS`, build number, About information with licenses
  (`/api/system`), **Quit Strom** stops the app immediately (`/api/quit`).
* The CLI installs into `~/.local/bin` or `/opt/homebrew/bin` without sudo.

## 0.3.0 — "Commander"

* Archives as folders (zip/tar/tgz/tbz2 built in; 7z/rar/xz/iso via
  `bsdtar`), compress and extract.
* Undo for rename, move, copy, new folder/file, Trash; dual-pane mode with
  F5/F6/F7/F8; multi-rename tool; compare & synchronize folders; find
  duplicates; checksums; quick filter; branch view; folder sizes; copy-path
  variants; duplicate; new file from template.
* Actions (user scripts, built-in actions, Apple Shortcuts), command palette,
  `strom` command-line tool and live refresh via server-sent events.

## 0.2.0

* Preview pane (images, PDF, audio/video, text, folder info), tabs, pinned
  Quick access folders, virtual scrolling for large folders (20 000 items).
* Security headers, `/api/raw` with range support.

## 0.1.0

* First release: folder tree, breadcrumb address bar with sibling menus,
  details view with sorting, Windows-style selection and shortcuts, command
  bar and context menus, search, drag and drop, light/dark mode.
