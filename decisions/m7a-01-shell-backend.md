# m7a-01: ShellBackend shape and reset semantics

**Context.** Every shell model reads and writes through one seam that has a live implementation (PlumbClient to plumbd) and a fixture one (the committed fixtures-demo answers). Wire types must come only from the generated PlumbClient code (S17), and writes need one idempotency key per intent (AM1 §5.4).

**Decision.**
- `ShellBackend: Sendable` has one `async throws` method per shell op, taking and returning the generated params and result types (`reposList(ReposListParams) -> ReposListResult`, ..., `documentsAnnotate`). Mirroring PlumbV1Client keeps the live backend a pass-through and lets the fixture backend match by method + params.
- The caller owns the idempotency key: it builds write params with `WriteMetaFactory.newWrite(repoID:)` once per intent and reuses those params only to retry the same intent. The backend stamps a fresh `trace_id` per request (`stamped(_:)`, `read(_:)`), so a retry is a new request of the same intent (S50).
- Every failure is a `ShellError` (plumb_code, message_key, retryable, details). `copy` gives one catalog sentence per plumb_code (plus client keys for connection lost, stopped and protocol faults); areas may add message_key-specific copy in their own catalog. A JSON-RPC fault without `data` maps to invalid_params (-32602) or unavailable, never retryable.
- `subscribe(ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error>` (not async, so a model can start iterating synchronously). `ShellTopic` covers the six shell topics: repos, reposSummary(Scope), indexProgress(repo?), today(repo?), agentsActivity(repo?), notifications.
- `ShellTopicUpdate` = `.snapshot(TopicSnapshot)` | `.event(EventData)` | `.reset(SubResetReason)`. Seq, cursors and resume stay inside the backend (PlumbClient already resubscribes from the cursor). **Reset means: keep showing the current state, apply no event, and replace (never merge) with the next snapshot.** A seq gap is reported the same way.

**Why.** Merging after a reset can resurrect removed items or double counts; replace-only is the one rule every model can follow. Keeping cursors out of the models keeps stream ids opaque (S22).

**Revisit if** a topic's snapshot is too large to resend (stream ids), or an op needs an argument the generated params cannot carry.
