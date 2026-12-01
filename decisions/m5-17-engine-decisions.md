# m5-17: decisions engine

## Context
§10.10: decisions from ADRs, trailers, comments, headings and commit patterns, merged deterministically, with assumptions, dates from git and an effective basis after the ledger's accepted registrations.

## Decision
- Pure package `engines/decisions`: `Merge` (same subsystem, an unknown one matches any; token Jaccard >= 0.6; one candidate links to or touches the other; transitive; pairs found through link targets, never quadratic), `Assumptions`/`Recheck` (cue words because|since|given|assum*|until|as long as; checkable tokens are backticked spans, paths, versions; evidence id `<ref>@<hash>`), `ApplySupersession`, `EffectiveRows`, `Findings` (decision.assumption_changed@1, inferred).
- Two adapters: `decisions` (L1, `eng_decisions.go`: decisions/decision_options/knowledge_visibility) and `decisions_effective` (L2, `eng_decisions_effective.go`: decision_effective plus the assumption candidates).
- Content decisions: adapters' output through Env.Extractor, per content oid, replaced per content. Source files are read for the markers DECISION/ADR/WHY first; only a hit is extracted. Cold count and time past 1,000 files or 30 s log `PERF-WARN decisions.source_comment_extraction` (warning only).
- Commit decisions: the commit-messages adapter is called directly on the index's commit subject/body/trailers (it makes no git call). The scan is windowed: newest 200,000 commits per run (warning when reached). Visibility per snapshot is reachability from its tip over that window, stopping when every decision commit is found.
- Merge across sources: a commit decision that folds into a content decision is dropped (content rows stay as written); among commit decisions only the winner stays, dated with the earliest git date. Content-to-content merging across documents is not done (per-content replace would fight it).
- Dates: git blame of the quoted lines at the snapshot tip (newest commit among them), only for clean files, at most 2,000 per run; without a blamer the date stays as written in the source, else unknown. Commit decisions use the commit's git date.
- Assumption state at write time is holds (every token resolved to a file's content oid in the snapshot) or unknown; the L2 engine re-checks stored evidence against the current snapshot and emits assumption_changed for changed or vanished evidence. Only file paths resolve to evidence in v1.
- decision_effective: a human-accepted registration (Human() ledger view) turns an attested decision judged with the accepted status; observed or inferred decisions are never judged. Written for the default snapshot only (the table is repository-wide).

## Why
Keeps engines pure and bounded for repositories with millions of commits; avoids a migration (no new columns).

## Revisit if
M8 writes agent decision rows (SourceAgent) with their own replace; the subsystems engine (m5-16) fills subsystem_key (then Merge's subsystem test becomes effective); a commit window of 200,000 proves too small or too slow in the M12 performance pass.
