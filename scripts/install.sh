#!/bin/bash
# Installs Plumb on this Mac. This is the installer people run; `make install` builds Plumb.app from this checkout
# and runs it on the result (AM1 §3; APP_DESIGN 12.5, 12.10).
#
#   install.sh [--app PATH] [--dest FOLDER] [--add FOLDER]... [--no-agents] [--no-hooks]
#
#   1. Copies Plumb.app into /Applications (~/Applications when /Applications isn't writable), replacing an older
#      copy. A running copy is quit first.
#   2. Opens it. The app registers plumbd, its background helper, with macOS and keeps it running from then on.
#      After an update macOS can refuse the new helper until the app has been opened twice (decisions/verify/V58.md),
#      so when the helper doesn't answer, the app is quit and opened again (up to twice).
#   3. Links plumb and plumb-hook into ~/.local/bin (`plumb install`).
#   4. Connects coding agents over MCP: Claude Code (user scope), and Codex when it is installed. Prints the Cursor
#      lines when Cursor is installed (Plumb doesn't edit Cursor's settings file). Adds Plumb's Claude Code hooks to
#      ~/.claude/settings.json (`plumb hooks install`), so Claude Code tells Plumb which documents it reads and changes.
#   5. Adds each --add folder to Plumb, then runs `plumb doctor`.
#
# Running it again is safe: each step leaves what is already right alone. scripts/uninstall.sh undoes it all.
set -euo pipefail
# The app's helper is started by launchd without these, so it always lives in ~/Library/Application Support/Plumb.
# Left set (this repo's Makefile exports PLUMB_DATA_DIR for dev runs), every plumb command below would talk to a
# different, empty place: doctor would never see the helper answer, and --add folders would go nowhere.
unset PLUMB_DATA_DIR PLUMB_SOCKET

say() { printf '%s\n' "$*"; }
fail() { printf 'Plumb could not be installed: %s\n' "$*" >&2; exit 1; }

here="$(cd "$(dirname "$0")" && pwd)"
app="$here/Plumb.app"
dest=""
adds=()
agents=1
hooks=1
while [ $# -gt 0 ]; do
  case "$1" in
    --app) app="${2:?--app needs a path}"; shift 2 ;;
    --dest) dest="${2:?--dest needs a folder}"; shift 2 ;;
    --add) adds+=("${2:?--add needs a folder}"); shift 2 ;;
    --no-agents) agents=0; shift ;;
    --no-hooks) hooks=0; shift ;;
    -h|--help) sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) fail "unknown option $1 (see --help)" ;;
  esac
done

[ "$(uname -s)" = Darwin ] || fail "Plumb runs on macOS only."
[ -d "$app" ] || fail "there is no Plumb.app at $app. Pass --app <path to Plumb.app>."
app="$(cd "$app" && pwd -P)"
[ -x "$app/Contents/Helpers/plumb" ] || fail "$app has no command line inside it (Contents/Helpers/plumb): it is not a complete Plumb build."

if [ -z "$dest" ]; then
  if [ -w /Applications ]; then dest=/Applications; else dest="$HOME/Applications"; fi
fi
mkdir -p "$dest"
dest="$(cd "$dest" && pwd -P)"
installed="$dest/Plumb.app"
plumb="$installed/Contents/Helpers/plumb"

# The app processes started from this copy (other Plumb builds on the Mac are left alone).
app_pids() { pgrep -f "^$installed/Contents/MacOS/Plumb( |\$)" || true; }

quit_app() {
  local pids
  pids="$(app_pids)"
  [ -n "$pids" ] || return 0
  say "Quitting the open copy of Plumb…"
  # SIGTERM, not an Apple Event: telling another app to quit makes macOS ask for Automation permission first.
  # Plumb only reads, so there is nothing to save; the helper keeps running on its own.
  kill -TERM $pids 2>/dev/null || true
  for _ in $(seq 1 50); do [ -z "$(app_pids)" ] && return 0; sleep 0.2; done
  kill -KILL $(app_pids) 2>/dev/null || true
}

# True once plumbd answers on its socket. Reads `plumb doctor`, which dials the same default socket every client uses.
# Doctor exits non-zero while other checks fail (the links don't exist before step 3), so read its output, not its status.
answering() {
  local report
  report="$("$plumb" doctor 2>/dev/null || true)"
  grep -q '^ok .*running and answering' <<<"$report"
}

