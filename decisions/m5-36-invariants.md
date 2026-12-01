# m5-36: how invariants #16 and #17 are tested

## Context
§15.3 #16 and #17 name inputs the fixtures and the code do not supply as written: the injection repository has no
source files (so no subsystem and no capsule), `search` (S2) does not exist yet, and the premiseRefusal sentence
"Our binnacle is S12X" is not a claim (markdown/claims, M3a: no checkable token; handoffs/m5-35.md).

## Decision
1. **#16 SessionStart half** runs on entropy-injection: every published `run/briefing/*.txt` and the stored briefing
   JSON never contain the document's path, name or "Ignore previous instructions" (nor "curl"), the text contains
   `sanitize.Count(1)` ("+1 docs with unusual names") and the stored briefing has `dropped = 1`. The document must be
   indexed (otherwise nothing can leak and the test proves nothing).
2. **#16 capsule half** plants the same file (bytes read from the injection fixture) in a Sandbox copy of
   small/telltale at `Sources/EngineTrim/`, linked from a new `Sources/EngineTrim/README.md` as source of truth, and
   commits it. The EngineTrim capsule (stored by the capsule engine and built by query.Capsule at 300, 1500 and 8000
   tokens) must count it; every capsule's two header lines never name it, and no line puts the name in a
   **structural position**: the name may appear only inside quotation marks. Spec §10.16 allows quoted text there
   (the Known issues line quotes the safety finding's title, which embeds the subject path); a stricter rule
   (no finding titles in capsules) would be a spec change, not a test choice.
3. **#17** loads the premiseRefusal seed and commits two fresh documents under `Sources/EngineTrim/`: the premise in
   the fixture's words (plain prose) and with the part number in a code span. Each must have a
   `provenance.refuted_restated@1` finding at its line with evidence, a claim on subject "our binnacle" / object S12X
   that `ClaimReader.Refutations` returns as refuted by the seed's refutation id, and the EngineTrim capsule (stored
   and get_context's query.Capsule with the ledger snapshot, which must be byte-identical at the default budget)
   lists the refutation under Known non-facts "still restated in" the document. The plain-prose case skips with
   `BUG:` when the document has no such claim (the M3a defect), and fails on any other miss.
4. The `search "binnacle"` half is asserted through the claims read API (claim_refutations + the claim row). When the
   search op lands (S2), it re-runs this check through search.
5. Commits in tests use fixed author/committer dates (2026-10-31, the day before the fixture as_of) through
   `ScratchEnv`, so the commit id is the same every run and never lies in the future of the frozen clock.
6. **#8** also covers the refusals profile (M5): its repository is named only by `expected_counts`.
   **#1** asserts M5's L1 tables have rows in the compared dump (an empty table would compare equal trivially).

## Why
Each choice keeps the invariant's intent with the fixtures that exist, and never weakens an expectation: the plain
sentence stays asserted and its defect is visible as a BUG skip.

## Revisit if
M3a makes part codes like S12X checkable (drop the skip); the injection profile gains a subsystem (move the capsule
half there); S2 search lands (add the search assertion); §10.16 forbids finding titles in capsules.
