# m3b-02: Lineage rules (engines/lineage)

## Context
APP_DESIGN §10.2 gives the lineage rules in one paragraph; the engine has to turn them into exact, deterministic
definitions. Pure package `backend/internal/engines/lineage`: `Detect(commits, mode, signals) Result`.

## Decision
- **Sources.** An `R` entry is a link `via=git_rename`, `reason=renamed`, similarity = git score / 100. A `C` entry is a
  `Copy` (new doc + DERIVED_FROM), never a link and never a heuristic candidate. `T` is treated as `M`.
  A `D` carries its blob in `OldBlob` (`Blob` accepted when `OldBlob` is empty).
- **Window.** A deleted entry in commit i and an added entry in commit j (either order, i == j allowed) may pair when
  the span `|i-j|+1` is at most 3 consecutive commits of the input (first-parent order, as given) and every commit in the
  span has the same non-empty author email (case-insensitive) OR the same agent kind that is `Valid()` and not `Unknown`.
  Within one commit no author check is needed. Commit order is semantic, so the input order is never re-sorted; changes
  within a commit may come in any order.
- **MinHash J estimate.** `J = equal positions / 128` over the two 128-value signatures; both must have exactly 128
  values. `J >= 0.30` is exactly `equal >= 39` (integer test, no float rounding). Similarity reported is that ratio
  (also for H1/stem links when both signatures exist, else 0).
- **Reasons, in order.** `minhash` (J >= 0.30), else `same_h1` (identical, non-empty, trimmed-nothing exact H1), else
  `stem`.
- **Stem normaliser.** Lower-case base name without extension; ISO dates (`\d{4}-\d{2}-\d{2}`) and `(\d+)` are removed,
  then split on `[-_. ]+` and every token in `{new, old, final, latest, updated, revised, draft, wip, copy, backup,
  v\d+, \d{8}}` is dropped; rest joined by `-`. Two paths match when the directory (case-folded) is equal, the stems are
  equal and non-empty, and one side's raw base name equals that stem (the bare name), per §10.5 "B's stem equals A's stem
  minus a version token". `arch.md` pairs with `arch-final-v2.md`, but sibling versions (`arch-v2` / `arch-v3`,
  `arch-final` / `arch-draft`) do not pair on stem alone.
- **Matching.** One-to-one and greedy: candidates sorted by J (equal count) descending, then reason rank (minhash,
  same_h1, stem), then deleted path, added path, deleted commit, added commit. Same-path pairs are never candidates.
- **Order of phases.** git R/C, then case-only OID pairs (paths equal under `strings.EqualFold`, equal blob oid,
  `git_rename`, similarity 1, both modes, window rule applies), then in `PartialClone` mode any A/D with equal blob oid
  (`git_rename`, similarity 1; signals ignored, no heuristic), or in `Normal` mode the heuristic over what is left.
  OID phases prefer the closest commits, then path order.
- **Output.** `Link.Commit` is the later commit of the pair. Links and copies are sorted by input commit position,
  then target path/blob, then source path/blob.

## Why
Every rule is spec text made testable; integer thresholds and total tie-break orders make the output byte-identical for
any ordering of changes inside a commit. Equal-oid in Normal mode is left to git (-M50% reports it as R) and, across
commits, to J = 1.0.

## Revisit if
Real histories show missed renames between version siblings (loosen the stem rule), or the heuristic needs a cap on very large
commits (the all-pairs MinHash scan inside a window is quadratic; it early-exits after ~90 mismatches per pair).