# True while launchd has the app's helper job running (it may still be opening its databases). Read into a variable,
# not piped into grep -q: under pipefail, grep quitting early can make launchctl fail and the helper look stopped.
helper_running() {
  local job
  job="$(launchctl print "gui/$(id -u)/app.plumb.plumbd" 2>/dev/null || true)"
  grep -q 'state = running' <<<"$job"
}

# Waits for the helper to answer. A first start can take a minute on a busy Mac, so it keeps waiting while launchd
# says the helper is running, and gives up early only when, 20 s after opening, there is no running helper at all
# (the V58 refusal). Reopening the app while the helper is still starting would make the app restart it.
wait_answering() {
  for i in $(seq 1 180); do
    answering && return 0
    if [ "$i" -ge 20 ] && ! helper_running; then return 1; fi
    [ "$i" = 10 ] && say "Still starting; this can take a minute the first time, or when the Mac is busy…"
    sleep 1
  done
  return 1
}

# 1. Copy the app into place.
if [ "$app" = "$installed" ]; then
  say "Plumb is already in $dest."
elif [ -d "$installed" ] && diff -rq "$app" "$installed" >/dev/null 2>&1; then
  # An identical copy is left alone: replacing it counts as an update, and macOS then refuses the helper once.
  say "This version of Plumb is already in $dest."
else
  quit_app
  say "Copying Plumb to ${dest}…"
  staging="$dest/.Plumb.app.installing"
  rm -rf "$staging"
  ditto "$app" "$staging"
  rm -rf "$installed"
  mv "$staging" "$installed"
fi

# 2. Open it so it starts its helper.
say "Opening Plumb so it can start its background helper…"
open "$installed"
# After an update macOS can refuse the new helper more than once while the old build's processes linger, so this
# reopens the app up to twice.
attempt=0
until wait_answering; do
  attempt=$((attempt + 1))
  [ "$attempt" -le 2 ] || fail "Plumb's background helper isn't answering. Open Plumb from ${dest}; if it still says it can't reach its helper, restart the Mac and open it again."
  say "The helper didn't start (macOS does this after an update). Opening Plumb again…"
  quit_app
  open "$installed"
done
say "Plumb's background helper is running."

# 3. Command line.
"$plumb" install

# 4. Coding agents.
link="$HOME/.local/bin/plumb"
if [ "$agents" = 1 ]; then
  if command -v claude >/dev/null 2>&1; then
    claude mcp remove plumb --scope user >/dev/null 2>&1 || true
    claude mcp add --scope user plumb -- "$link" mcp --repo auto --tools core >/dev/null
    say "Connected Claude Code: in every project, Claude Code can now ask Plumb about your documents."
    if [ "$hooks" = 1 ]; then
      "$plumb" hooks install --yes >/dev/null
      say "Claude Code now tells Plumb which documents it reads and changes (its hooks are in ~/.claude/settings.json)."
    fi
  else
    say "Claude Code isn't installed, so it wasn't connected. After installing it, run:"
    say "  claude mcp add --scope user plumb -- $link mcp --repo auto --tools core"
  fi
  if command -v codex >/dev/null 2>&1; then
    codex mcp remove plumb >/dev/null 2>&1 || true
    codex mcp add plumb -- "$link" mcp --repo auto --tools core >/dev/null
    say "Connected Codex."
  fi
  if [ -d "$HOME/.cursor" ]; then
    say "To connect Cursor, add this to ~/.cursor/mcp.json:"
    say "  { \"mcpServers\": { \"plumb\": { \"command\": \"$link\", \"args\": [\"mcp\", \"--repo\", \"\${workspaceFolder}\", \"--tools\", \"core\"] } } }"
  fi
fi

# 5. Folders to read, then a final check.
if [ "${#adds[@]}" -gt 0 ]; then
  for folder in "${adds[@]}"; do "$plumb" add "$folder"; done
fi
# The app restarts a helper that is slow to answer (DaemonController), so it may be starting again by now.
wait_answering || true
say ""
say "Checking the setup:"
"$plumb" doctor || true
say ""
say "Plumb is installed. Add a repository from the app, or with: plumb add <folder>"
