# m6a-01: handler areas, binding, and the checker rules that come with them

**Context.** M6a adds 28 ops that the demo host serves now and real engines later, while m6a-03 changes the session layer at the same time and builds on `gen.Handlers`, `gen.Bind` and the dispatcher. A single growing `Handlers` interface would force every implementation (the standalone daemon, tests) to stub every op, and stubs would answer fake success.

**Decision.**
- Every method and topic declares `x-area`: `session`, `system`, `account` (the m0b-05 ops), `shell` (M7a: repos, scopes, Today, findings, judgments, annotations), `reader` (M6: documents, claims, code, refutations) or `demo` (demo-control ops).
- `Handlers[P]` and `Bind` are unchanged in signature and content: they cover the session, system and account requests only. Each other area gets `<Area>Handlers[P]` and `Bind<Area>(h) map[string]Handler[P]` (`ShellHandlers`/`BindShell`, `ReaderHandlers`/`BindReader`, `DemoHandlers`/`BindDemo`), with the same decode-then-validate contract. A host binds an area by passing its map entries to `Dispatcher.Override`.
- `OpSpec.Area` and `TopicSpec.Area` (type `gen.Area`, constants `AreaShell`, …) let hosts and the coverage test (m6a-06) iterate one area.
- Dispatch needed no code change: `Allowed` already lists only bound methods, and `Call` answers method-not-found for a catalogue method without a handler. A new test pins both, and that a human-only write bound through `Override` still refuses an agent. Standalone plumbd's ops[] and the conformance goldens are unchanged.
- Checker rules (each with a failing test case in cmd/plumb-protogen/main_test.go):
  - every method and topic has `x-area`; a method on `x-topic` returns exactly the topic's snapshot type;
  - app-area ops are client requests; a read is `repo:read` and its result has the required `_meta` (ResultMeta); a write is `x-idempotent` and its last param is the **required** `_meta` of type `WriteMeta` (RequestMeta with `idempotency_key` required, minLength 1; the checker keeps the two in step); write permissions (`repo:triage`, `repo:maintain`, `repo:admin`, `org:admin`) imply `x-idempotent`; rule 5/10 checks stay (`repo:triage` ⇒ `x-human-only`; human-only ⇒ no `x-mcp-tool`);
  - demo ops are idempotent writes and never `x-visibility public`;
  - S9: a result member marked `x-page-items` (one per result, only on method results) requires an optional string `cursor`, an optional integer `limit` with minimum 0 (0 = default) and a maximum, and an optional `next_cursor`; an app-area op with cursor or limit must return a page;
  - S21: event kinds are `<noun>.<verb>…​.v<N>` and have a schema;
  - a type may not contain itself through inline members only; a cycle through a union marks the union `Indirect` (Swift `indirect enum`).
- Generator additions used by the catalogue: `type: number` (Go float64, Swift Double, TS number); `minItems`/`maxItems` on arrays (Go Validate); camelCase verbs in method names (`findings.setState` → `FindingsSetState`, `findingsSetState`); an optional integer with a positive minimum validates only when present (zero is absent, `omitzero`).
- Topic and EventKind enums are still hand-listed next to x-topics (the "four edits" gotcha); deriving them would make Topic.json not a standalone schema, which is not cheap. The loader still names any partial edit.

**Why.** Separate interfaces let m6a-04 and m6a-05 implement their areas side by side, keep the standalone daemon honest (no fake success for unbuilt ops), and keep m6a-03's build green.

**Revisit if** a host needs to serve one area partially (then bind per method from the area map, as today), or MP serves areas from separate processes (the area is already in the op table).
