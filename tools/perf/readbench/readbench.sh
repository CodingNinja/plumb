#!/usr/bin/env bash
# The read bench (ticket pf-02; how to use it: design/perf/README.md). It replays the calls the Mac app makes to open
# its pages against a plumbd built from THIS checkout, running on a COPY of a real data directory, and records how
# long each page took (idle, and while a forced reindex runs) and a hash of every answer, so a speed fix that
# changes an answer is caught.
#
#   tools/perf/readbench/readbench.sh snapshot [--fresh] [-repo/-doc/-system/-query]   copy the real data dir (read
#                                                     only) into the snapshot; pass the same targets as your runs
#   tools/perf/readbench/readbench.sh run <label> [readbench flags]   e.g. run before -n 20 / run after -compare <json>
#   tools/perf/readbench/readbench.sh compare <old.json> <new.json>
#
#   READBENCH_SOURCE   data dir to copy (default ~/Library/Application Support/Plumb; never written)
#   READBENCH_HOME     where snapshot, run copies and results live (default <this checkout>/.build/perf)
#   PLUMBD             a plumbd binary to bench instead of building one from this checkout (e.g. the base branch's)
#   READBENCH_SHA      with PLUMBD: the commit it was built from (recorded; default "external")
#
# The installed Plumb, its plumbd and its data dir are never touched: the source is read with sqlite3 -readonly
# (SQLite's online backup, consistent while plumbd writes) and rsync, and everything else happens in the copy.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
HOME_DIR="${READBENCH_HOME:-$ROOT/.build/perf}"
SRC="${READBENCH_SOURCE:-$HOME/Library/Application Support/Plumb}"
SNAP="$HOME_DIR/snapshot"
BIN="$HOME_DIR/bin"
goenv() { env -u CGO_CFLAGS -u CGO_CPPFLAGS -u CGO_CXXFLAGS -u CGO_LDFLAGS GOTOOLCHAIN=auto CC=/usr/bin/clang CXX=/usr/bin/clang++ GOFLAGS=-p=3 "$@"; }

build_bench() {
  mkdir -p "$BIN"
  goenv go -C "$ROOT/tools/perf/readbench" build -o "$BIN/readbench" .
}

