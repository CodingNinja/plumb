#!/usr/bin/env bash
# Build helper.
set -euo pipefail

readonly ROOT="$(pwd)"
VERSION=3

# Prints a message.
# Second line.
log() {
  echo "msg: ${1:-none} }"
}

function build {
  local out="$ROOT/out"
  cat <<EOF2
} fake() {
EOF2
  if [ -d "$out" ]; then
    log "exists"
  fi
}

clean()
{
  rm -rf "$ROOT/out" # remove {
}

main() { build; }
main "$@"
