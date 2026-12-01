#!/usr/bin/env bash
# Runs tools/perf/app/trace.sh <label> through scripts/ui-screen.sh, which waits until nobody is using the Mac and
# keeps this worktree's Debug Plumb.app in front. For a background job:
#   swairm run --bg --name app-trace -- tools/perf/app/trace-gated.sh after
ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
cd "$ROOT" || exit 1
export UI_FRONT="^$ROOT/.build/dd/Build/Products/Debug/Plumb.app/Contents/MacOS/Plumb"
exec scripts/ui-screen.sh run -- tools/perf/app/trace.sh "$@"
