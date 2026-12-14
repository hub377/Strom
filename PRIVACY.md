# Strom privacy statement

**Strom collects no data.** There is no analytics, no telemetry, no crash
reporting, no account and no advertising, and no update check unless you
allow it. What Strom stores stays on your Mac, in the places listed below.

## Network

Strom's window talks to Strom's own engine inside the same app at `127.0.0.1`
(your own computer). The engine does not accept connections from other
computers, asks for a random token that changes on every launch, and rejects
requests from web pages.

Strom connects to anything else only when you turn it on:

* a **model server** you set up (Ollama or a compatible server),
* a **cloud model** with your own key (Claude/Anthropic, OpenAI),
* an **agent** you connect (Claude Desktop or another MCP client),
* **update checks**, in the Strom you download from GitHub (see below).

### Updates

On its second launch, the Strom from the GitHub releases asks whether it may
check for updates automatically. Until you say yes it checks nothing by
itself; **Strom › Check for Updates…** checks once when you choose it. With
automatic checks on, Strom fetches one file once a day,
`https://github.com/hub377/Strom/releases/latest/download/appcast.xml`, and,
when there is a newer version, downloads it from the same releases page. The
request carries what any download carries (your IP address, and "Strom" and
its version as the user agent); no information about your Mac or your files
is sent, and nothing else is checked. Every update must carry the signature
of Strom's publisher and a valid Developer ID before it replaces Strom.

Automatic checks can be switched off in the update window or with
`defaults write cz.strom.app SUEnableAutomaticChecks -bool NO`. A Strom you
build yourself has no update check unless its build was given the update key,
and even then never checks by itself.

**Who can talk to the engine.** The window, the command line and agents have
separate credentials (docs/PLAN.md, AD-1). The window's token is given only to
the page that Strom opens itself, with a launch key that reaches nobody else; a
program that asks for the start page gets a page without it. The command line
and agents use the only credential stored on disk (`instance.json`, readable
only by you): it can show a file in Strom's window and ask what agents may see
(only the folders you share with agents), nothing else.

The Strom app sends the engine a fourth credential of its own through a private
pipe when it starts it; only that credential reaches the bridge through which
the app answers model and PDF-text requests. **Known limitation:** an app of
1.2.0 or older sends none, so for it the bridge also accepts the window's token
(only when the engine runs inside the app, and never once an app has sent its
own credential). Another program cannot get that token, but scripts in Strom's
own window could then reach the bridge.

Nothing else in Strom goes online. The Cloud section, the marks that show
where a file is stored, SharePoint links and mail, calendar and contact files
all work from what is already on your Mac: Strom signs in to no service and
asks no server.

## Strom Mind

Strom Mind builds an index so that you can find and group files by meaning.
**It reads no folder until you choose.** On the first start Strom asks which
folders it may read ("Choose the folders Strom reads"); until you tick some,
Strom Mind, Tree and Net read nothing, and Strom only shows what you open, as
Finder does. You can change the choice at any time (Settings › Intelligence ›
Index › Choose…, or the button the tree shows while nothing is chosen). A
folder you untick is no longer read and what was read from it is forgotten.
Folders an earlier version of Strom read by default (Documents, Desktop,
Downloads) are not treated as your choice: after the update nothing is read
until you choose. It works without any model and without the network.

**Groups never mix this Mac with a cloud.** A cluster Strom Mind makes holds
only files on this Mac, or only files of one cloud (iCloud Drive, a OneDrive,
SharePoint, Google Drive, Dropbox or Box folder), or only files of one
network share, and cloud and network clusters are marked as such. To tell
where a folder is, Strom looks at its path and at the list of cloud folders
in your Library; it opens no file and downloads nothing for it.

What it keeps, on this Mac only: names and locations of files, dates and
sizes, the text of documents (for search and chat), short summaries, the
names of customers, projects, people and topics found in them, and numeric
fingerprints of that text. Chat conversations are kept while chat history is
on (it is on by default; you can clear it or turn it off in the chat panel).
An answer still being written when you delete or clear its conversation,
forget or set to Off a folder it draws on, or delete Strom Mind's data is not
kept.

