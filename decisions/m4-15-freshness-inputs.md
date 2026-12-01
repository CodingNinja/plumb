# m4-15: freshness@3 inputs, explanation and goldens

## Context
§10.6 fixes the formula, but several inputs are not spelled out for the data M3b and the landed M4 engines store, and
the spec's explanation JSON is illustrative (`evidence` row ids, a one-entry `top`, `monitoring`).

## Decisions
- **Missing vs broken.** refs (links@1) writes edges only for resolved links, so missing dependencies come from
  link_resolutions: `missing_symbol` and `missing_file` of a path mention or of an explicit link to a non-document
  target (no .md/.markdown/.mdx/.rst/.adoc/.txt extension) are missing **direct** dependencies (P_missing);
  `missing_file` of an explicit link to a document is a broken link and `missing_anchor` a broken anchor (P_links).
  A dependency is never both. A link edge whose file the snapshot no longer has, or a symbol the tip's code_symbols do
  not hold, is missing too. Lockfile entries are weighted 1.0 and counted as direct when missing.
- **Unknown** = no dependency (present or missing) and no internal link or mention (external links do not count).
- **Baseline.** Newest human (`Ledger.Human()`), judged, whole-document verification (claim_key and section_anchor
  NULL) whose commit is in the tip's ancestry, walked in the index (`Index.Commit` parents, at most 20,000 commits);
  else `last_changed_commit_id`; else creation (`documents.created_time`, else the first-seen time). Age from a
  verification is measured from its `at`; drift from its commit.
- **Drift range** = the tip's first-parent chain down to the baseline commit (or, when that commit is not on the
  chain, to the first commit older than it), at most 10,000 commits, walked once per run and shared by all
  documents. Renames are not followed (drift is per current path). Lines at b = tip `contents.line_count` −
  added + deleted (0 when the tip content has no row, so the 20-line floor applies). A change without numstat
  (partial clone, binary) makes the file δ = 0.5; the note says "partial clone" when `repositories.is_partial_clone`.
- **Symbols.** Baseline symbols are those of the oldest in-range change's old blob; unchanged file ⇒ δ 0; file added
  after b or symbol absent at b ⇒ signature changed (1.0); old blob never parsed (`source_parses` missing) ⇒ the
  file's drift, with the note "symbols at the baseline were never extracted".
- **Facts / config keys** have no stored value at the baseline outside a lockfile, so only lockfile entries score them
  (equal 0, changed 1, absent ⇒ missing); an edge to a config key without a lockfile value is listed in
  `not_considered`. Lockfile literal/doc/api_op/dependency entries are listed in `not_considered` (validity checks
  them). (No doc → config_key/fact edges exist yet: decisions/m4-16-gaps.md.)
- **lifecycle_judged** has no reader in ScoreReader, so the adapter computes it as §8.6 defines it: the newest human
  doc override's lifecycle (or superseded when it names a successor), else `lifecycle_base`. Freshness never reads
  lifecycle_final. The exempting finding state is the newest human state of fingerprint
  (staleness.freshness, doc uid, "freshness"); companion and agent states never exempt.
- **P_related:** documents linked by a links@1 doc → doc edge either way; changed share = sections (keyed by section
  path, body_sha256 compared, whole-document section ignored when there are others) differing between the linked
  document's content at b (its newest revision at or before b) and now, over the union of both. A document created
  after b counts as unchanged; one whose old content has no sections stored is listed in `not_considered`.
- **Future commits (§10.17):** when the baseline is dated more than 1 day after as_of, P_age measures t from the
  newest earlier change of the document that is not; each skipped change is counted
  (`baseline.ignored_future_commits` and the age detail). t is clamped at 0.
- **Explanation JSON** follows §10.6's shape with json/v2 Deterministic: `score` (null when unknown/exempt), `band`,
  `rule`, `baseline` {kind, commit (7 chars), date, age_days (1 decimal), ignored_future_commits}, `reason` (unknown /
  exempt only), `signals` (churn when D has a present dependency; missing, links, related when they cost points; age
  always), `not_considered` (always the semantic line first), `validity` (echoed when the validity engine wrote it).
  Points show one decimal, two below one point (27.4, 0.94); the score uses the unrounded sum. `top` lists up to 3
  drifted dependencies. `evidence` lists evidence row ids only when the caller has them: the adapter has none (S8:
  row ids never leave the store), so it is absent in stored explanations; the worked-example golden passes them in.
  `monitoring` is omitted until M5's decay statistics exist.
- **Spec reads.** The spec declares the columns it truly reads, including snapshot_documents.intent/lifecycle_base
  (intent engine, m4-17) and doc_scores.validity (validity engine, m4-24). Until those land, `engine.Validate` over
  the whole catalogue reports ErrUnwritten for them; the spec test validates with stand-in writers. The engine does
  not declare doc_scores.explanation, which the store merges per engine under "freshness" (m4-09), so that column
  has no single writer.
- **Goldens** live in engines/freshness/testdata. The pure package may not touch the file system (enginepurity), so
  the golden tests are in indexer/derive (eng_freshness_golden_test.go, `-update` rewrites them). The ten telltale
  goldens are hand-built inputs modelled on ten telltale documents across intents: the fixture-driven inputs need
  intent (m4-17), validity (m4-24) and the pipeline wiring (m4-13), none landed yet.

## Revisit if
The store exposes evidence ids or lifecycle_judged; a config adapter stores fact values per commit; M5 adds the
monitoring sentence; the fixture-driven goldens become possible after m4-13/m4-17/m4-24.
