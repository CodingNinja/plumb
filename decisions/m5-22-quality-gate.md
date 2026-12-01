# m5-22: quality gate choices

Context: APP_DESIGN §10.11 gate; engines/gate is pure, query/gate.go reads.

Decisions:
- S = changed paths with a known source language, not tests (adapters/tests.IsTestPath), not lockfiles, not linguist-generated. D = paths with a doc extension (md, mdx, markdown, rst, adoc, txt) or a document in the snapshot.
- Generated: the caller's `Generated` func, else the root `.gitattributes` of the worktree (simple globs, last rule wins). A range without a worktree has no generated filter (no tree walk: scale).
- Lifecycle: `snapshot_documents.lifecycle_base` is read; the judged `lifecycle_final` (needs_review) has no store reader yet, so needs_review docs show their base lifecycle. Revisit when a reader exists.
- Acknowledgement: any `Docs-Not-Needed` trailer among the first 5000 commits of the range, `SessionReason`, or `UserNoDocsNeeded`.
- A warn returns a candidate (subject: first undocumented doc, evidence: location per implicating source file, max 20); the caller decides whether to store it.
Revisit-if: a lifecycle_final reader or a per-commit changed-file index lands.