From mail, calendar, contact and transcript files (`.eml`, `.msg`, `.ics`,
`.vcf`, `.vtt`) in the folders it reads, Strom Mind also keeps the e-mail
addresses and names of senders, recipients, attendees and contacts, message
ids and subjects, and meeting times and places, as people, threads and
meetings in its index (Settings › Intelligence › Connections turns each kind
off; which kinds are off is kept in `mind/connections.json`). It connects to
no mail or calendar account. These files follow the privacy levels like any
other file: an Off folder is never read, and forgetting a folder or setting it
to Off removes the people, threads and meetings that came only from it.
Agents never get the addresses, attendee lists, places or message lists. An
agent sees a person, thread or meeting only when it may see at least one of
the mail, calendar, contact or transcript files it comes from, and then only
what those files say: a person by a name one of them gives (never by an
address; "Unnamed person" when none gives a name), a thread by the subject of
its newest mail the agent may see, a meeting by the title in a calendar or
transcript file it may see. These have ids that spell no name, subject or
address (made with a random key kept in `mind/agent-ids.key`, so they stay the
same across restarts), and an agent cannot look them up by a name. A file saved from a mail
is never linked to its sender or thread for an agent, and Strom gives agents
no "where from" of a file. When an agent asks a question and Strom's model
turns it into a search, the model is shown only names and folders the agent
may see, and the agent gets back only its own words and folders it may see.

Every folder has a privacy level; subfolders inherit it.

| Level | Strom Mind reads the content | Model on this Mac | Model server elsewhere, cloud model | Agents |
|---|---|---|---|---|
| Off | no | no | no | no |
| Local (default) | yes | yes | no | only with "Allow MCP clients for local-only folders" |
| Cloud | yes | yes | yes | yes |

* The level follows the real file. Another spelling of the path (upper and
  lower case, accents) or a link placed in a different folder does not
  change it. A file with more than one hard link (the same file under
  several names) gets at most the strictest level set for any folder on its
  drive, because its other names cannot be seen from one path: a hard link
  in a Cloud folder never sends a file of an Off or Local folder anywhere.
* A folder you rename or move on the same drive keeps its level, in Finder
  or in Strom, also after Strom restarts, for Strom Mind, models and agents
  alike: Strom remembers which folder it is, not only its name. Such a
  remembered level can only make the new place stricter, never more open
  (a renamed Cloud folder inside a Local folder is Local), and a level you
  set at the new place wins; the setting stays listed under the old name
  until you change or remove it there. A folder copied to another
  drive (a move between drives is a copy) is a new folder and gets the
  level of its new place.
* "On this Mac" means a model server at `localhost` / `127.0.0.1`, or Apple's
  on-device model. A model server on another computer is treated like a
  cloud model. So is one of Ollama's cloud models (a name ending in `-cloud`
  or `:cloud`, or a model Ollama lists as running on a remote host): it runs
  through the Ollama on your Mac, but Ollama sends the request on to its
  online service.
* Setting a folder to **Off** deletes at once what Strom Mind derived from
  its files: text, summaries, names, fingerprints, chat passages and copies
  in context packs, proposals about them, what it learned from your
  decisions about them (rejected suggestions, "never for this folder") and
  from your visits there, and their names and locations.
  Names of customers, projects, people and topics found only in those files
  go too, even when you confirmed or pinned them; only names you typed in
  yourself stay (and names accepted from a suggestion long ago, when Strom
  can no longer tell where they came from), and a name with no file behind
  it is never sent to a model.
  In chat conversations, the first answer that drew on those files goes with
  everything after it (a conversation that began with them is deleted).
  Copies of Strom Mind's index set aside earlier (an older format, a
  damaged file) are deleted too. If Strom Mind was not running, or was
  stopped before it finished, it completes this when it next starts.
  This holds whichever spelling or link you used to choose the folder. A
  folder inside it that keeps its own level (Local or Cloud) is not Off and
  keeps everything. Strom Mind then knows nothing about the Off files; the
  file manager still lists them like any others. A folder that is allowed
  again is scanned again.
