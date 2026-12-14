# Mac test checklist (1.3.0 shell work)

The Swift changes of 1.3.0 were written without a Mac or a Swift compiler, so they need one pass by hand. (The
shell before them, with the 1.2.0 Trust changes, built with `swiftc` on the owner's Mac on 2026-12-07; these
additions have not been compiled yet.) Build
first, then try each item in the app window. `bash check-strom.sh --full` prints sections 1–3 of this list at the end
of its report.

```sh
bash check-strom.sh                      # swiftc type-check (macOS 12 and 13 targets), Xcode project contents
STROM_XCODEBUILD=0 bash scripts/build-mac.sh   # the swiftc build (Homebrew path)
bash scripts/build-mac.sh                # the xcodebuild build, when full Xcode is installed
open dist/Strom.app
```

If the compile fails, the error names the file. What each changed file does:

| File | What changed |
|---|---|
| `macos/Sources/EditMenu.swift` (new) | Edit items reach native text fields; menu validation from the page (`PageMenuState`) |
| `macos/Sources/FullDiskAccess.swift` (new) | the Full Disk Access sheet (steps, Open System Settings, Reveal Strom in Finder) |
| `macos/Sources/Trackpad.swift` (new) | event phase names and the haptics (`NSHapticFeedbackManager`) |
| `macos/Sources/Power.swift` (new) | AD-7 service "power": Low Power Mode and thermal state sent to the engine |
| `macos/Sources/StromWebView.swift` | `smartMagnify`/`quickLook`/`swipe`/`magnify`/`rotate` overrides, `spaceCamActive`, `spaceCamPinch` |
| `macos/Sources/AppDelegate.swift` | `pageMenuState`, `menuCommand` routing, `validateMenuItem`, bridge commands `spacecam`, `haptic`, `fda-help`, `caps` in the handshake, `PowerBridge.shared.start()` |
| `macos/Sources/MainMenu.swift` | every menu gets the app as delegate; Help › Full Disk Access… |
| `macos/Sources/Mind.swift` | `menuWillOpen` also reads the page's menu state |
| `macos/Strom.xcodeproj/project.pbxproj` | the four new files in the Sources phase |

## 1. Menus and the Edit menu

1. Open Strom, select a file, open the Edit menu: Copy, Cut and Move to Trash (File menu) are enabled. Click an empty
   part of the list so nothing is selected and open the menus again: Copy, Cut, Duplicate, Rename, Move to Trash,
   Quick Look and Compress to ZIP are dimmed.
2. Undo: dimmed after launch (nothing to undo); after renaming a file it is enabled and undoes the rename.
3. Redo: dimmed in the file list; enabled while typing in a text field that has something to redo.
4. In a read-only folder (`/System`): New Folder, Paste, Cut and Move to Trash are dimmed.
5. Close Tab with one tab open stays enabled and closes the window (as before).
6. Shortcuts still work when the menu says the command is dimmed a moment too late: select a file and press ⌘C at once,
   then ⌘V in another folder; the file is copied.
7. Text fields of the page: type in the search box, select the text, ⌘C, ⌘X, ⌘V, ⌘A, ⌘Z work on the text (not on
   files); the same through the Edit menu with the mouse. Same in the Tree's "Type to narrow" box (View › Tree).
8. Native text fields: File › Open With › Other… (or any open panel): type in its search field, select, ⌘C, ⌘V, ⌘A,
   ⌘Z work there and no file is copied or pasted in Strom. Same with the mouse through the Edit menu. With the field
   empty, Edit › Copy is dimmed.
9. While the page is still loading (the first second after launch), ⌘C in a native field still works.

## 2. Trackpad in the Tree

Needs a Force Touch trackpad (every MacBook since 2015, Magic Trackpad 2). View › Tree (⌥⌘T).

