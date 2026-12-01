# m0b-09: the hook writes the spool itself, with waivers for repowrite

**Context.** The repowrite analyzer allows file writes only in internal/store, internal/spool and internal/datadir. The hook appends spool lines, and must not link the store (a test checks `go list -deps`). internal/spool does not exist yet and is outside this task's scope.

**Decision.** `internal/hook/spool.go` writes the line (one O_APPEND write, 0600 file, 0700 dir, under 64 KiB, UTC-dated file, format `{"v":1,"t":<ms>,"event":<raw>}` as the Swift hook) with two `//plumblint:ignore repowrite` waivers. When internal/spool is created (the plumbd ingester), move the writer there only if that package stays free of store and SQLite imports; otherwise keep it here and share the line format through a constant test.

**Why.** Pulling in a package that imports the store would put SQLite into a process spawned on every tool call.

**Revisit if** internal/spool is created light enough to import.