* **Forget this folder** (Settings › Intelligence › Index › Forget…, or
  "Forget in Strom Mind…" in the context menu of a folder) deletes at once
  everything Strom Mind keeps about the files inside that folder: their names
  and locations, text, summaries, passages, fingerprints, links, entities
  found only there, proposals about them, what it learned from your
  decisions about them, their lines in the change log, copies in context
  packs, what the tree learned about them, chat
  conversations that cited them, and their paths in the model request log
  (the entries stay, without the paths). Strom then stops reading the folder;
  a folder inside one Strom reads goes on the ignore list ("Forgotten
  folders", with Read Again). Your files are not touched.
* **Delete Strom Mind data** (Settings › Intelligence › Index › Delete Strom
  Mind Data…) deletes everything Strom Mind keeps in its folder (listed in
  the table below) and what the tree learned, and starts Strom Mind again,
  empty. It keeps your privacy levels, model settings and API keys, this
  month's cloud token count and the gardener's schedule; the folder choice
  is reset, so Strom reads no folder until you choose again. The connection
  settings, the key behind agents' ids and the record of the 1.3.0 update
  (`upgrade.json`) are deleted with the rest. Your files are not touched.
* A watched folder on a drive that is unplugged, or a network share that is
  not connected, is kept as it was until the drive is back; what Strom Mind
  knows about it is forgotten only when the folder itself is removed.
* SharePoint links (Open SharePoint Link, Copy SharePoint Link) are worked
  out on your Mac from OneDrive's own settings files and folder names, read
  only. Strom does not sign in to SharePoint and sends nothing; agents (MCP)
  cannot ask for these addresses.
* Files that exist only in the cloud (iCloud or OneDrive placeholders) are
  not downloaded by Strom Mind, thumbnails, Duplicates, Compare, checksums or
  preview. They are read when you open or download them yourself.
* **Organising** (Collect into Folder, Tidy Folder, topics as Finder tags,
  Smart Folders from meaning) only uses what Strom Mind already knows and
  the files' names, sizes and dates; planning opens no file and downloads
  nothing. Tags that Tidy Folder writes and Finder does not list yet are kept
  in Strom's own list (`organize-tags.json`, tag names and colours only), so
  the sidebar shows them; undoing the tagging removes them again. A folder set
  to Off gets no topic tags.
* Strom shows where every item's data lives: no mark for items only on this
  Mac, a cloud outline for items synced with a cloud service, a cloud with an
  arrow for items that are online only, a network drive for items on a
  network share (Get Info says the same in words). To tell, Strom only looks
  at the item's path, the flags of the listing it already made and the
  volume's mount flags; it never opens or downloads anything for it, and
  nothing about it leaves your Mac.
* With a cloud model, or a model server on another computer, Strom may send
  file names, paths and up to 20 KB of text per file from *Cloud* folders,
  and nothing from other folders. Earlier chat answers that came from
  *Local* folders are not sent along; whether an earlier answer may go is
  decided by the level its folders have now, not when it was given.
* Every model request (time, provider, model, task, folders, size, and
  whether it left this Mac) is recorded on your Mac in Settings ›
  Intelligence › Log.
* API keys are stored in the macOS Keychain (service `cz.strom.ai`). A key
  is never put on a command line, so it does not show up in the process
  list, not even while it is saved. The tools Strom runs get a minimal
  environment, so nothing Strom was started with is passed on to them.

## Tree

View > Tree (⌥⌘T) or the Tree button shows up to 1,500 of the most recently changed files of the folders
you chose for Strom to read, as a tree or a net (none chosen: no tree, and a button to choose). It needs no model and no network, and nothing set to Off is
ever read for it: not a chosen folder that is Off or lies inside an Off folder, not the files directly in it, and
not a file set to Off by itself. Branches are folders, Finder tags or kinds of file; nothing is worked out from what is inside
the files. The tree does not change files: it opens them and shows them in Folders.

What the tree learns from use is kept in Strom's data folder as tree-learned.json, readable only by you:
which files you opened there, how often and when (the last 30 times per file), favorites, files opened
together, links you marked as wrong, files whose history you asked to forget, and the place of each branch
on the picture. "Forget what I did here" deletes all of it except the places of the branches, which say
nothing about what you did. "Forget this folder" deletes what it learned about the files of that folder, and
"Delete Strom Mind data" deletes the whole file. Setting a folder to Off deletes at once what it learned about
the files of that folder, and nothing about files that are Off is kept or shown again. That includes the
note that you asked it to forget a file's history: if the folder is set back from Off later, the tree shows
that file's last-used date (which comes from Spotlight) again. The places of the branches stay, named after
the folder, tag or kind they stand for, also for a folder that is Off; they name no file. While the privacy
settings can't be read, the tree shows nothing and keeps what it learned as it is. Nothing of this leaves the Mac.

## Experimental features: not in a normal build

Language models, chat, the gardener, agents (MCP) and the Pilot (steering the tree with your hands in front
of the camera) are experimental and are left out of a normal build:

* No language model is ever used: no Ollama is started, nothing is sent to Apple's on-device model, to a
  model server or to a cloud service, and no API key is read. Strom Mind works with its built-in engine.
* Chat, the gardener, model settings and context packs are not shown; their routes answer 404.
* Agents cannot connect: `strom --mcp` refuses to start and the engine refuses agents' requests.
* The window contains no camera code and Strom does not ask macOS for the camera.

They exist only in a build made on purpose with STROM_EXPERIMENTAL=1. The releases on GitHub (the DMG, the
in-app updates and the Homebrew cask) are always normal builds: the release script refuses to build one with
STROM_EXPERIMENTAL set, and refuses to publish an app that asks for the camera or whose engine runs for agents.
Strom has no voice control in any build: it never uses the microphone or Speech Recognition.

## Diagnostics: Health report and export

Help > Export Diagnostics writes one zip file into your Downloads folder: the version and system, Strom's
log files and the messages the window showed since it was opened. Tokens are removed and your home folder
is written as ~. File and folder names can appear in it; file contents, settings, keys and Strom Mind's
index never do. Strom does not send the file anywhere: it stays on this Mac until you hand it to someone.

Settings › Health shows the same kind of state in the window, and **Copy Diagnostics** / **Save Diagnostics…**
give a shorter report meant for an issue: versions, counts, sizes, states and times, and nothing else. It holds no
file or folder names, no paths, no volume, rule, pin, workspace or Smart Folder names, no settings values, tokens or
keys; a folder named in an error message is replaced by a code made for that one report (`path#3fa2c1d0`). The pane
lists exactly what the report holds. Saved, it goes to your Downloads folder as `Strom-health-….txt`. Opening the
pane starts nothing and sends nothing.

## Agents (MCP)

An agent you connect gets 15 tools. It reads only files in folders it may
see (the table above), never hidden files or folders (names that start with
a dot), and it gets no counts, names or settings from other folders. Its
search and chat answers are built without them: no "files skipped" counts,
and no hint that a file it may not see matched.

Agents reach only their own short list of routes. Everything else is closed
to them, including everything new in 1.3.0 beyond search: Collect, Tidy
Folder, topic tags and Smart Folders, Strom Health and its report,
configuration export and import, SharePoint addresses, connection settings,
search by meaning's own page and Find Similar (an agent searches by meaning
through its own tools, inside the folders it may see).

