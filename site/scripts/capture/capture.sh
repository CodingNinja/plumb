#!/bin/bash
# Makes every product picture and every terminal listing on the enterprise site (/enterprise), from the real thing.
#
# It builds the example repository (world.py), starts a private plumbd on it, records what a person did
# (judgments.py), launches the real Plumb.app once per picture and photographs its window in light and dark, and saves
# the real output of the `plumb` command line. Nothing is drawn and nothing is edited afterwards.
#
#   site/scripts/capture/capture.sh            everything: world, daemon, pictures, listings
#   site/scripts/capture/capture.sh shots      only the pictures (the daemon from an earlier run is still up)
#   site/scripts/capture/capture.sh cli        only the terminal listings
#   site/scripts/capture/capture.sh stop       stop the private daemon
#
# Needs: a built app (make install builds .build/dd-install/Build/Products/Release/Plumb.app; PLUMB_APP=<path> names
# another), Screen Recording permission for the program that runs this script, python3, and node with the site's
# packages installed (sharp makes the WebP files). While it runs, Plumb windows come to the front for a few seconds
# each: leave the Mac alone for about three minutes.
#
# It never touches an installed Plumb: it works on a copy of the app with its own bundle id (so its own preferences),
# its own data folder and its own socket, all under $WORK.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
site=$(cd "$here/../.." && pwd)
root=$(cd "$site/.." && pwd)
WORK=${WORK:-/Users/Shared/plumb-shots}
REPO=${REPO:-/Users/Shared/tarnbrook/outage-desk}
PLUMB_APP=${PLUMB_APP:-$root/.build/dd-install/Build/Products/Release/Plumb.app}
CLOCK=${CLOCK:-2026-12-01T22:40:00Z}          # the app's clock: the morning after the example repository's last commit
app=$WORK/app/Plumb.app
sock=$WORK/data/run/plumb.sock
plumb() { "$app/Contents/Helpers/plumb" --socket "$sock" "$@"; }
say() { echo "capture: $*"; }

prepare_app() {
  [ -d "$PLUMB_APP" ] || { say "no app at $PLUMB_APP: run make install, or set PLUMB_APP"; exit 1; }
  if [ ! -d "$app" ] || [ "$PLUMB_APP/Contents/MacOS/Plumb" -nt "$app/Contents/MacOS/Plumb" ]; then
    say "copying the app to $app with its own bundle id"
    rm -rf "$WORK/app"; mkdir -p "$WORK/app"; cp -c -R "$PLUMB_APP" "$app" 2>/dev/null || cp -R "$PLUMB_APP" "$app"
    /usr/libexec/PlistBuddy -c "Set :CFBundleIdentifier app.plumb.mac.capture" "$app/Contents/Info.plist"
    /usr/libexec/PlistBuddy -c "Delete :CFBundleDocumentTypes" "$app/Contents/Info.plist" 2>/dev/null || true
    codesign --force --deep -s - "$app" 2>/dev/null
  fi
  # The copy's own preferences: the developer profile, and the "How will you use Plumb?" sheet already answered.
  defaults write app.plumb.mac.capture profile.asked -bool true
  defaults write app.plumb.mac.capture profile.current developer
  mkdir -p "$WORK/bin"
  [ -x "$WORK/bin/winlist" ] || swiftc -O "$here/winlist.swift" -o "$WORK/bin/winlist"
}

stop_daemon() { pkill -f "plumbd -mode standalone -data $WORK/data" 2>/dev/null || true; }

world() {
  stop_daemon; sleep 1
  rm -rf "$WORK/data" "$REPO"; mkdir -p "$WORK/data" "$(dirname "$REPO")"
  python3 "$here/world.py" "$REPO"
  (cd "$WORK" && nohup "$app/Contents/Helpers/plumbd" -mode standalone -data "$WORK/data" -repo "$REPO" \
     -log-file "$WORK/data/plumbd.log" > "$WORK/plumbd.out" 2>&1 &)
  for _ in $(seq 1 120); do [ -S "$sock" ] && break; sleep 0.5; done
  [ -S "$sock" ] || { say "plumbd did not open $sock"; exit 1; }
  for _ in $(seq 1 180); do plumb status --repo "$REPO" 2>/dev/null | grep -q "still reading" || break; sleep 1; done
  sleep 5   # the checks that follow the first read
  repo_id > "$WORK/repo-id"
  python3 "$here/judgments.py" "$sock" "$(cat "$WORK/repo-id")"
  plumb status --repo "$REPO"
}

