# df-01: Dogfood tooling removed

PO, 2026-11-29: "Remove that dogfood thing, plumb is fully built not being dogfooded anymore", then "yes remove the dogfood tooling too".
Removed: the Makefile dogfood block (`dogfood-up`, `dogfood-status`, `dogfood-down`, every `DOGFOOD_*` variable and the probe), `docs/dogfood-mcp.md`, `.mcp.json.disabled` and `.claude/plumb-hooks.disabled.json`; PROGRESS.md, design/BUILD_PROMPT.md and the finish plan now say dogfooding was dropped (fp-12, fp-21 and fp-22 cancelled).
Kept: `accept-m8a` and `TestLiveDogfood`, the product's live check of the MCP bridge on a fresh clone (not dogfooding); handoffs/, other decisions/, the finish audit, other plan files and APP_DESIGN.md.
Still open: three messages in Go code (`backend/internal/mcp/bridge.go`, `backend/internal/service/knowledge/**`) still say `make dogfood-up` until ticket df-02 lands.
Why: Plumb is no longer run on its own repository, so tooling for that only misleads.
