# m6b-30: the dev window names its documents by constant doc_uid

Context: the catalogue has no op that lists documents (reposList, scopesList, todayList and findingsList only). Swift must not read files, and the dev window needs a document list now.

Decision (lead answer, 2026-11-25): `DevReaderModel.demoDocumentUIDs` holds six demo doc_uids (READER_ELEMENTS, LONG_DOC, README, SETUP, architecture, CLAUDE.md), copied once from fixtures-demo/responses/reader/index.json. Titles come over the wire with documents.get; the repo id comes from repos.list (first repo), scope is the default branch. The window opens only in Debug builds with `-PlumbDevReader <socket>` (WindowGroup with `.defaultLaunchBehavior(.suppressed)` without the flag, because `if` inside a Scene body crashes the compiler diagnostics).

Why: smallest thing that lets the PO click through the real reader before m6b-27.

Revisit if: a documents.list op exists (M7b Documents screen), or m6b-27 lands (it deletes Sources/DevReader).
