# m7a-09: triage key semantics the spec leaves open

**Context.** APP_DESIGN 4.5.3 / 4.7 / 4.8 list the keys and menu items; the task card fixes most mappings. These choices were left open.

**Decisions.**
- *Focus moves at the key press, before the answer.* So a fast second key never judges the same card twice. Writes are serialized in key order (`TriageController.idle()` waits for them). A conflict or failure puts focus back on the judged card and changes nothing; the model changes only through `today.item.removed.v1` and friends. The next card is the one after the last acted-on card; after the last card, the one before.
- *E opens the reason field; ⌥E and ⇧⌥E judge at once.* The Judge menu reads "Intentional Exception… E" (ellipsis: a field) and "Intentional for Whole Document ⌥E" (none). An empty reason sends no `reason`.
- *expected_evidence_hash* comes from the `findings.get` detail the card loaded (?, P, or a conflict refetch); `TodayItem` carries no hash, and loading every detail before each key would add a read per judgment. Without a loaded detail none is sent.
- *Type-to-select.* Letters that triage does not consume (not a triage key, not listed in `quick_actions`, or keys inert) count as typed into the list; a second within 1 s starts type-select, which lasts until 1 s after the last letter, as does the list's own type-select callback (`listDidTypeSelect()`). The first letter of a prefix that is also a triage key still acts when a card has focus.
- *Batch.* ⇧↓/⇧↑ move a cursor over the items of the anchor's kind in display order; items of other kinds in between are skipped, never selected. `findings.setState` and `today.ack` go in chunks of 200 ids, each with its own idempotency key; annotations go one per item. P, doc-level V and Mark superseded by… act on one item only.
- *Mark the doc Historical* after H is offered only when the judged items share one subject document that is not already Historical; it is sent without `item_id` (the item already left).
- *Mark superseded by…* offers the documents named by the item's peeks and evidence document chips, never the subject itself (marking a document superseded by itself is meaningless). With none it is absent.
- *Archive candidate* sends no `reason`: the reason "session artifact" is ledger wording the daemon owns; the UI never sends English text.
- *Done line* counts every item that left through this controller (a batch counts each) and the seconds from the first to the latest judgment of the run, on the injected clock.

**Revisit if** usability testing shows the optimistic focus confusing on a conflict, or the protocol adds `evidence_hash` to `TodayItem` (then send it always).
