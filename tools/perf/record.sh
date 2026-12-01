#!/bin/bash
# Record the running Plumb app while you use it, then print a short summary to paste to the lead.
#   make perf-record            (30 s)      SECONDS_TO_RECORD=60 make perf-record
# Uses Apple's Instruments (xctrace): Time Profiler + Hangs. Nothing is changed in the app.
set -u
secs=${SECONDS_TO_RECORD:-30}
pid=$(pgrep -f 'Plumb.app/Contents/MacOS/Plumb' | while read p; do echo "$(ps -o pcpu= -p "$p") $p"; done | sort -rn | head -1 | awk '{print $2}')
[ -n "$pid" ] || { echo "Plumb isn't running. Start it (make try-real), then run this again."; exit 1; }
out="${TMPDIR:-/tmp}/plumb-perf-$(date +%H%M%S)"; mkdir -p "$out"
echo "Recording Plumb (pid $pid) for $secs s. Use the app now: do the thing that feels slow."
xcrun xctrace record --template 'Time Profiler' --instrument 'Hangs' --attach "$pid" --time-limit "${secs}s" \
  --output "$out/run.trace" >"$out/record.log" 2>&1 || { echo "xctrace failed:"; tail -5 "$out/record.log"; exit 1; }
xcrun xctrace export --input "$out/run.trace" --toc >"$out/toc.xml" 2>/dev/null
xcrun xctrace export --input "$out/run.trace" --xpath '/trace-toc/run[@number="1"]/data/table[@schema="time-profile"]' >"$out/profile.xml" 2>/dev/null
xcrun xctrace export --input "$out/run.trace" --xpath '/trace-toc/run[@number="1"]/data/table[@schema="potential-hangs"]' >"$out/hangs.xml" 2>/dev/null
python3 "$(dirname "$0")/summarize.py" "$out" "$secs" "$(sysctl -n vm.loadavg)"
echo "(full trace: $out/run.trace — open it in Instruments for detail)"
