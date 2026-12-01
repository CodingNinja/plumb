# lead-41: apply V1 scope audit list (A) to the M4 and M5 plans

Date: 2026-11-26. Source: `design/plans/V1-SCOPE-AUDIT.md` section 3 list (A). Principle approved by the PO:
"v1 is the funding-round app; over-engineer in v2". Plans only: APP_DESIGN, AM1 and BUILD_PROMPT are not touched
(the spec wording goes to the PO separately; the plan spec citations that quote "byte-identical rebuild" are left as
quotes of the spec).

## Context
M4 and M5 plans still carried 14 and 6 review flags, byte-identical L2 dumps, a health-metrics engine and a separate
M5 eval task. Task states when this was applied (board data.json and git log master): landed m4-01, m4-02, m4-04;
doing m4-03, m4-05; ready m4-07..m4-12; the rest waiting; M5 only m5-01 ready.

## Applied
- **A1 reviews.** M4 `review` false on m4-07, m4-08, m4-09, m4-11, m4-31. Now true on m4-01, m4-02, m4-04 (already
  landed, untouched), m4-03 (in progress), m4-06, m4-10, m4-13, m4-14, m4-28. M5 false on m5-03, m5-04, m5-05, m5-33;
  true only on m5-01, m5-02. Plan notes[9] (speed rules) of both plans reworded.
- **A2 L2 = same findings.** m4-31 (dumper: L1 byte for byte, L2 = a sorted findings summary, no row-by-row L2 dump,
  no review), m4-33 (title and invariant #1 notes), M4 acceptance TestInvariant1Rebuildable, M4 notes (byte-identical
  rule), m4-06, m4-13, m4-28 notes, m5-33 (title, notes, no review) and M5 acceptance wording. The "every table in
  one list" test gets a third list, "L2 compared through the findings summary", so it stays green.
- **A5 AsOf.** One v1-lean note in each plan's notes plus a sentence in m4-06, m4-11, m4-13, m5-32 and m5-33:
  no new callers of `ledgerview.AsOf` before v1.1; the day-boundary `as_of` stays. m4-04 (landed) and m4-03 (in
  progress) are not edited.
- **A6 health metrics.** m5-29 deleted. Removed from m5-35's deps, scope and title (TestM5Health), from m5-36's scope,
  from M5's acceptance, title and notes, and from the engines list. **Moved to M13 #6 (Quality Report)**; the record
  is in M5 notes (the new "v1 lean changes" note). The `health_reports` table, its ViewStore methods in m5-05 and its
  dump row stay as an empty seam (cheap, and M13 #6 fills it): no engine writes it in v1.
- **A11 merge m5-34 into m5-35.** m5-35 is now "M5 eval suites and fixture checks": union of title, spec and scope
  (`backend/tests/eval/m5/*` added), deps of both minus m5-29 and m5-34, both notes (eval suites first, then fix
  defects at the source). m5-34 deleted; references fixed in M5 notes (test ownership, out-of-scope list, critical path)
  and m5-10. Ids m5-29 and m5-34 are not reused. m5-35 stays size L, hard.
- **A4, A7, A8, A9, A10, A12** (and A2, A5, A6 as rules): added as a "v1 lean rules (PO 2026-11-26)" section in
  `design/plans/PLANNING-BRIEF.md` so future planners (M7b+, MP, M8, M9, M12) apply them.

## Skipped, with reasons
- **A3 (m4-05 real SQLite, no fakes): card left as is.** m4-05 is in progress and its harness is already written the
  other way: `.worktrees/m4-05/backend/internal/indexer/derive/derivetest/` has in-memory fakes of the Graph, Score and
  Finding stores (graph.go, scores.go, findings.go) plus tests for them. The audit says "unless already written", so
  the card keeps the fakes. Contract suites in m4-08..m4-11 still check the real SQLite stores, and the card already
  says the contract wins if they disagree.
- **A11 fold m4-07 into m4-03: not done.** m4-03 (engine framework) is in progress (board state `doing`), so its scope
  is not changed under it. m4-07 (purity lint) stays a separate task; only its review flag was removed (A1).
- **Landed or in-flight tasks not changed:** m4-01, m4-02, m4-04 (landed), m4-03 and m4-05 (in progress).
- Spec edits (APP_DESIGN §10.0, §15.3 #1, §16 M4, §16 M5, BUILD_PROMPT M4, AM1 M12 row): out of scope here.

## Revisit if
The PO reverses the "same findings" rule for L2, or health metrics are wanted in v1 (re-add as an M5 task).
