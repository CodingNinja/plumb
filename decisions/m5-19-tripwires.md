# m5-19: tripwire engine shape

Context: §10.10 asks for suggestions plus checks on dependency facts, import lines, docs and proposal texts.

Decision:
- Pure package `engines/tripwires`: `Suggest(Option) []Suggestion` (read API the UI calls: the query layer reads
  `decision_options` rows of rejected/deferred options, calls Suggest per option, nothing is stored until a person
  ticks one into `decision_tripwires`); `Check([]Tripwire, *Sources) []Hit`; `Candidates(hits)` (decision.tripwire_hit@1,
  info, subject = the decision node, evidence key = tripwire|source|path); `PriorMatches(hits)` for `prior_matches`
  and the déjà vu attention source (m5-32).
- Adapter `eng_tripwires.go` checks only snapshot documents (all snapshot docs, only when an enabled tripwire exists).
  Dependency facts and added import lines are NOT in the index (dependencies are adapter entities, not facts rows;
  diffs are not snapshot data), so they are `Sources.Dependencies` / `Sources.Imports` for the on-demand query APIs
  (prior check m5-20, gate m5-22) that hold the diff. "New" dependency = the caller passes only the added ones.
- Subject tokens JSON: array of strings or object of arrays; absent or malformed falls back to the option title.
- Suggestion priority: lexicon package, import path, path glob, keyword (>= 5 chars, stopword-filtered); max 3.
Revisit if: dependency entities become graph nodes (then the adapter can feed them).
