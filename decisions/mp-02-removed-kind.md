# mp-02: topic documents.list uses document.removed.v1, not document.deleted.v1

**Context.** The card says topic documents.list reuses document.deleted.v1. The catalogue checker (S21) requires every event kind to belong to exactly one topic ("event kind ... is used twice").

**Decision.** documents.list declares `document.listed.v1` (upsert a row, data DocumentRow) and `document.removed.v1` (data DocumentDeleted, the same schema documents.detail's `document.deleted.v1` uses). No checker rule was weakened.

**Why.** A kind names one topic's event; sharing one would make subscribers of one topic able to receive the other's semantics.

**Revisit if** the catalogue later allows a kind shared across topics.
