# mp-04: service/live FeedTopic shapes

## Context

The task card sketched `FeedTopic{Snapshot func(ctx, req) (data, cursor), Map func(store.Change) (event, ok),
Key func(params) string}`. Writing it against store.ChangeFeed and session.Sink showed three gaps.

## Decision

- `Snapshot(ctx, req) (gen.TopicSnapshot, error)` returns no cursor: FeedTopic reads the feed's `Head` first and
  then the snapshot, so a change committed in between is in the snapshot and also sent as a delta (deltas carry
  whole objects and are idempotent, as in demo/host's bus). A snapshot reader cannot know a feed cursor itself.
- `Map(ctx, *store.Change) (Event, bool, error)`: turning a change into an event usually reads the store (a document
  row), which needs a context and can fail; an error ends the subscription with `sub.reset invalidated`.
- `Key(params) (Filter, error)` with `Filter{RepoID, ViewID}` instead of a string, because the card asks for repo
  and view filtering; empty fields match all. `Feed(ctx, req)` picks the feed (a repository's index feed).
- Event cursors: the feed returns only the cursor after a page, and cursors are opaque, so the page's last event
  carries the page's end cursor and earlier events the page's start cursor. A resume replays at most one page
  (at least once), never skips.
- Resume: a client cursor the feed still holds is the stream's cursor and Run replays from it; an expired or
  malformed one gets the snapshot result followed by `sub.reset cursor_expired` (the session always answers
  subscribe first). Feed errors later: ErrCursorExpired (compaction, rebuild epoch) -> cursor_expired; others ->
  invalidated. Overflow is the session's: a full send queue makes `Sink.Emit` reset with overflow and return false.
- Wake-ups come only from `ChangeFeed.Wait`.

## Why

Correct ordering without a second cursor scheme; matches AM1 §5.5 and the session's existing back-pressure.

## Revisit if

ChangeFeed exposes a per-change cursor (then each event gets its exact position).
