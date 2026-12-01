# m6b-16: ReaderSession intents and secondary data

## Context
The inspector, the Verify and Record-as-refuted sheets, the popovers and the Thread (m6b-17 to m6b-19) need the session to speak the write ops and to load secondary data without opening the reading surface to background changes.

## Decisions
1. **Intents live on `ReaderSession`; secondary data on `ReaderPanels`.** `session.panels` is a new object per opened document (nil when closed). It holds paged loaders (`PagedLoader<Item, Info>`: cursor + limit, never offsets, a version token that turns a mid-read content change into `stale_snapshot`), the Lock tab's `verification`, cached claim and finding cards, and peek caches. Nothing loads when a document opens.
2. **One idempotency key per intent** (`IntentKeys`). The key is made from the intent's own content (doc, commit, ids, note...). A retry after an unknown outcome (connection lost, deadline, unavailable, rate limited, cancelled, or `retryable`) sends the same key; success or a definite refusal (forbidden, conflict, invalid) forgets it, so the next attempt is a new intent. Every write also sets `_meta.repo_id` (the dispatcher authorises against it).
3. **User judgments apply at once.** After a Verify, a refutation, a finding action or an undo the session refetches overlays and shows them immediately (a user action, unlike background changes, which stay staged). The result of a Verify sets validity, the seal (`provenance.verified`), `tab_counts.lock` and the Lock tab's lockfile from the `VerifyResult`, and bumps `panels.baselineGeneration` (the section diff loaders reset: the baseline moved).
4. **Validity on the subscription is not the reading surface.** `receive(detail:)` now merges header, clocks, provenance, counts and meta into `detail` immediately even when the same update also changes banners, content, empty, mode limit or read problem; those stay staged.
5. **Findings.** Still true / It's wrong now / Describes v1 map to `verified_correct` / `confirmed` / `historical` (the catalogue's ClaimActionMapping; a claim action uses its own mapping and its finding). `findings.setState` carries `expected_evidence_hash` from the cached `findings.get`; a conflict is shown as "Finding changed. Review again." and the cached card is dropped. The fix prompt is `findings.get.fix_prompt`, never built here.
6. **Undo** is `judgments.undo` while `undo_until` (or no limit) is after the injected clock; after it, `undoLastJudgment()` sends nothing and returns false. Only the last judgment is undoable.
7. **Peeks:** `blob_unavailable` is `PeekState.notAvailable` (a sentence, not an error); other failures are `.failed` and are asked again next time. Doc peeks are documents.get of the target.
8. **Left out:** nothing the card lists is missing from M6a. documents.annotate and today.ack are not reader intents here.

## Why
A keyed intent makes a double click and a retry safe without client state beyond one dictionary. Keeping panels per document means a new document cannot show the last one's rows.

## Revisit if
- plumbd gives writes a stable client-supplied intent id: the key could be derived instead of stored.
- The inspector needs more than the last judgment to undo: make `lastJudgment` a stack.