snapshot() {
  local fresh=false
  if [ "${1:-}" = --fresh ]; then fresh=true; shift; fi
  if [ -f "$SNAP/snapshot.json" ] && [ "$fresh" = false ]; then
    echo "readbench: keeping the snapshot taken $(sed -n 's/.*"made_at": *"\([^"]*\)".*/\1/p' "$SNAP/snapshot.json") ($SNAP); --fresh takes a new one"
    return 0
  fi
  [ -f "$SRC/ledger.sqlite" ] || { echo "readbench: $SRC has no ledger.sqlite: is it a Plumb data dir? (READBENCH_SOURCE)"; exit 2; }
  case "$(cd "$SRC" && pwd -P)/" in "$(mkdir -p "$HOME_DIR" && cd "$HOME_DIR" && pwd -P)/"*) echo "readbench: the source is inside READBENCH_HOME"; exit 2;; esac
  local tmp="$HOME_DIR/snapshot.tmp"
  rm -rf "$tmp"; mkdir -p "$tmp"
  echo "readbench: copying $SRC (read only) -> $SNAP"
  # Everything but the databases, sockets and logs: plain files, copied as they are.
  rsync -a --no-specials --no-devices --exclude '*.sqlite' --exclude '*.sqlite-wal' --exclude '*.sqlite-shm' \
    --exclude 'run/plumb.sock' --exclude 'logs/' "$SRC/" "$tmp/"
  # Each database through SQLite's backup API on a read-only connection: a consistent copy even while the installed
  # plumbd writes, and the original is never written (a read-only connection cannot checkpoint or truncate the WAL).
  local db rel ok
  while IFS= read -r -d '' db; do
    rel="${db#"$SRC"/}"
    mkdir -p "$tmp/$(dirname "$rel")"
    sqlite3 -readonly "$db" ".timeout 30000" ".backup '$tmp/$rel'"
    ok="$(sqlite3 "$tmp/$rel" 'PRAGMA quick_check;' | head -1)"
    [ "$ok" = ok ] || { echo "readbench: the copy of $rel failed its check ($ok); run snapshot --fresh again"; exit 1; }
  done < <(find "$SRC" -name '*.sqlite' -type f -print0)
  # Freeze the copy: watching paused for every repository, so a plumbd started on it serves exactly the copied index
  # (no launch reconcile, no file events) and two runs see the same data. The forced reindex of the loaded phase
  # still runs (repos.reconcile does not depend on watching).
  # The app registers a repository with a security-scoped bookmark that only the signed app can resolve, so the copy
  # finds each repository by its stored path instead (locator path_only, what a build without bookmarks uses).
  sqlite3 "$tmp/ledger.sqlite" \
    "UPDATE repositories SET settings = json_set(CASE WHEN json_valid(settings) THEN settings ELSE '{}' END, '\$.watching_paused', json('true')), locator = NULL, locator_kind = 'path_only';"
  # Let a plumbd from this checkout finish what the copied index left half done (the installed plumbd may have been
  # mid-run), so every run starts from a finished index. This reads the repositories as they are now.
  build_bench
  build_plumbd
  local sock="$tmp/run/plumb.sock"
  sock="$(short_socket "$sock")"
  echo "readbench: settling the copy (plumbd finishes any half-done index run; can take a while)"
  "$BIN/readbench" -settle -plumbd "$PLUMBD_BIN" -data "$tmp" -socket "$sock" "$@"
  mv "$tmp/logs" "$tmp/settle-logs" 2>/dev/null || true
  local repos
  repos="$(sqlite3 "$tmp/ledger.sqlite" 'SELECT count(*) FROM repositories;')"
  printf '{"made_at": "%s", "source": "%s", "repositories": %s, "id": "%s"}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    "$SRC" "$repos" "$(date -u +%Y%m%dT%H%M%SZ)" >"$tmp/snapshot.json"
  rm -rf "$SNAP"; mv "$tmp" "$SNAP"
  echo "readbench: snapshot ready ($(du -sh "$SNAP" | cut -f1), $repos repositories, watching paused in the copy)"
}

# short_socket prints the socket path to use: the one given, or, when it is too long for a Unix socket (macOS: 104
# bytes), one in a private directory under /tmp (plumbd refuses a socket directory another user owns).
short_socket() {
  if [ "${#1}" -lt 100 ]; then echo "$1"; return; fi
  local d="/tmp/readbench-$(id -u)-$(printf %s "$1" | shasum | cut -c1-8)"
  mkdir -p -m 700 "$d"
  echo "$d/plumb.sock"
}

# build_plumbd sets PLUMBD_BIN: $PLUMBD when given, else a plumbd built from this checkout.
build_plumbd() {
  if [ -n "${PLUMBD:-}" ]; then PLUMBD_BIN="$PLUMBD"; return 0; fi
  echo "readbench: building plumbd from $(git -C "$ROOT" rev-parse --short HEAD)"
  mkdir -p "$BIN"
  goenv go -C "$ROOT/backend" build -o "$BIN/plumbd" ./cmd/plumbd
  PLUMBD_BIN="$BIN/plumbd"
}

run() {
  local label="${1:?usage: readbench.sh run <label> [flags]}"; shift
  [[ "$label" =~ ^[A-Za-z0-9._-]+$ ]] || { echo "readbench: a label is letters, digits, . _ -"; exit 2; }
  [ -f "$SNAP/snapshot.json" ] || snapshot
  build_bench
  build_plumbd
  # A fresh copy of the snapshot for every run: the loaded phase's reindex writes into it.
  local data="$HOME_DIR/run/$label"
  rm -rf "$data"; mkdir -p "$HOME_DIR/run" "$HOME_DIR/results"
  cp -Rc "$SNAP" "$data" 2>/dev/null || cp -R "$SNAP" "$data"
  local sock="$data/run/plumb.sock"
  # macOS limits a Unix socket path to 104 bytes.
  sock="$(short_socket "$sock")"
  # The commit plumbd was built from: this checkout's, or READBENCH_SHA for a PLUMBD built elsewhere.
  local sha dirty=false
  if [ -n "${PLUMBD:-}" ]; then
    sha="${READBENCH_SHA:-external}"
  else
    sha="$(git -C "$ROOT" rev-parse --short HEAD)"
    [ -z "$(git -C "$ROOT" status --porcelain --untracked-files=no -- backend)" ] || dirty=true
  fi
  "$BIN/readbench" -plumbd "$PLUMBD_BIN" -data "$data" -socket "$sock" -label "$label" -git-sha "$sha" -git-dirty="$dirty" \
    -out "$HOME_DIR/results/$label.json" -responses "$HOME_DIR/results/$label.responses" "$@"
}

case "${1:-}" in
  snapshot) shift; snapshot "$@" ;;
  run) shift; run "$@" ;;
  compare) shift; build_bench; "$BIN/readbench" compare "$@" ;;
  *) sed -n '2,15p' "$0"; exit 2 ;;
esac