1. Smart zoom (double tap with two fingers, System Settings › Trackpad › Scroll & Zoom › Smart zoom on): over a leaf it
   opens that file's card, over empty space it zooms in there. Outside the tree (file list, preview) it does what it
   did before (nothing, or WebKit's own).
2. Force click (press firmly) on a leaf: the leaf is held (selected). Outside the tree a force click on a word still
   looks it up (dictionary popover). If force click does nothing in the tree, WebKit's own immediate action took it:
   note it, it is a known risk of the bridge.
3. Swipe: with System Settings › Trackpad › More Gestures › Swipe between pages set to "three fingers" (or "two or
   three"), a sideways three-finger swipe in the tree turns Tree ↔ Net, with one haptic step. With "two fingers" only,
   AppKit sends no swipe (two-finger moves turn the tree as before).
4. Haptics: click a branch label (the tree settles on it): one light tick. Prune a branch: one firmer step. With
   System Settings › Trackpad › Force Click and haptic feedback off, nothing is felt and nothing else changes.
5. Pinch and twist must feel exactly as before (they still come from WebKit's gesture events). The gestures readout
   (the gestures button in the tree's toolbar) shows "Pinch from: Safari gesture"; after a smart zoom its "Now" line
   says "smart zoom", after a force click "force click".
6. Close the tree (Esc) and pinch, force click and smart zoom in the file list: unchanged behaviour.
7. Reload the window (WebKit's Reload in the context menu of empty space, or quit and reopen): the tree is closed and
   the gestures belong to WebKit again.

## 3. Full Disk Access

1. Help › Full Disk Access… opens a sheet over the window with three steps and three buttons.
2. Open System Settings: System Settings opens on Privacy & Security › Full Disk Access (macOS 13–15). On a macOS where
   the link lands on another page, the steps in the sheet are enough to find it.
3. Reveal Strom in Finder: a Finder window opens with Strom.app selected; drag it into the Full Disk Access list.
4. Settings › Security: with Full Disk Access not yet allowed there is a "Show Steps…" button next to "Open System
   Settings"; it opens the same sheet. With access allowed the button is gone.
5. On macOS 12 the sheet says System Preferences › Security & Privacy › Privacy › Full Disk Access.

## 4. Power service (AD-7)

1. `bash scripts/mac-check.sh` reports "the app announced its native service "power"".
2. Turn Low Power Mode on (System Settings › Battery) while Strom Mind indexes: within a few seconds the engine's
   overview has `"lowPower": true` under `power` (in the Safari Web Inspector of the window, `defaults write
   cz.strom.app WebInspector -bool YES`, run `strom.api('GET', '/api/mind/models')`), and indexing slows to new files
   only. Turn it off: back to normal within a minute.
3. The engine log (`~/Library/Logs/Strom/strom.log`) has "shell handshake accepted … (native services: power)".

## 5. Hardened runtime and signatures (not changed in the build script; try by hand)

PLAN AD-8 wants the hardened runtime on every build, no entitlements on the Go binary and verification gates after
signing. These were not put into `scripts/build-mac.sh`, because an ad-hoc signature with the hardened runtime may
refuse to load Sparkle and the engine's Apple Events to Finder may need the entitlement; both can only be seen on a
Mac. Try them on a copy of the built app:

```sh
cp -R dist/Strom.app /tmp/StromHR.app && cd /tmp/StromHR.app/..
printf '%s\n' '<?xml version="1.0" encoding="UTF-8"?>' \
  '<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">' \
  '<plist version="1.0"><dict><key>com.apple.security.automation.apple-events</key><true/></dict></plist>' > /tmp/strom.ent
# Sparkle first (when the build has it), inside-out
for c in XPCServices/Downloader.xpc XPCServices/Installer.xpc Autoupdate Updater.app; do
  f="StromHR.app/Contents/Frameworks/Sparkle.framework/Versions/B/$c"; [ -e "$f" ] && codesign --force -s - --options runtime --preserve-metadata=entitlements "$f"
done
[ -d StromHR.app/Contents/Frameworks/Sparkle.framework ] && codesign --force -s - --options runtime StromHR.app/Contents/Frameworks/Sparkle.framework
codesign --force -s - --options runtime StromHR.app/Contents/MacOS/strom-server          # no entitlements on the engine
codesign --force -s - --options runtime --entitlements /tmp/strom.ent StromHR.app
codesign --verify --strict --deep --verbose=2 StromHR.app
codesign -d --entitlements - StromHR.app/Contents/MacOS/strom-server                     # expect: none
open StromHR.app
```

Then check: the window opens; Move to Trash works and Finder's Put Back is offered for the item; Go › Open Finder's
Folder works; Strom › Check for Updates… opens Sparkle (when built with updates). If all of that works, the build
script can switch to `--options runtime` for ad-hoc builds and stop giving the engine the shell's entitlements
(PLAN 1.2.0, WP A). Report what failed, with the line of `log stream --predicate 'subsystem == "com.apple.securityd"'`
or the crash report, if anything.

## 6. Tidy Folder with tags on cloud-only files (DESIGN §22.5)

Writing a Finder tag is an extended attribute; whether a file provider downloads a dataless file for it, or refuses
it, can only be seen on a Mac. Try it in iCloud Drive and in one other provider (OneDrive or Dropbox), each with a
folder of at least six loose files of two kinds, most of them set to "Remove Download" (cloud-only).

1. Before: `ls -lO` in the folder shows `dataless` for the cloud-only files; note the free disk space.
2. Tidy Folder… › Organise with **Tags**: the preview lists the cloud-only files with the cloud badge (it reads "iCloud" for every provider) and gives
   them kind and year tags (and topic tags only if Strom Mind knew the files already). Planning downloads nothing:
   `ls -lO` still shows `dataless`.
3. **Tag N Files**: the job finishes without errors (no "Operation not permitted", EPERM, in the toast or in the
   jobs panel). Afterwards the files are still `dataless`, the provider shows no download, and the free space is
   unchanged. `mdls -name kMDItemUserTags <file>` (or Get Info in Finder) shows the new tags.
4. The new tags appear in Strom's sidebar Tags section at once and, after Finder has seen the files, in Finder's
   sidebar; clicking one in Strom lists exactly the tagged files.
5. ⌘Z in Strom: one step removes exactly the tags the job added; a tag set on one of the files in Finder before the
   undo stays, and so does any tag a file had before. The files stay `dataless`. Strom's sidebar no longer lists the
   new tags.
6. Repeat with **Folders and Tags** in the second provider: the files move into the new folders without downloading
   (moving inside one provider is a rename), carry their tags, and one ⌘Z moves them back and removes the tags.

## 7. Appearance (DESIGN §11.3)

Written without a Mac: `macos/Sources/NativeLook.swift` gained three keys in `stateJSON` (`differentiateWithoutColor`,
`reduceMotion`, `scheme`), and the page now leaves the scroll bars to WebKit. Check each item in the Mac look and
once in Classic (Settings › General › Look), with the Tree open for the colour items.

1. **Accent colour, live.** System Settings › Appearance › Accent colour: choose Purple, then Graphite, then Yellow,
   then Multicolour, each time coming back to Strom. Selected rows, the highlighted menu item, the default button of
   a dialog, switches in Settings, focus rings, the sidebar symbols and the Tree's selection change at once (no
   restart). With Yellow the fills are a dark gold with white text (deliberately darker than Finder's).
2. **Highlight colour.** Set it to something other than the accent (for example Green with a Blue accent): text
   selected in the address field, the search field and a rename field has that colour.
3. **Light / Dark / Auto** with Strom's Appearance on System: the whole window, the Tree and open dialogs switch
   live. Then Strom's Appearance on Dark while the Mac is Light: relaunch — the window and the Tree open dark, with
   no light flash.
4. **What WebKit resolves.** In the Web Inspector console (or `defaults write cz.strom.app WebKitDeveloperExtras -bool
   true`, then right-click › Inspect Element): `StromSystem.probe()`. Note `AccentColor`, `Highlight`,
   `-apple-system-control-accent` and `-apple-system-selected-content-background` next to `tokens["--sys-vivid-l"]`
   / `["--sys-fill-l"]`. If they agree for every accent colour, the table in `system.js` (`ACCENTS`) is right; if
   not, report the values.
5. **Inactive window.** Click another app: the selected rows turn grey, the sidebar symbols lose their colour, a
   dialog's default button is grey. Click Strom: the colour is back. Same with the Tree open (focus inside the
   frame must not count as inactive).
6. **Reduce transparency** (Accessibility › Display): menus, dialogs, toasts and the toolbar capsules are solid, the
   sidebar is solid; switching it off brings the glass back without a restart.
7. **Increase contrast**: text is black (white in Dark), grey text is still readable in Dark, buttons, fields and
   menus have a visible edge, selections are darker.
8. **Differentiate without colour**: the switches in Settings show I (on) and O (off).
9. **Scroll bars.** Show scroll bars › Always: the file list, the sidebar, the preview text and long tables in
   tools show the Mac's scroll bar with a track; When scrolling: overlay bars that appear while scrolling. Check
   that the sidebar's bar is not cut by the rounded corner of the glass panel, that the list's columns still line
   up with the header in both settings, and that "Click in the scroll bar to" does what it says.
10. **Reduce motion**: dialogs and menus appear without animation; the Tree does not animate.
