# m5-07: the claims adapter (eng_claims.go)

## Context
M3b does not persist claim candidates or label occurrences. The markdown adapter's Output carries Claims but drops markdown/claims' Labels and the InSpeculationSection flag. Adoption of epistemic labels is repository-wide.

## Decision
- Claims come from Env.Extractor.Output(...).Claims for each dirty snapshot document (a full run: all). claim_key uses the snapshot document's uid. Rows are replaced per (content, doc).
- Eligibility: snapshot_documents.intent in §10.9's list (architecture, specification, api_reference, guide_setup, readme, agent_instructions, decision, investigation) and English (doc_language "", und, en, en-*). Other documents get their rows replaced by none when dirty.
- Speculation sections: from Output.Sections, a section headed Hypothesis/Speculation or nested under one; only an investigation's claims become speculative (assertion_source section).
- Labels: the bytes of every English Markdown document are scanned (parse + markdown/claims.Extract, only when the bytes contain an upper-case lexicon word). Entries are cached per content oid in a bounded process cache (50k entries), so an incremental run rescans only new contents. A label applies to a claim inside its sentence, its list item or its table row (same section and start line). Adopted labels override the lexicon (engines/epistemic.Apply).
- The vocabulary is written only by the default snapshot (it belongs to the repository); other snapshots apply the stored one. When the adopted set (label=maps_to) changes, every document carrying a non-stray label is re-derived as well as the dirty set.
- A doc whose content is not readable keeps its rows. Claims beyond store.MaxDocClaims are dropped with a warning. A claim with no masked value gets value_signature EmptySignature (U+001F), since the column must be non-empty.
- Writes go in units of 256 documents per ClaimStore.Update.

## Why
No re-implementation of M3a's extraction and no migration (S42): labels are re-derived from bytes because the adapter output does not hold them.

## Revisit if
The markdown adapter's Output gains the label occurrences (then drop the second parse), or the full-run label scan shows up in the M12 perf pass (persist per-content label counts: a lead decision, migration + S42 tag).
