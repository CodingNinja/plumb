# m6a-03: session seams (bound op sets per mode, topic sources)

**Context.** AM1 §12 S25: a mode selects components; the session layer (m0b-06) hard-coded its handlers and the two topics. Demo mode (and later the hosted server) must serve its own op set and topics through the same session and dispatcher (S16).

**Decision.**
- `session.Config.Ops` (method -> `gen.Handler`) is applied with `dispatch.Dispatcher.Override` in method order after the session's own handlers. A method outside the catalogue stays method-not-found (the dispatcher checks the catalogue first), and welcome `ops[]` lists only bound methods (`Allowed`). dispatch is unchanged.
- `session.Config.Topics` (topic -> `TopicSource`) adds or replaces sources; system.ticks and account.changes are built-in sources with unchanged behaviour (all 28 m0b-06 transcripts pass unchanged). A nil source withdraws a built-in. A catalogue topic without a source answers plumb_code `unavailable` (`error.topic_unavailable`, details.topic), not invalid params.
- `TopicSource.Subscribe(ctx, *TopicRequest) (*TopicStream, error)`; the stream holds Snapshot, Cursor, `Run(ctx, *Sink)` and `Release()`. The source is called without the session lock (snapshots may be slow); the subscription limit and the closing check run before and again after. Run starts only after the subscribe result is queued (m0b-06 guarantee); the session numbers events (`seq` from 1 in the Sink, so encoding happens outside the lock) and the source chooses cursors. Release runs exactly once when the subscription ends, after Run returned if Run started, so a source can free a bus listener safely.
- `Sink.Emit` reports false once the subscription ended (unsubscribe, overflow reset); `Sink.Reset(reason)` lets a source end it (for example invalidated).
- `hello.resume` still answers `sub.reset cursor_expired` for every entry: a resume entry carries no topic params, so no source could rebuild the subscription. Replay belongs to subscribe-with-cursor: `TopicRequest.Cursor` reaches the source, which may emit the missed events first from Run.
- `session.Config.Features` becomes welcome `features[]`.

**Why.** One session and dispatcher for every mode; the mode chooses components (S25) and the handlers stay transport-free (S16). Release-after-Run avoids a source freeing state its producer still reads.

**Revisit if** a resume protocol revision adds topic params to resume entries (then hello.resume can ask the source to replay), or a topic needs server-pushed snapshots larger than one frame (streams, AM1 5.2).
