#!/bin/bash
# Removes Plumb from this Mac: everything scripts/install.sh set up (`make uninstall` runs it).
#
#   uninstall.sh [--dest FOLDER] [--delete-data] [--yes]
#
#   1. Takes Plumb out of Claude Code (its hooks and its MCP entry) and Codex, and removes the plumb and plumb-hook
#      links from ~/.local/bin. These steps use the plumb inside the app, so they run first.
#   2. Quits Plumb and stops its background helper (plumbd).
#   3. Moves Plumb.app to the Trash.
#   4. Keeps your Plumb data (~/Library/Application Support/Plumb), as Mac apps do when you delete them, so
#      installing again picks up where you left off. --delete-data moves it to the Trash too.
#
# Plumb never changes your repositories, so there is nothing to undo in them. A pre-push hook added with
# `plumb hooks install --pre-push` stays, but skips itself once Plumb is gone; `plumb integrations remove pre-push`
# inside that repository removes it.
set -euo pipefail

say() { printf '%s\n' "$*"; }
fail() { printf 'Plumb could not be removed: %s\n' "$*" >&2; exit 1; }

dest=""
delete_data=0
yes=0
while [ $# -gt 0 ]; do
  case "$1" in
    --dest) dest="${2:?--dest needs a folder}"; shift 2 ;;
    --delete-data) delete_data=1; shift ;;
    -y|--yes) yes=1; shift ;;
    -h|--help) sed -n '2,16p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) fail "unknown option $1 (see --help)" ;;
  esac
done

[ "$(uname -s)" = Darwin ] || fail "Plumb runs on macOS only."
if [ -z "$dest" ]; then
  dest=/Applications
  [ -d "$dest/Plumb.app" ] || [ ! -d "$HOME/Applications/Plumb.app" ] || dest="$HOME/Applications"
fi
installed="$dest/Plumb.app"
data="$HOME/Library/Application Support/Plumb"
label="app.plumb.plumbd"
domain="gui/$(id -u)"

# The command line to clean up with: the app's own, else the linked one.
plumb=""
for p in "$installed/Contents/Helpers/plumb" "$HOME/.local/bin/plumb"; do
  [ -x "$p" ] && { plumb="$p"; break; }
done

if [ "$yes" != 1 ]; then
  what="Plumb, its background helper and its connections to Claude Code and Codex"
  [ "$delete_data" = 1 ] && what="$what, and your Plumb data"
  printf 'Remove %s from this Mac? [y/N] ' "$what"
  read -r answer </dev/tty || answer=""
  case "$answer" in y|Y|yes|Yes) ;; *) say "Nothing changed."; exit 0 ;; esac
fi

# 1. Coding agents and the command line.
if [ -n "$plumb" ] && grep -qs 'plumb-hook' "$HOME/.claude/settings.json"; then
  "$plumb" hooks uninstall --yes >/dev/null && say "Removed Plumb's hooks from Claude Code."
fi
if command -v claude >/dev/null 2>&1 && claude mcp remove plumb --scope user >/dev/null 2>&1; then
  say "Disconnected Claude Code."
fi
if command -v codex >/dev/null 2>&1 && codex mcp remove plumb >/dev/null 2>&1; then
  say "Disconnected Codex."
fi
if [ -f "$HOME/.cursor/mcp.json" ] && grep -q '"plumb"' "$HOME/.cursor/mcp.json"; then
  say "Cursor still lists Plumb: remove the \"plumb\" entry from ~/.cursor/mcp.json."
fi
for name in plumb plumb-hook; do
  link="$HOME/.local/bin/$name"
  # Only links into a Plumb.app; a real file of the same name isn't ours.
  if [ -L "$link" ] && case "$(readlink "$link")" in */Plumb.app/Contents/Helpers/*) true ;; *) false ;; esac; then
    rm -f "$link" && say "Removed $link"
  fi
done

# 2. The app, then its helper. The app goes first: while it runs, it starts the helper again when it stops.
pids="$(pgrep -f "^$installed/Contents/MacOS/Plumb( |\$)" || true)"
if [ -n "$pids" ]; then
  kill -TERM $pids 2>/dev/null || true
  for _ in $(seq 1 50); do pgrep -f "^$installed/Contents/MacOS/Plumb( |\$)" >/dev/null || break; sleep 0.2; done
  say "Quit Plumb."
fi
if launchctl print "$domain/$label" >/dev/null 2>&1; then
  launchctl bootout "$domain/$label" 2>/dev/null || true
  say "Stopped Plumb's background helper."
fi

# 3. The app itself.
if [ -d "$installed" ]; then
  trash "$installed" && say "Moved $installed to the Trash."
else
  say "There is no Plumb.app in $dest."
fi

# 4. Data.
if [ -d "$data" ]; then
  if [ "$delete_data" = 1 ]; then
    trash "$data" && say "Moved your Plumb data to the Trash."
  else
    say "Your Plumb data is still in $data, so installing again picks up where you left off."
    say "To remove it too: scripts/uninstall.sh --delete-data"
  fi
fi
say ""
say "Plumb is removed. Restart Claude Code sessions that are already open so they stop calling it."
