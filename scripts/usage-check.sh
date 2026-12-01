#!/bin/bash
# usage-check.sh [--names] [folder ...]
# How much does macOS already know about the use of your files? Counts, under the given folders, the files that carry
# a use count, use dates, Finder tags and authors (Spotlight metadata). Strom's tree could start from these.
# Prints numbers only. Nothing is changed and nothing leaves this Mac.
# --names also prints the ten most used file names, for your own eyes; leave it out for what you paste back.
# Default folders: Documents, Desktop, Downloads and every folder in ~/Library/CloudStorage.
NAMES=0; DIRS=()
for a in "$@"; do if [ "$a" = "--names" ]; then NAMES=1; else DIRS+=("$a"); fi; done
if [ ${#DIRS[@]} -eq 0 ]; then
  for d in "$HOME/Documents" "$HOME/Desktop" "$HOME/Downloads" "$HOME/Library/CloudStorage"/*; do [ -d "$d" ] && DIRS+=("$d"); done
fi
command -v mdfind >/dev/null 2>&1 || { echo "mdfind not found: this script is for macOS."; exit 1; }
n() { mdfind -onlyin "$1" "$2" 2>/dev/null | wc -l | tr -d ' '; }
pct() { if [ "$2" -gt 0 ]; then echo "$(( 100 * $1 / $2 ))%"; else echo "-"; fi; }
echo "Strom usage check, $(date +%Y-%m-%d), macOS $(sw_vers -productVersion 2>/dev/null)"
i=0
for d in "${DIRS[@]}"; do
  i=$((i + 1))
  all=$(n "$d" 'kMDItemFSName == "*"'); folders=$(n "$d" 'kMDItemContentType == "public.folder"'); files=$((all - folders))
  echo
  echo "Folder $i ($(basename "$(dirname "$d")")/…): $files files known to Spotlight"
  if [ "$files" -le 0 ]; then echo "  Spotlight has no index here, so nothing can be read from it."; continue; fi
  used=$(n "$d" 'kMDItemUseCount > 0'); last=$(n "$d" 'kMDItemLastUsedDate >= $time.today(-10000)')
  printf "  %-34s %7s %5s\n" "with a use count" "$used" "$(pct "$used" "$files")"
  printf "  %-34s %7s %5s\n" "with a last-used date" "$last" "$(pct "$last" "$files")"
  printf "  %-34s %7s\n" "used in the last 30 days" "$(n "$d" 'kMDItemLastUsedDate >= $time.today(-30)')"
  printf "  %-34s %7s\n" "used in the last 7 days" "$(n "$d" 'kMDItemLastUsedDate >= $time.today(-7)')"
  printf "  %-34s %7s\n" "used today" "$(n "$d" 'kMDItemLastUsedDate >= $time.today()')"
  printf "  %-34s %7s\n" "used 5 times or more" "$(n "$d" 'kMDItemUseCount >= 5')"
  tags=$(n "$d" 'kMDItemUserTags == "*"'); auth=$(n "$d" 'kMDItemAuthors == "*"')
  printf "  %-34s %7s %5s\n" "with Finder tags" "$tags" "$(pct "$tags" "$files")"
  printf "  %-34s %7s %5s\n" "with an author" "$auth" "$(pct "$auth" "$files")"
  # a sample of used files: how many separate days of use does macOS remember for each?
  cnt=0; days=0; oldest=9999
  while IFS= read -r f; do
    out=$(mdls -name kMDItemUsedDates "$f" 2>/dev/null)
    k=$(printf '%s\n' "$out" | grep -c '^ *"')
    y=$(printf '%s\n' "$out" | grep -o '"[0-9][0-9][0-9][0-9]' | tr -d '"' | sort | head -1)
    cnt=$((cnt + 1)); days=$((days + k)); [ -n "$y" ] && [ "$y" -lt "$oldest" ] && oldest=$y
  done < <(mdfind -onlyin "$d" 'kMDItemUseCount > 0' 2>/dev/null | head -200)
  if [ "$cnt" -gt 0 ]; then echo "  sample of $cnt used files: $((days * 10 / cnt)) tenths of a use day per file on average; oldest use year $oldest"; fi
  if [ "$NAMES" -eq 1 ]; then
    echo "  ten with a high use count (not for pasting):"
    mdfind -onlyin "$d" 'kMDItemUseCount >= 5' 2>/dev/null | head -10 | while IFS= read -r f; do echo "    $(mdls -raw -name kMDItemUseCount "$f" 2>/dev/null)  $(basename "$f")"; done
  fi
done
echo
echo "Paste everything above back (without --names it holds no file names)."
