# m6b-06: ReaderSession shape, staging and errors

## Context
The reader needs one model per open document that follows documents.get, documents.render and documents.overlays, lives on the documents.detail subscription, and never moves the reading surface in the background (APP_DESIGN 5.9).

## Decisions
1. **State is a discriminant, data is on the session.** `ReaderState` (idle, loading, loaded, emptyFile, deletedSinceIndex(LastIndexedVersion), tooLarge, error(ReaderError, lastIndexed:)) carries no payload beyond what the view needs to choose a screen. `detail`, `document` and `overlays` are separate observed properties, so appending a render page does not republish the state and a view that only draws the banner is not invalidated by a new page. The task card sketched `loaded(meta, RenderDocument)`; the content is the same, split for Observation.
2. **What is staged.** Applied at once: later render pages (they land below the viewport), and header, clocks, provenance and tab counts from document.updated.v1 (they sit outside the reading surface). Staged until `commitPendingUpdates()`: a new content version (detail, every page, overlays fetched together in the background), overlay changes, deleted, and any detail whose banners, content oid, empty flag, mode limit or read problem differ (a banner would push the text). A text size or style change is a user action: it rebuilds from the pages in hand and applies at once, and `layoutGeneration` tells the view to restore the position.
3. **Reading position is a UTF-8 source offset**, saved per (repo, doc) in a `ReadingPositionStore` (UserDefaults by default); a commit and a rebuild return/expose the new rendered offset through `RenderDocument.renderedOffset(forSourceOffset:)`.
4. **Lens and AI.** `claimsLens` shows only claim overlays; `showHypotheses` and `aiAvailable` hide hypothesis-basis overlays (deterministic pins stay). Overlays come from documents.overlays (claims, findings and references in one list), not from separate claims and findings calls.
5. **Errors.** `ReaderError` maps `plumb_code` to a kind and looks `message_key` up in ReaderSession.xcstrings, then the kind's key, then `error.unknown`. The daemon's own message text is never shown. Read problems from documents.get use their own `reader.problem.*` keys with path and short commit; a lost repository wins over the generic read problem.
6. **Time** comes from a small `ReaderClock` protocol in PlumbRender (PlumbRender does not depend on PlumbCore, and Package.swift is the wiring task's), used only for the saved-at stamp of a reading position (S14).
7. **PlumbClientReaderBackend** stamps `_meta.trace_id` on every request and keeps a caller's own id and idempotency key. documents.render answers with the page itself (RenderPage has no stream handle in plumb.v1.1), so there is no S22 stream to follow and PlumbClient's missing binary frames do not matter yet.

## Why
Staging by surface key is the smallest rule that keeps the text still and still lets the inspector stay live. Splitting state and data keeps the Observation graph narrow.

## Revisit if
- documents.render gains a stream handle (S22): the backend must follow it, and PlumbClient needs binary frames first.
- A view needs the claims lens to dim instead of hide: change `visibleOverlays` to return a style, not a filter.
- plumbd gets a log level flag: the demo integration test can then check trace ids in its log (today `demo op` lines are debug-level).
