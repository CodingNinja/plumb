# b2-12: Agent Context list ops and screen

## Context
b2-11 gave Systems, Decisions, Ideas and Findings a plain table screen. Agent Context was left out: the index holds
directives and instruction stacks, but the daemon did not put a `DirectiveReader` on the repository's index handle.

## Decision
- The daemon's index handle (`indexWithFindings`, daemon/l2findings.go) now also embeds `store.DirectiveReader`
  (`recindex.NewDirectives`, built in `buildReaders`, rebuilt on an index swap like the other readers).
- Two paged read ops in area `knowledge`, beside b2-11's: `directives.list` (optional `agent` filter) and `stacks.list`
  (optional `agent` filter). Implemented in `backend/internal/service/lists/directives.go`. Directive rows carry the
  document path (resolved like idea rows); stack rows carry their entries (path, size, imports, broken imports) inline,
  because a stack is a handful of files.
- Mac: one Agent Context screen with a Rules / What each agent reads switch over two `KnowledgeListModel`s and plain
  tables, using the b2-11 frame, hosts and `Knowledge.xcstrings`.
- Demo daemon (as a patch, `~/plumb-scratch/b2-12-demo-lists.patch`, because backend/internal/demo is outside the task scope): the reader area binds all five knowledge list ops (b2-11's three and these two) to empty valid pages
  (`demo/reader/knowledge.go`), so demo mode shows "nothing found yet" instead of a failure. The demo world has no M5
  knowledge, so there are no demo rows. Only these five methods are bound; the rest of area knowledge stays unserved.

## Not decided here
- Directive filters beyond agent (scope glob), a per-directory stack filter, detail ops: left for the designed screen
  (APP_DESIGN 4.5.8).

## Revisit if
The designed Agent Context screen needs conflicts between directives or per-file detail: add ops beside these.
