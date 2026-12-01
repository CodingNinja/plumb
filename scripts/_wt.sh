# Sourced by the other scripts: derives this worktree's id (APP_DESIGN §8.9).
TOPLEVEL="$(git rev-parse --show-toplevel)"
WT_ID="${WT_ID:-$(printf '%s' "$TOPLEVEL" | shasum | cut -c1-8)}"
