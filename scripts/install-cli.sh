#!/bin/sh
# Installs the `strom` command as a symlink to
# <Strom.app>/Contents/MacOS/strom-cli. Never needs administrator rights by
# default (least privilege):
#   1. /opt/homebrew/bin   if it exists and is writable by you,
#   2. ~/.local/bin        otherwise (created if needed).
# --system installs into /usr/local/bin instead and uses sudo only if that
# folder is not writable.
#
# Usage: scripts/install-cli.sh [--system] [path/to/Strom.app] [link path]
set -eu

SYSTEM=0
if [ "${1:-}" = "--system" ]; then
  SYSTEM=1
  shift
fi
case "${1:-}" in
  -h|--help)
    sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'
    exit 0 ;;
esac

APP="${1:-/Applications/Strom.app}"
TARGET="$APP/Contents/MacOS/strom-cli"
if [ ! -x "$TARGET" ]; then
  echo "Not found: $TARGET" >&2
  echo "Copy Strom.app to /Applications first, or pass its path as an argument." >&2
  exit 1
fi
APP="$(cd "$APP" && pwd)" # the symlink needs an absolute target
TARGET="$APP/Contents/MacOS/strom-cli"

if [ -n "${2:-}" ]; then
  LINK="$2"
elif [ "$SYSTEM" -eq 1 ]; then
  LINK="/usr/local/bin/strom"
elif [ -d /opt/homebrew/bin ] && [ -w /opt/homebrew/bin ]; then
  LINK="/opt/homebrew/bin/strom"
else
  LINK="$HOME/.local/bin/strom"
fi

DIR="$(dirname "$LINK")"
SUDO=""
if [ "$SYSTEM" -eq 1 ]; then
  probe="$DIR"
  [ -d "$probe" ] || probe="$(dirname "$DIR")"
  if [ ! -w "$probe" ]; then
    SUDO="sudo"
    echo "Writing to $DIR needs administrator rights; sudo will ask for your password."
  fi
fi

$SUDO mkdir -p "$DIR"
if [ -e "$LINK" ] && [ ! -L "$LINK" ]; then
  echo "$LINK exists and is not a symlink; not touching it." >&2
  exit 1
fi
$SUDO ln -sfn "$TARGET" "$LINK"
echo "Installed: $LINK -> $TARGET"

case ":$PATH:" in
  *":$DIR:"*) ;;
  *)
    echo
    echo "Note: $DIR is not on your PATH. Add it, e.g. for zsh:"
    echo "  echo 'export PATH=\"$DIR:\$PATH\"' >> ~/.zprofile && exec zsh -l"
    ;;
esac
echo "Try:  strom .   |   strom --reveal file.txt"
