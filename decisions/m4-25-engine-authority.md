# m4-25: authority score choices

## Context
APP_DESIGN §10.7 gives the formula; the card adds P2 (repository declarations beat ledger overrides) and says the
explanation must name every term. Several words in the formula need a concrete reading.

## Decisions
- **P2.** A ledger override (pin or supersession) is ignored when the document declares a frontmatter `status` and its
  last content change is later than the override's `at`. The explanation then carries a `ledger_pin` term with 0 points
  and the text "overridden by the repository". Lifecycle caps from the repository (`lifecycle_base`) always apply, as
  they are repository declarations. A pin made after the declaration wins again.
- **Pins.** Only `source_of_truth` (100) and `not_authoritative` (0) change the score; `working_notes` and `historical`
  only drive labels (m4-27). A pin is applied after both caps and before the clamp.
- **Ledger supersession.** A human `doc_overrides` row with `superseded_by_doc_id` caps its own document; a row with
  `supersedes_doc_id` caps the named document. The latest `at` is used. Only human rows are read (Snapshot.Human()).
- **Path terms** look at directory names only (not the file name), case-insensitively; the archive group is checked
  before the scratch group and only one applies (the formula's `|`).
- **Version-family loser** is read from the families.version@1 edge evidence (`Detail.Role == superseded`), never
  recomputed.
- **Inbound** counts distinct other documents with a links@1 doc-to-doc edge; **root-linked** means one of them is in
  the root set (refs.Roots through islandRoots; navigation entries are not persisted in M4, see m4-16-gaps).
- **Human last change** = the last-change commit is stored and its L1 `agent_kind` is empty. The L2
  `commit_attribution` table is empty until M8, so it is not read yet; when M8 fills it the adapter adds it here.
  An unknown commit gives no term.
- **Freshness term** only when doc_scores.freshness is set (not exempt, not unknown).
- **Gate** applies for any stance other than `current` (including `mixed`), as the formula says "stance != current".
- **Terms in the explanation**: each term has name, signed points (2 decimals) and a detail; caps, the gate, pins and
  the clamp appear as terms whose points are the change they made, so the points always add up to the score.
- Doc ids in the ledger are the doc uids; aliases (renamed documents) are the reattach pass's job, not repeated here.

## Revisit if
M8 fills commit_attribution; navigation roots are persisted; the topics engine (m4-27) needs the terms in another shape.
