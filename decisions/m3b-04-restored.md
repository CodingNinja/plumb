# m3b-04: when a re-add is a restore

Context: a path deleted on the default chain and added again later can be the same document coming back (a revert, an accidental delete) or a new one reusing the name. revisions.change has `restored` for the first.

Decision: an add at path P with no lineage link of its own is `restored` (same uid, a new `document_paths` row via add, `prev_content_oid` = the blob it was deleted with) when the re-added blob equals ANY blob the doc had on the default chain while it lived, searching the docs deleted at P newest first. Only exact-blob comebacks are restored with the real lineage input: m3b-02 never pairs same-path candidates (`decisions/m3b-02-lineage-rules.md`), so an EDITED comeback at the same path is a new doc until lineage pairs same-path links. The engine still treats a same-path link as `restored`, as defensive handling that is unreachable today. Otherwise the add is a new doc with its own d_. The same rule gives a snapshot add its default identity back (diverges `added`).

Why: blob equality is exact and cheap and needs no content signals (works in partial clones). Treating every same-path re-add as the same doc would merge unrelated documents (a deleted TODO.md and a new one years later).

Revisit if: users report comebacks split into two docs (make lineage pair same-path re-adds).
