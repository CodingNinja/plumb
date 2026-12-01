# gf-02: a mention of something that never existed is "not built yet"

Report: design/plans/greenfield-detection-report.md, D2 and WP2.

## What was decided while building

1. **One history answer per run.** `indexer/derive/gone.go` `goneHistory` walks the tip's first-parent history once
   per `Runner.Run` (cached on `Env.gone`, set and cleared by `Run`) for every unresolved link of every snapshot
   document, instruction files included. integrity, validity, freshness and instrules all read it; no engine walks
   history itself. Outside a run (an engine driven directly by a test) each call walks again.
2. **The wanted set takes any link kind** with `missing_file` and a resolved target, so a real Markdown link in an
   instruction file is looked up (instrules sets `Ref.Gone` from `integrity.Deleted`).
3. **Rows 5 and 6 of the WP0 table include CLAUDE.md.** The fixture's CLAUDE.md names the really deleted
   `docs/old/setup.md` (that is row 3's dead reference), so under D2 it is `evidence_broken` and `needs_review`
   like the spec. Exempting instruction files from validity is not part of WP2. The test asserts "exactly the
   documents that name the deleted file". Asked the architect (question #2); no answer, default taken.
4. **Singular wording of the card's summary.** The report gives a singular title only. With one target the
   summary says "It is not in the repository, and it never was. If it is planned, ... once it is created. If it is
   a mistake, ..." instead of "None of them ...". The fix prompt also gets the report's "and N more" when there
   are more than five targets.
5. **Evidence key** is the report's: the file's content id plus the sorted targets. A card therefore gets a new
   fingerprint whenever the instruction file is edited, not only when the list changes.
6. **Versions.** integrity keeps engine version 1 (no output change). validity: rule `validity@2`, engine 2.
   freshness: `freshness@4`, `staleness.freshness@4`, engine 2. instrules: `instructions.dead_reference@2`, new
   `instructions.not_built_yet@1`, engine 2. Fingerprints hash the rule name without its version, so triage
   states carry over.
