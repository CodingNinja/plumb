#!/usr/bin/env bash
# Runs Mac UI suites one after another, each through scripts/ui-screen.sh, as one background job:
#   swairm run --bg --name ui-batch -- "scripts/ui-batch.sh 'ui SUITE=\"ShellSmokeTests TodayBriefingTests\"' ui-reader"
#   swairm wait job:ui-batch
# (the whole command is one quoted argument, so the inner quotes survive). Each argument of this script is the
# argument list of one `make` invocation. `scripts/ui-screen.sh run -- make <step>` waits (here, inside the job, not
# in an agent's turns) until no screen hold is on and the keyboard and mouse have been idle long enough; keeps the
# Debug Plumb.app under test in front while it runs; and reruns a step a hold stopped. After its last retry it exits
# 75 (HELD), which is not a test result: this script then stops with 75.
# Prints one line per step: STEP make <args> exit=<n> passed=<p> failed=<f>.
set -u
cd "$(dirname "$0")/.." || exit 1
mkdir -p .build/logs
overall=0

trap 'pkill -f "$PWD/.build/dd/Build/Products/Debug/(Plumb|PlumbMacUITests-Runner)\.app/" 2>/dev/null; exit 143' TERM INT HUP

for step in "$@"; do
  log=.build/logs/ui-batch-step.log
  echo "$(date '+%T') START make $step"
  eval "scripts/ui-screen.sh run -- make $step" > "$log" 2>&1; status=$?
  if [ $status -eq 75 ]; then
    echo "$(date '+%T') HELD make $step: the screen stayed in use or on hold, so it did not run (not a test result)"
    tail -n 5 "$log" | cut -c1-400
    exit 75
  fi
  target=${step%% *}; raw=.build/logs/$target.log   # the raw xcodebuild log of `make ui` / `ui-reader` / `ui-today`
  passed=$(grep -cE "^Test Case .* passed" "$raw" 2>/dev/null); failed=$(grep -cE "^Test Case .* failed" "$raw" 2>/dev/null)
  cp "$raw" ".build/logs/ui-batch-raw-$(echo "$step" | tr -c 'A-Za-z0-9' '-' | cut -c1-60).log" 2>/dev/null
  cp "$log" ".build/logs/ui-batch-$(echo "$step" | tr -c 'A-Za-z0-9' '-' | cut -c1-60).log"
  echo "STEP make $step exit=$status passed=$passed failed=$failed"
  grep -E "^Test Case .* failed|error: -\[|HUNG" "$raw" "$log" 2>/dev/null | cut -c1-400 | head -40
  [ $status -ne 0 ] && overall=$status
done
echo "BATCH done: exit $overall"
exit $overall
