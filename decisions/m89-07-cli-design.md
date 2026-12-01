# m89-07: how the command line talks to Plumb

- The CLI is a plumb.v1 client (internal/cli). It says hello as client `plumb-cli`, not `plumb-mcp`, so the local door keeps the owner's rights (adding a repository needs `repo:admin`; the MCP bridge is lowered to read-only).
- Default socket: `--socket`, `$PLUMB_SOCKET`, else `<data dir>/run/plumb.sock` (data dir: `$PLUMB_DATA_DIR`, else `~/Library/Application Support/Plumb`), the same rule plumbd and plumb-hook use.
- Exit codes follow APP_DESIGN 12.5 (1 findings, 2 usage, 3 Plumb unavailable, 4 not allowed). `plumb doctor` exits 1 when it finds a problem.
- `hooks install` writes user scope (`~/.claude/settings.json`), shows a line diff first, asks y/N (or `--yes`), refuses invalid JSON, writes atomically. Entries are recognised by the command's base name `plumb-hook`, so uninstall removes only Plumb's.
- `hooks install --pre-push` follows 12.5 (refuses an existing hook or core.hooksPath and prints the line to add) but runs `plumb check --fail-on never`, without `--base @{push}`, because `--base` is not built (see handoff).
- Spec delta: `plumb install` is an addition (creates the ~/.local/bin links from the binaries beside it, i.e. Contents/Helpers) so the app, Homebrew or a user can all make the links the same way.
- Commands whose ops m89-05 adds (docs-for, impl-for, impact, context, authoritative) answer "not built yet: m89-05" and exit 3.
