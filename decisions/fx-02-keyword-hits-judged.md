# fx-02: keyword watch hits need a judge, and the engine now has a place for one

Status: accepted (2026-11-29)

## Why
fq-05 (c0e9fdf6) decided that a keyword match alone is never a finding: it is a finding only when it is text added
after the decision AND a judge names the decision's sentence the text contradicts (`tripwires.Judged`). The tripwires
derive engine never called `Judged`, so the running app makes no keyword-watch findings, and six derive tests and
integration row 9 (the Dagster hit) still described the old rule and failed.

## What this ticket does
- `derive.NewTripwiresEngine(judge)` gives the engine an optional judge; the engine calls `tripwires.Judged` with the
  decisions' own sentences (title, decided, rationale, consequences). The registered engine has no judge, so
  nothing changes in the app today: keyword hits are dropped. Package, import and path hits need no judge.
- The seam is a constructor, not a field of `Env`, so the pipeline and the other engines are untouched.
- Wiring the real model in is a follow-up (conductor is filing it).

## Tests changed, and why (the rule changed on purpose, per fq-05)
- Integration row 9 runs with a fake judge that confirms only the line naming Dagster, so a wrong hit still fails.
- The per-decision cap test now uses three path watches (a path hit needs no judge); the cap itself is unchanged.
- Determinism, path-glob evidence and design-note tests use a package watch instead of a keyword watch.
- The common-word and empty-blob tests now say: with no judge, a keyword (or symbol) hit makes no finding.
- New: a keyword watch makes no finding without a judge (what the app does today).
