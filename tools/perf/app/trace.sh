#!/usr/bin/env bash
# pf-10: records what the Mac app's main thread does while it opens Today, a System page and a document, against a
# plumbd from this checkout running on a COPY of a real data directory (the read bench's frozen snapshot).
#
#   tools/perf/app/trace.sh <label>          e.g. before, after
#
# Needs: the Debug app built into .build/dd (make try-app's xcodebuild line), plumbd in .build/perf/bin/plumbd, and
# the read bench snapshot in .build/perf/snapshot (tools/perf/readbench/readbench.sh snapshot, or a copy of one).
# Each page is one launch of the app under `xctrace record` with the Hangs, os_signpost and Points of Interest
# instruments (Time Profiler too when APP_TRACE_PROFILE=1), so each trace starts cold and holds one page open.
# The app puts a window on the screen: run it through scripts/ui-screen.sh run -- tools/perf/app/trace.sh <label>.
#
# Writes .build/perf/app/<label>-<page>.trace and prints, per page, every main-thread hang Instruments saw and the
# app's page signposts (tools/perf/app/summarize.py). The installed Plumb, its plumbd and its data dir are never
# touched: -PlumbSocket makes the app skip its LaunchAgent and talk only to the plumbd started here.
set -u
label=${1:?usage: trace.sh <label>}
ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
APP=${APP:-$ROOT/.build/dd/Build/Products/Debug/Plumb.app}
PLUMBD_BIN=${PLUMBD:-$ROOT/.build/perf/bin/plumbd}
SNAP=${SNAPSHOT:-$ROOT/.build/perf/snapshot}
OUT=$ROOT/.build/perf/app
SECONDS_PER_PAGE=${APP_TRACE_SECONDS:-20}
# fish-mfd in the snapshot (the read bench's repository, System page and document).
REPO=${APP_TRACE_REPO:-01a21e0b-a976-74aa-ad08-7be2ac6140b2}
SYSTEM=${APP_TRACE_SYSTEM:-web-src-weather}
DOC=${APP_TRACE_DOC:-d_2ajvptzsxyfqryo3krdg}

[ -x "$APP/Contents/MacOS/Plumb" ] || { echo "trace: no Debug app at $APP"; exit 1; }
[ -x "$PLUMBD_BIN" ] || { echo "trace: no plumbd at $PLUMBD_BIN"; exit 1; }
[ -d "$SNAP" ] || { echo "trace: no snapshot at $SNAP"; exit 1; }
mkdir -p "$OUT"

data=$ROOT/.build/perf/app-run/$label
rm -rf "$data"; mkdir -p "$data"
rsync -a --exclude run/plumb.sock "$SNAP/" "$data/" || exit 1
# A short private socket directory: sun_path is 104 bytes, and plumbd refuses a directory another user owns.
sockdir=$(mktemp -d /tmp/pf10-app.XXXXXX); chmod 700 "$sockdir"; sock=$sockdir/plumb.sock
"$PLUMBD_BIN" -mode standalone -data "$data" -socket "$sock" > "$OUT/$label-plumbd.log" 2>&1 &
pid=$!
cleanup() {
  pkill -f "$APP/Contents/MacOS/Plumb" 2>/dev/null
  kill "$pid" 2>/dev/null; wait "$pid" 2>/dev/null; rm -rf "$sockdir"
}
trap cleanup EXIT
for _ in $(seq 1 600); do [ -S "$sock" ] && break; kill -0 "$pid" 2>/dev/null || break; sleep 0.1; done
[ -S "$sock" ] || { echo "trace: plumbd did not open $sock"; tail -n 20 "$OUT/$label-plumbd.log"; exit 1; }

instruments=(--instrument Hangs --instrument os_signpost --instrument "Points of Interest")
[ "${APP_TRACE_PROFILE:-0}" = 1 ] && instruments+=(--instrument "Time Profiler")

# APP_TRACE_PAGES picks pages ("today document"); APP_TRACE_SAMPLE=1 also runs `sample` on the app for the whole
# page, which shows the main thread's stack when it is blocked as well as when it runs (the Time Profiler only sees
# it running): <label>-<page>.sample.txt.
pages=${APP_TRACE_PAGES:-today system document}
status=0
for page in $pages; do
  case $page in
    today) route=() ;;
    system) route=(-PlumbOpenRoute "plumb://repo/$REPO/system/$SYSTEM") ;;
    document) route=(-PlumbOpenRoute "plumb://repo/$REPO/doc/$DOC") ;;
  esac
  trace=$OUT/$label-$page.trace
  rm -rf "$trace"
  echo "trace: $label $page (${SECONDS_PER_PAGE}s)"
  # xctrace --launch resolves the app through Launch Services, which finds every Debug Plumb.app on this Mac (same
  # bundle id) and refuses; so the trace records all processes, the app is started by path once recording runs, and
  # summarize.py keeps only that pid.
  xcrun xctrace record "${instruments[@]}" --all-processes --time-limit "$((SECONDS_PER_PAGE + 3))s" \
    --output "$trace" --no-prompt > "$OUT/$label-$page.xctrace.log" 2>&1 &
  xpid=$!
  # Start the app only once xctrace is recording (it prints the Ctrl-C line then; on a busy Mac that takes seconds).
  for _ in $(seq 1 600); do grep -q "Ctrl-C to stop" "$OUT/$label-$page.xctrace.log" 2>/dev/null && break; kill -0 "$xpid" 2>/dev/null || break; sleep 0.1; done
  sleep 1
  "$APP/Contents/MacOS/Plumb" -PlumbSocket "$sock" -ApplePersistenceIgnoreState YES "${route[@]}" \
    > "$OUT/$label-$page.app.log" 2>&1 &
  apid=$!
  echo $apid > "$OUT/$label-$page.pid"
  [ "${APP_TRACE_SAMPLE:-0}" = 1 ] && { sample "$apid" "$SECONDS_PER_PAGE" -file "$OUT/$label-$page.sample.txt" >/dev/null 2>&1 & }
  wait "$xpid" || { echo "trace: xctrace failed for $page"; tail -n 5 "$OUT/$label-$page.xctrace.log"; status=1; }
  pkill -f "$APP/Contents/MacOS/Plumb" 2>/dev/null
  sleep 1
done
traces=(); for page in $pages; do traces+=("$OUT/$label-$page.trace"); done
python3 "$ROOT/tools/perf/app/summarize.py" --label "$label" --json "$OUT/$label.json" "${traces[@]}" || status=1
exit $status
