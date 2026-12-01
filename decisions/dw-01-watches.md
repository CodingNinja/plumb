# dw-01: decision watches (backend)

PO decision (lead-152): every decision is checked from day one. Watches Plumb suggests are on by themselves, say
"Suggested by Plumb", and a person can switch each off or add their own. Documents only for now (code imports are not
indexed yet, the same gap as systems.graph).

## Rules

- **Suggestions are index output, not ledger data.** The tripwires engine (version 2, L2) calls `tripwires.Suggest` for
  the rejected and deferred options of every visible **accepted** decision and stores the result in `decision_watches`
  (index.sqlite migration 0009, one row per snapshot, decision and watch; replaced on every pass). Other statuses get
  none: a proposed, replaced, rejected or deferred decision has no "still holds" to say. A person's own watch works on
  any decision.
- **Stable id.** `w_` + first 8 bytes (hex) of sha256(repo id, decision key, kind, pattern). The same phrase on the
  same decision is always the same watch, so switching a suggested watch off and adding that phrase meet on one
  ledger row. The repo id is in the hash because the ledger keeps every repository's rows under one key.
- **Text** (`DecisionWatch.text`, stored for suggested ones, computed for a person's): "Plumb will tell you if
  postgres starts being used here" (package), "... if something starts importing <path>" (import), "... if a file
  that matches <glob> turns up" (path), "... if “<word>” comes up in a document" (keyword). Patterns are lower case
  as Suggest gives them; no display-case guess is made.
- **The ledger holds only human overrides.** `decision_tripwires` rows: a row whose id is a suggested watch's id is
  that watch's on/off switch (only `enabled` matters); any other row is a watch a person added. Nothing Plumb
  derives is written there.
- **Effective set** = `tripwires.Effective(suggested, overrides)`: each suggested watch is on unless its override is
  off; then the person's own, oldest first, each on as left. The engine checks the ones that are on; hits are still
  `decision.tripwire_hit@1` (info), one per watch and file.
- **Never in the decision's own document.** The ADR names the rejected option by definition, so a watch skips the
  decision's `source_path` (otherwise every decision would hit itself at once).
- **One write op**, `decisions.setWatch` (human only, repo:triage, idempotent, area knowledge): `{repo_id, key,
  on, watch_id | phrase}`. Exactly one of watch_id and phrase. watch_id is any watch from `decisions.get`; phrase
  adds a watch (`FromPhrase`: glob if it has `*`/`?` or ends in `/`, package if in the lexicon, import path if shaped
  like one, else a keyword; lower-cased except globs). It writes one ledger judgment (`JudgmentTx.SetDecisionWatch`,
  kind `decision_watch`, undoable through judgments.undo; target kind `watch`), queues the L2 pass, and returns the
  watch as left. A decision that is not visible in the default snapshot is not_found; an unknown watch_id is
  not_found; a phrase under 2 or over 200 characters, or a ninth watch of the person's own, is invalid_params.
- **Reads.** `decisions.get` returns `watches[]` (id, text, kind, pattern, source suggested|person, on, hit_count,
  hits; suggested first, at most 20). `tripwires` stays as before (ledger rows only) for older clients. `decisions.list`
  `tripwires_set` is the number of watches that are on (suggested not switched off, plus the person's); with 0 on, the
  field is absent and the card says "Not checked yet". `tripwire_hits` is unchanged in meaning.

## Limits and scale

- At most 12 suggested watches per decision (3 per option, deduplicated) and 8 of a person's own: 20, the protocol cap.
- At most 50 hits per decision per snapshot (`MaxHitsPerDecision`), 20 per watch, 5 shown per watch.
- Cost is at index time only: one paged pass over the visible decisions with their options (one query per page), one
  write of the watch rows, one pass over the snapshot's documents. `tripwires.Check` now splits each document into
  words once and looks single-word patterns up in an index, so thousands of watches cost one pass over the text, not
  watches times documents. Phrases and patterns with punctuation are searched document by document. Reads are one
  indexed query for the watches plus the ledger rows, never a scan of documents or commits.
- With no watch on, no document bytes are read.
- The list's hit counts still come from a capped scan (2,000 hit findings). If the scan stops early, each decision on
  the page with no hit counted is asked for itself (one read each), so "Still holds" is never shown for a decision
  with a hit; the count then reads "at least one". Not measured.

## Known gaps and risks (not measured)

- **False alarms.** A rejected option's word (for example "redis") also turns up in design documents that discuss the
  trade-off, so some accepted decisions will read "Something it depends on changed" after the first pass. Keyword
  watches are the noisiest; the lexicon ones are precise. The rate on real repositories is not measured; tune after
  looking at a real index (raise MinKeywordLen, or restrict keywords to documents under the decision's own system).
- **Findings volume.** Each hit is an info finding (`decision.tripwire_hit@1`). The cap above bounds it, but the
  Findings list and Today may show many; whether the attention engine should ignore these is a product call.
- **Documents only.** Dependency facts and added import lines are not indexed, so a "package" or "import" watch
  matches the word in documents. The UI must not say code is checked.
- **Toggle latency.** A switch is in the ledger at once; the hits and the health line update when the L2 pass queued by
  the write finishes (`RefreshL2`). Until then `decisions.get` shows the new `on` with the old hits.
- A ledger row written before this task whose id is not a suggested id and whose phrase equals a suggested watch's is
  treated as the person's own watch (two watches with the same words). No op wrote such rows before.
- The demo area returns `watches: []` and does not bind `decisions.setWatch` (the knowledge area is not served there).
- The `engines/tripwires` package gained `watch.go` (WatchID, WatchText, Derive, FromPhrase, Effective) and
  `Tripwire.ExceptPath`; `Check` was restructured (word index) with the same output order as before.

## Seams

- Dependency and import hits (m5-19, m5-20, m5-22) plug in through `Sources.Dependencies` / `Sources.Imports` as before;
  the effective set will feed them the same way once those facts are indexed.
- Moving the per-watch hit counts into `decision_watches` (written by the same pass) would remove the findings scan
  from the list; the table has room for a `hit_count` column in a later migration.
