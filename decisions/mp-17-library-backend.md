# mp-17: how the Documents and Timeline reads and topics join ShellBackend

**Context.** The card gives `ShellBackend` two reads (`documents.list`, `timeline.list`) and two topics (`documents.list`, `repo.changes`). Test doubles in other areas (MenuBarTestBackend, TriageTestSupport, TodayTestSupport) conform to `ShellBackend` and are outside this task's scope. The committed demo exports (`fixtures-demo/responses/shell`) hold no documents.list or timeline.list call.

**Decision.**
1. `ShellBackend` gains `documentsList` and `timelineList`; `ShellTopic` gains `.documentsList(Scope)` and `.repoChanges(Scope)` (Core/, granted by the lead). `Backend/ShellBackend+Library.swift` gives both reads a protocol-extension default that throws `unavailable`, so older doubles compile and answer honestly.
2. `documentsList` follows `next_cursor` to the end (limit 200 per page): the Documents table wants every row. `timelineList` does NOT follow the cursor: it returns one page and the Timeline model asks for the next one (history is unbounded; S9). This is the one list op where the backend does not merge pages, said in the protocol's doc comment.
3. `FixtureShellBackend` gets `stubDocuments` and `stubTimeline` (answers and topic snapshots); an unstubbed call falls back to the exports and records a missing fixture. The real-daemon behaviour is covered by `ShellBackendDemoTests`-style tests against `plumbd -mode demo` and by the Real suite.
4. Documents and Timeline are routed in `ShellWindowRoot` by destination, not through `WindowDestinationKind`: both stay `.scaffold(milestone)` there (no inspector, no list column), so the existing routing tests and toolbar chrome are unchanged. M7b/M7c replace the two hosts.

**Why.** Smallest change that keeps every other area compiling; paging where the data is unbounded and merging where the table needs all rows.

**Revisit if** M7c needs the whole history at once (then merge in the backend too) or a second screen needs the Timeline.
