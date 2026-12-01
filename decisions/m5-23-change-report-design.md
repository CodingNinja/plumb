# m5-23: change report design

Context: card asks for section alignment, rewrite ratio, entity deltas, headline, cached per (old oid, new oid, rule version).

Decision:
- Engine `engines/changereport` is pure (Align, Build, Report.JSON). Alignment passes in order: equal path (n-th of equal paths), equal anchor + level, equal body hash + level, then SimHash Hamming <= 10 on the same level (closest first; skipped when leftover pairs exceed 250k so nothing is quadratic). Equal body_sha256 = unchanged; a moved/renamed section carries body_changed.
- Rewrite ratio = (words of added + removed sections + both sides of modified sections) / (old words + new words), clamped to [0, 1].
- Claim identity is sha256(masked text) (doc uid omitted: both versions are one doc); a change is the same key with a new value_signature.
- query.ChangeReport takes an OutputSource (the pipeline's derive.Extractor) in the request because query.Deps has no adapter selector; M8 wiring passes it. Report lists are bounded to 200; Counts keep full numbers.
- Line diffs are not stored (on demand only); timeline rows are M7c's.

Why: Spec §4.5.12 Facts tab; S10 bounds; L1 content-addressed cache.
Revisit if: Deps gains a Selector/Extractor (drop the request field), or the golden pairs from telltale history change thresholds.
