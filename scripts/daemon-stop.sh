#!/usr/bin/env bash
# make daemon-stop: boots out this worktree's plumbd LaunchAgent (label app.plumb.plumbd.<WT_ID>, set by
# scripts/build-plumbd.sh for Debug builds; decisions/m0b-08-debug-agent-per-worktree.md). "Not found" is fine: the
# app was never launched from this worktree. The agent kit calls it before it deletes a worktree.
# Usage: scripts/daemon-stop.sh [worktree-path]   (default: the worktree this script lives in)
set -u
root="${1:-$(dirname "$0")/..}"
top="$(git -C "$root" rev-parse --show-toplevel)" || exit 1
wt_id="$(printf '%s' "$top" | shasum | cut -c1-8)"
label="app.plumb.plumbd.$wt_id"
if out="$(launchctl bootout "gui/$(id -u)/$label" 2>&1)"; then
  echo "daemon-stop: booted out $label"
else
  case "$out" in
    *"No such process"*|*"Could not find"*|*"not found"*|*"No such file"*|*"Boot-out failed: 3"*) echo "daemon-stop: $label not loaded" ;;
    *) echo "daemon-stop: launchctl bootout $label failed: $out" >&2; exit 1 ;;
  esac
fi