An agent cannot change, move or delete anything. It can queue a proposal,
which you accept or reject in Strom, and it can ask Strom to show a file.
Strom writes the title of such a proposal itself, shows which agent sent it,
and refuses agent proposals that would trash or merge. The proposals an agent
can list name clusters the way its other answers do, and leave out the details
and evidence that the gardener, a model or you wrote. Proposals of a new file
name or a new entity written by the gardener, a model or you are not listed to
agents at all, and suggestions that Strom made from files an agent may not see
are listed only when the files it can see support them, with evidence and
confidence from those files alone. An agent finds an entity only by the name
it sees; a renamed entity has an id made from its new name, so nothing Strom
tells an agent spells the old one, and what an agent wrote itself (a
proposal's text, a pack's name) comes back to it exactly as written. A context
pack made
by an agent is a list of references; no copies are written. The chat tool
answers only with "Agents may use Strom's model" turned on in Settings ›
Intelligence › Agents.

An agent sees clusters kept apart in the same way, and whether a cluster is
in a cloud or on a network share. It is told which cloud ("OneDrive –
ExampleOrg"; such a name can hold an account) only when the cloud's own
folder is among the folders it may see; with only a folder inside it in
scope it learns "in a cloud" and no more than the paths it already sees.

The agent itself may be a cloud service: what it reads from the folders you
allowed leaves your Mac with it.

## What can leave this Mac, and when Strom asks

Strom has no upload code and no SharePoint, OneDrive, iCloud, Google Drive, Dropbox or Box client. Connecting a
cloud service on this Mac never makes Strom copy anything into it. Data can still leave this Mac in one way: when
something is written into a folder that such a service syncs, or onto a network share. That service, not Strom,
then uploads it. So Strom asks before it writes anything there that is not in that service already.

The question names the service and the number of items ("3 items will leave this Mac: “Reports” is synced with
OneDrive – ExampleOrg"), the default button is Cancel, and nothing is written, staged or queued before you answer.
**Don't ask again for this folder** allows that folder and the folders inside it; the list is in Settings ›
Privacy & Security with **Ask Again** for each, is stored only on this Mac
(`leave-allowed.json` in the data folder) and is not part of a configuration export. Strom does not ask when
nothing leaves: a move or copy inside one service, from a synced folder to this Mac, onto another local disk,
renaming, pinning, the Trash, removing a tag, or linking a file to a topic. Agents (MCP) can never answer the
question: a write of theirs into a synced folder or share is refused unless you allowed that folder.

**Tidy Folder is off for cloud folders.** A folder that a cloud service syncs, or that is on a network share, is
usually shared, and its order belongs to everyone who uses it. Strom therefore does not offer Tidy Folder there
(the menu entry is disabled and says why, and the engine refuses it), and Strom Mind proposes no renaming and no
filing there. Settings › Privacy & Security › **Allow Tidy in cloud folders** switches it on; it is off by default,
stays on this Mac (it is not part of a configuration export, so an import can't switch it on) and can't be
changed by an agent. With it on, Strom still asks before tags or new folder names go with a synced folder.

| What | Could it leave this Mac? | What Strom does |
|---|---|---|
| Copy, move, paste, drag and drop (lists, sidebar, path bar, tabs, other pane, from Finder) | Yes, when the destination is synced or on a share and the items are not in that service | Asks before the job starts |
| Collect into Folder (copies, move, aliases) | Yes, same rule; an alias carries the path of its original | The preview says so; asks before it starts |
| Extract, Compress into another folder | Yes, same rule | Asks |
| Compare and Sync folders | Yes, for the side that is synced or on a share | Asks, per direction |
| Tidy Folder in a folder that is synced or on a share (every mode) | Yes: see the next two rows | Off by default: not offered and refused, until you switch on **Allow Tidy in cloud folders** |
| Tidy Folder into folders (with that setting on) | The files only move inside the folder they are in, but the names of the new folders go with it, and they can come from topics, people and projects | The preview says "This folder is synced with …: the new folder names go with it"; asks. A folder that exists already is no new name |
| Tidy Folder with tags (with that setting on), Write Topic as Finder Tag | Yes, when the files are synced: tags travel with a file, and tag names can tell topics, people and projects | The preview says how many files are synced; asks (once for tags and folder names together) |
| Tags you set yourself (**Tags** in the context menu, for one item or a selection) | Yes, on synced files: the tag name goes with the file | Asks when a synced file gets a tag it does not carry yet, or another colour, and names how many of the selected files are synced. Files on this Mac, and files that carry exactly that tag already, don't count. Removing a tag sends nothing new and is not asked |
| Folder rules: tag | Yes, when the files the rule tags are synced, and it runs without you | Asked once when the rule is saved or turned on (the folder is then allowed); otherwise the rule tags nothing there and says why in Test and in the rule log. Untag is not asked |
| Collect into a new folder named after a topic, a person or a project, inside a synced folder | The folder's name, even when the files are in that service already | The preview says so; asks. A name you typed yourself is not asked |
| Accepting a rename proposal for a file in a synced folder | The proposed name | Asks. By default Strom Mind makes no such proposal for cloud folders |
| Folder rules: move, copy, extract to, compress to | Yes, and they run without you | Asked once when the rule is saved or turned on; a rule whose destination you have not allowed does nothing and says why in Test and in the rule log |
| Folder rule "Propose a place" with auto-file, and accepting a filing proposal | Yes, when the proposed folder is synced | Auto-file leaves the proposal in the inbox; accepting it asks |
| Shortcuts actions and Finder Services that copy, move, compress or extract, and the Shortcuts action Add Tags | Yes, same rule; nobody can be asked there | Refused with the explanation unless you allowed the folder |
| Agents (MCP): proposals to file, context packs | Yes | Refused unless you allowed the folder; an agent can't confirm |
| Context packs (experimental build) | Yes, when the pack folder is synced (iCloud Desktop & Documents, a OneDrive folder backup): CONTEXT.md holds summaries and snippets, "copies" the files, also from *Local* folders | The dialog says so; asks, and offers to keep packs in Strom's own folder (`packs` in the data folder) |
| Diagnostics export, Health report, configuration export (with privacy levels: the names of your private folders) | Yes, when Downloads is synced | Asks, and offers a folder of Strom's own (Logs, `exports`) |
| New folder, new empty file, rename, a folder rule's rename, Trash, Undo | Only a name you typed, in a folder you are in; Undo puts things back where they were | Not asked |
| While a copy runs: the hidden temporary item `.strom-tmp-…` next to the destination | Yes, in a synced folder a provider may start uploading the partial item; it is renamed into place when complete and removed when cancelled | Created only where the content is going anyway: after you agreed, or inside the same service |
| Thumbnails, Quick Look and open-from-archive copies | No: the system's temporary folder and Strom's caches | — |
| Strom's index, settings, rules, logs, undo journal | No: `~/Library/Application Support/Strom`, Caches and Logs, which no service syncs | — |
| iPhone Inbox (rule template) | The folder "Strom Inbox" is in iCloud Drive by design, so that the iPhone can save into it; items are filed from it to where they belong | Filing into a synced folder asks like any other |
| Custom actions and scripts, Shortcuts, other apps you open a file with | Whatever they do | Outside Strom's control |

## Your files

Strom reads and changes files only when you ask it to (browsing, copying,
renaming, moving to the Trash, previews, thumbnails, actions, rules you set
up, collecting, tidying and tagging), and when Strom Mind reads watched
folders as described above. File
contents leave your Mac only in the two cases named above: a cloud model or
remote model server for *Cloud* folders, and an agent you connected. File
contents are never written to logs.

macOS asks for your permission before Strom can open protected folders
(Desktop, Documents, Downloads, removable and network volumes) and before it
may ask Finder to move items to the Trash. You can change these choices any
time in System Settings › Privacy & Security.

## What Strom stores, and where

| What | Location on macOS |
|---|---|
| Settings, including the update settings (`SU…` keys: automatic checks, last check) and the recent Connect to Server addresses (without passwords) | user defaults domain `cz.strom.app` (`~/Library/Preferences/cz.strom.app.plist`) |
| A downloaded update until it is installed | `~/Library/Caches/cz.strom.app/org.sparkle-project.Sparkle/` |
| Pinned folders, your actions, folder rules and the names of the items each rule has handled, workspaces, smart folders, the undo journal, the tags Tidy Folder added that Finder does not list (`organize-tags.json`), the running instance's port and command-line credential (`instance.json`, removed on quit) | `~/Library/Application Support/Strom/` (readable only by you) |
| Strom Mind: the index described above (including people, threads and meetings), privacy levels, watched folders, proposals, chat conversations, context packs, the model request log, model settings, which connection kinds are off (`connections.json`), the random key behind agents' ids (`agent-ids.key`), and whether the one-time work after the 1.3.0 update is done (`upgrade.json`) | `~/Library/Application Support/Strom/mind/` |
| While a Multi-Rename runs, the old and new names of its items and their file IDs, so that Strom can give them their old names back if it stops in the middle (removed when the rename ends; if a disk was not connected, once Strom has given the names back) | `~/Library/Application Support/Strom/rename-journal/` |
| Your configuration as it was before each import of a configuration file (rules, pins, workspaces, smart folders, settings and privacy levels with their folder paths; the newest 10, so that Undo can put it back) | `~/Library/Application Support/Strom/config-backups/` (readable only by you) |
| Only when you choose Export… or Save Diagnostics…: the exported configuration (`Strom-config-….json`) or the health report (`Strom-health-….txt`, no file names or paths in it) | your Downloads folder |
| API keys of cloud providers | macOS Keychain, service `cz.strom.ai` |
| Thumbnail cache (at most 200 MB, macOS may purge it) | `~/Library/Caches/cz.strom.app/` |
| A copy of a file inside an archive that you open in an app or show in Quick Look (removed when the Quick Look window closes or Strom quits; after a crash, at the next start once it is a day old) | the system's temporary folder (`$TMPDIR/strom-open-*`, `$TMPDIR/strom-ql-*`) |
| Log (at most 3 files of 1 MB: operations and errors with file paths, never file contents or tokens) | `~/Library/Logs/Strom/` |
| The paths of copies, moves, archives and extractions still being written (`staging.jsonl`, so that the next start can clean up after a crash: it exists while one runs, after a crash until the next start, and for one on a disk that is not connected until that disk is back, at most 30 days) | `~/Library/Application Support/Strom/` (readable only by you) |
| Window preferences (sidebar state, column widths) | the app's web view storage: `~/Library/WebKit/cz.strom.app/`, `~/Library/HTTPStorages/cz.strom.app/` |
| Only if you used "Connect Claude Desktop": one `strom` entry | `~/Library/Application Support/Claude/claude_desktop_config.json` |

These folders are part of your Time Machine backups like any other data, with one exception: Strom Mind's
index is excluded from Time Machine (the graph, vectors, passages and their text, the change log, learned working
folders, chat conversations and the model request log in `mind/`), because it holds what Strom read from your
files and can be rebuilt from them. Strom marks these items the way `tmutil addexclusion` does. Strom Mind's
settings in the same folder (privacy levels, the folder choice, model settings, connection settings, the agent-id
key and the update record) stay in the backup.

Next to some of these files Strom keeps its own safety copies, in the same
folders and readable only by you: `<name>.bak`, the version before the last
change (pinned folders, rules and their record of handled items, settings
files, privacy levels, watched folders, model settings), and
`<name>.corrupt-<date>`, a damaged file Strom moved aside (at most three per
file). Strom Mind's learning file and your API key file keep
no `.bak`, so nothing learned from a folder outlives setting it to Off. Only
one copy of Strom works on these folders at a time (`strom.lock`; the file
holds the process number of the copy that has it).

If your privacy levels (`mind/privacy.json`) can't be read and no usable
safety copy exists, Strom does not guess: Strom Mind stays paused, no model is
asked anything and agents see nothing until you restore the file or choose
**Start Over…** in the notice Strom shows (every folder then returns to the
default level, Local). This holds across restarts: quitting or updating Strom
does not count as starting over, and neither does **Delete Strom Mind data**,
which keeps the privacy file's safety copies.

On Linux the same data lives in `~/.config/Strom/`, `~/.cache/strom/` and
`~/.local/state/strom/`.

The bundle's `PrivacyInfo.xcprivacy` declares the same: no tracking, no
collected data; file timestamps, user defaults and disk space are only used
to show and manage your files, and the time since the Mac started only to
measure time inside the app.

## Deleting everything

Quit Strom, then:

```bash
defaults delete cz.strom.app
rm -rf ~/Library/"Application Support"/Strom ~/Library/Caches/cz.strom.app ~/Library/Logs/Strom ~/Library/WebKit/cz.strom.app ~/Library/HTTPStorages/cz.strom.app
while security delete-generic-password -s cz.strom.ai >/dev/null 2>&1; do :; done   # API keys
rm -f ~/.local/bin/strom /opt/homebrew/bin/strom   # if you installed the CLI
```

and move `Strom.app` to the Trash. (To delete only what Strom Mind stored, without quitting, use Settings ›
Intelligence › Index › Delete Strom Mind Data….) If you connected Claude Desktop, remove the
`strom` entry from its configuration file named above. **Settings › Privacy &
Security › Reset all settings** removes only the settings.
