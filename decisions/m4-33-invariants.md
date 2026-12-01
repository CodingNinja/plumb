# m4-33: invariants #1, #8, #12, #15

Context: the four invariants as tests over the real pipeline (m4env).

Decisions:
- Rebuild-identity defects fixed at the source, in the L1 dump (store/records/index/dump.go): the repository id is
  allocated at registration, so two cold builds differ in it; the dump writes the constant "repo" and the provisional
  document placeholders hash the origin path only (an index file holds one repository). The "view" inside a
  relationship's encoded evidence_ref carried the absolute worktree path ("worktree:/private/var/..."), so an index at
  another path dumped differently; it is made relative like the view columns.
- "Delete the ledger" is a third cold build in a fresh data dir with no ledger seed (an empty ledger). L1 equals the
  seeded build's L1.
- #12: the orphan rules exempt session_notes (m4-32), and the directory docs/notes/ classifies as session_notes, so
  docs/notes/a.md carries decision-record headings (Context/Decision/Consequences), which outweigh the directory cue
  (ties go to Decision in intent.Order), keeping it an orphan. The suppression is a raw ledger insert (the ledger seed
  format has no suppressions), written by an m4env Options.Seed hook; Options.Prepare edits the Sandbox copy (the
  two docs are committed so they are in the default snapshot).

Why: PO 2026-11-26: L1 byte-identical, L2 the same findings.

Revisit if: the intent engine reads stored frontmatter (see handoff: engines expect a flat map, the store holds
doc.Frontmatter {format, range, fields}); then #12's a.md can use frontmatter instead of headings.