repo_id() { plumb status --repo "$REPO" --json | python3 -c "import json,sys; print(json.load(sys.stdin)['repo_id'])"; }

front_pid() { lsappinfo info -only pid "$(lsappinfo front)" 2>/dev/null | sed 's/.*=//'; }

# shot <name> <light|dark> <width> <height> [app arguments…]: one launch, one photograph of the window in front.
shot() {
  local name=$1 scheme=$2 width=$3 height=$4; shift 4
  local out="$WORK/raw/$name-$scheme.png" pid="" w="" id try
  mkdir -p "$WORK/raw"
  open -n -a "$app" --args -PlumbSocket "$sock" -PlumbFixedClock "$CLOCK" -app.appearance "$scheme" "$@"
  for _ in $(seq 1 60); do pid=$(pgrep -n -f "$app/Contents/MacOS/Plumb -PlumbSocket $sock" || true); [ -n "$pid" ] && break; sleep 0.25; done
  [ -n "$pid" ] || { say "$name-$scheme: the app did not start"; return 1; }
  sleep "${SETTLE:-8}"
  for try in 1 2 3 4 5; do
    open -a "$app"; sleep 0.8
    w=$("$WORK/bin/winlist" "$pid" | grep onscreen | sort -k2,2nr | head -1); id=${w%% *}
    if [ "$(front_pid)" = "$pid" ] && [ "$(echo "$w" | cut -d' ' -f2,3)" = "$width $height" ]; then
      screencapture -x -o -l "$id" "$out"
      [ "$(front_pid)" = "$pid" ] && break
    fi
    say "$name-$scheme: not in front or not $width x $height yet ($w), trying again"; sleep 1.5
    [ "$try" = 5 ] && { kill "$pid" 2>/dev/null; say "$name-$scheme: FAILED"; return 1; }
  done
  kill "$pid" 2>/dev/null; for _ in $(seq 1 30); do kill -0 "$pid" 2>/dev/null || break; sleep 0.1; done
  say "$name-$scheme: ok"
}

shots() {
  local id; id=$(cat "$WORK/repo-id")
  local main="1180 760" reader="1240 820" scheme
  for scheme in light dark; do
    # Today, with the first-week notice dismissed (the app's own Dismiss button stores this).
    shot today "$scheme" $main -PlumbOpenRoute "plumb://repo/$id" -plumb.shell.today.quietStartDismissed "($id)"
    shot decisions "$scheme" $main -shell.newWindowsOpenOn decisions
    shot agents "$scheme" $main -shell.newWindowsOpenOn agents
    shot findings "$scheme" $main -shell.newWindowsOpenOn findings
    shot spec "$scheme" $reader -PlumbOpenDoc docs/specs/switching-validation.md
  done
  (cd "$site" && node scripts/capture/webp.mjs "$WORK/raw" public/enterprise/shots)
}

# The terminal listings: the command as typed and exactly what it printed, into src/copy/enterprise-output/.
cli() {
  local out="$site/src/copy/enterprise-output"; mkdir -p "$out"
  local mcp="python3 $here/mcp.py $app/Contents/Helpers/plumb $sock"
  ( cd "$REPO"
    { plumb check --fail-on high || echo "exit status $?"; } > "$out/check.txt" 2>&1
    plumb check --fail-on high --format github > "$out/check-github.txt" 2>&1 || true
    plumb context notify > "$out/context.txt" 2>&1
    plumb history docs/runbooks/storm-mode.md > "$out/history.txt" 2>&1
    $mcp check_prior_decisions "{\"repo_path\":\"$REPO\",\"proposal\":\"Keep failed customer notices in a Redis queue and retry them with a growing delay\",\"dependencies\":[\"redis\"],\"paths\":[\"notify/retry_queue.py\"]}" > "$out/mcp-prior.txt" 2>&1
    plumb ledger export "$WORK/ledger.jsonl" > /dev/null 2>&1
    python3 "$here/ledger_excerpt.py" "$WORK/ledger.jsonl" > "$out/ledger.txt"
  )
  say "listings in $out"
}

case "${1:-all}" in
  all) prepare_app; world; shots; cli ;;
  world) prepare_app; world ;;
  shots) prepare_app; shots ;;
  cli) prepare_app; cli ;;
  stop) stop_daemon ;;
  *) sed -n 2,20p "$0"; exit 2 ;;
esac
