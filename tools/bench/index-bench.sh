#!/usr/bin/env bash
# The standing indexing benchmark (task ix-05; design/plans/indexing-scale.md, step 5). Builds plumbd, writeprobe and
# the bench driver from THIS checkout, then runs backend/tests/bench: cold and warm over ~/www/telltale (read only)
# and, with BENCH_LARGE=<path>, one large repository. Never fails on timing; see tools/bench/README.md.
#
# Normally started through make (a detached job inside a heavy slot): make bench-index / bench-index-dry.
#
#   BENCH_MODE=dry     fixtures/entropy-small/telltale (copied) instead of ~/www/telltale; touch on; own output file
#   BENCH_TELLTALE     repository for cold and warm (default ~/www/telltale)
#   BENCH_LARGE        also run one large repository (a full clone you made yourself; nothing is cloned here)
#   BENCH_RUNS         default cold,warm (+large when BENCH_LARGE is set)
#   BENCH_TOUCH=1      warm: create and remove one markdown file in the repository (off for real repositories: read only)
#   BENCH_MAX_MIN      hang deadline per run, minutes (default 90)
#   BENCH_PROBE_SEC    user-write probe length from the documents stage (default 60; 0 = none)
#   BENCH_SCRATCH      scratch dir for data dirs and logs (default /tmp/pbench-<hash>: Unix socket paths are short)
#   BENCH_KEEP=1       keep the scratch data dirs (the logs are always kept)
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
ROOT="$PWD"
B="$ROOT/.build/bench"
# plumbd listens on a Unix socket inside its data dir, and macOS limits that path to 104 bytes: the scratch is short.
SCRATCH="${BENCH_SCRATCH:-/tmp/pbench-$(printf %s "$ROOT" | shasum | cut -c1-6)}"
mkdir -p "$B/bin" "$SCRATCH"

# The same hermetic Go environment as the Makefile (decisions/m0b-01-hermetic-go-env.md).
goenv() { env -u CGO_CFLAGS -u CGO_CPPFLAGS -u CGO_CXXFLAGS -u CGO_LDFLAGS GOTOOLCHAIN=auto CC=/usr/bin/clang CXX=/usr/bin/clang++ GOFLAGS=-p=3 "$@"; }
echo "bench: building plumbd, writeprobe and bench from $(git rev-parse --short HEAD)"
for p in "cmd/plumbd:plumbd" "tests/writeprobe:writeprobe" "tests/bench:bench"; do
  goenv go -C backend build -o "$B/bin/${p#*:}" "./${p%%:*}"
done

mode="${BENCH_MODE:-full}"
out="$ROOT/design/perf/index-bench.jsonl"
args=()
if [ "$mode" = dry ]; then
  fx="$ROOT/fixtures/entropy-small/telltale"
  [ -d "$fx" ] || fx="$(cd "$(git rev-parse --git-common-dir)/.." && pwd)/fixtures/entropy-small/telltale"
  [ -d "$fx" ] || { echo "bench: dry mode needs fixtures/entropy-small/telltale (make fixtures)"; exit 2; }
  tt="$fx"; out="$B/index-bench-dry.jsonl"; args+=(-dry -touch)
else
  tt="${BENCH_TELLTALE:-$HOME/www/telltale}"
  [ -d "$tt/.git" ] || [ -f "$tt/.git" ] || { echo "bench: $tt is not a git repository (BENCH_TELLTALE)"; exit 2; }
  [ "${BENCH_TOUCH:-0}" = 1 ] && args+=(-touch)
fi
runs="${BENCH_RUNS:-cold,warm}"
if [ -n "${BENCH_LARGE:-}" ]; then
  [ -e "$BENCH_LARGE/.git" ] || { echo "bench: BENCH_LARGE=$BENCH_LARGE is not a git repository (clone it yourself, see tools/bench/README.md)"; exit 2; }
  case ",$runs," in *,large,*) ;; *) runs="$runs,large";; esac
  args+=(-large "$BENCH_LARGE")
fi
[ "${BENCH_KEEP:-0}" = 1 ] && args+=(-keep)
echo "bench: $mode, runs $runs, repository $tt -> $out"
exec "$B/bin/bench" -plumbd "$B/bin/plumbd" -writeprobe "$B/bin/writeprobe" -scratch "$SCRATCH" -out "$out" \
  -runs "$runs" -telltale "$tt" -max "${BENCH_MAX_MIN:-90}m" -probe-for "${BENCH_PROBE_SEC:-60}s" "${args[@]}"
