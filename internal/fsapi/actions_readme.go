package fsapi

// Files created in a fresh actions folder by /api/actions/reveal-dir.

const actSampleName = "Resize images.sh"

const actSampleScript = `#!/bin/sh
# strom-name: Resize images (sample)
# strom-applies: files
# strom-ext: jpg,jpeg,png,heic
# strom-icon: image
#
# Sample Strom action: writes a copy "name-1600.ext" next to every selected
# image with the longer side at most 1600 px (sips ships with macOS).
# The selected files arrive as arguments; the current folder is the working
# directory and is also available as $STROM_DIR.
for f in "$@"; do
  sips -Z 1600 "$f" --out "${f%.*}-1600.${f##*.}" >/dev/null || exit 1
  echo "done: ${f##*/}"
done
`

const actReadme = "# Strom actions\n" +
	"\n" +
	"Every executable file in this folder (or any `*.sh`, `*.zsh`, `*.py` script)\n" +
	"appears in the **Actions** context menu and in the command palette (⌘⇧P).\n" +
	"The list is re-read every time the menu opens — no restart needed.\n" +
	"\n" +
	"## Header\n" +
	"\n" +
	"Configure an action with comments in the first 20 lines of the file:\n" +
	"\n" +
	"```sh\n" +
	"#!/bin/zsh\n" +
	"# strom-name: Resize images to 1600 px\n" +
	"# strom-applies: files          # files | folders | any | none\n" +
	"# strom-ext: jpg,jpeg,png,heic  # optional extension filter\n" +
	"# strom-icon: image             # optional\n" +
	"for f in \"$@\"; do sips -Z 1600 \"$f\" --out \"${f%.*}-1600.${f##*.}\"; done\n" +
	"```\n" +
	"\n" +
	"| Key | Meaning |\n" +
	"|---|---|\n" +
	"| `strom-name` | name in the menu (default: file name without extension) |\n" +
	"| `strom-applies` | `files` = files only, `folders` = folders only, `any` = anything selected, `none` = no selection (folder background) |\n" +
	"| `strom-ext` | offer the action only for these extensions (comma-separated) |\n" +
	"| `strom-icon` | icon name (e.g. `image`, `code`, `git`, `script`) |\n" +
	"\n" +
	"## How actions run\n" +
	"\n" +
	"* arguments = paths of the selected items,\n" +
	"* working directory = the current folder in Strom,\n" +
	"* environment variables `STROM_DIR` (current folder) and `STROM_SELECTION`\n" +
	"  (selected paths, one per line); when the paths add up to more than\n" +
	"  256 KiB, `STROM_SELECTION` is not set and `STROM_SELECTION_FILE` names a\n" +
	"  file with one path per line instead (removed when the action ends); the\n" +
	"  arguments always hold every path,\n" +
	"* `PATH` is extended with `/opt/homebrew/bin:/usr/local/bin`, so Homebrew\n" +
	"  tools work,\n" +
	"* time limit 120 s; output (stdout/stderr, max. 64 KiB each) is shown in a\n" +
	"  window, otherwise just a short notification. Output beyond that is\n" +
	"  discarded, and so is what a program the script starts in the background\n" +
	"  (`cmd &`) prints; once Strom quits, its next attempt to print fails,\n" +
	"  which stops most programs. Redirect its output (`cmd >log.txt 2>&1 &`)\n" +
	"  to keep it.\n" +
	"\n" +
	"Files without the executable bit run by extension (`.sh` → `/bin/sh`,\n" +
	"`.zsh` → `/bin/zsh`, `.py` → `python3`) or by their `#!` line.\n" +
	"Make your own script executable with `chmod +x file`.\n" +
	"\n" +
	"## Safety rules\n" +
	"\n" +
	"Strom only runs a script when **both the script and this folder are owned\n" +
	"by you and are not writable by group or others**. Otherwise the action is\n" +
	"listed with the reason and refused. To fix it:\n" +
	"\n" +
	"```sh\n" +
	"chmod go-w ~/Library/Application\\ Support/Strom/actions ~/Library/Application\\ Support/Strom/actions/*\n" +
	"```\n" +
	"\n" +
	"Symlinked scripts are checked at their target (file and folder).\n" +
	"Only put scripts here that you wrote or have read and trust.\n" +
	"\n" +
	"## Apple Shortcuts\n" +
	"\n" +
	"Strom also offers your shortcuts from the Shortcuts app (can be turned off\n" +
	"in Settings → Advanced). Shortcuts whose name starts with `Strom:` (e.g.\n" +
	"`Strom: Send by Mail`) are listed first and shown without the prefix. The\n" +
	"selected files are passed as input (`shortcuts run \"<name>\" -i <path> …`).\n" +
	"\n" +
	"The other way round — opening a folder in Strom from a shortcut: use the\n" +
	"*Run Shell Script* action with input passed \"as arguments\":\n" +
	"\n" +
	"```sh\n" +
	"/Applications/Strom.app/Contents/MacOS/strom-cli \"$1\"\n" +
	"```\n" +
	"\n" +
	"## Sample\n" +
	"\n" +
	"`" + actSampleName + "` is a ready-made sample action — edit or delete it.\n"
