# m0b-06: subscription, reset and back-pressure semantics

**Context.** AM1 §5.5 describes snapshot then deltas, resume and a bounded send queue, but leaves the details.

**Decision.**
- Sub ids are per connection (`sub-1`, `sub-2`, …). The producer starts only after the subscribe result is queued, so no event precedes the snapshot.
- `sub.reset` ends the subscription on the server: to continue, the client subscribes again (the new result is the refetched snapshot).
- Back-pressure: the send queue holds at most 1,000 events or 8 MiB of events per connection (responses are bounded separately: max_inflight limits running handlers, so the session also counts queued responses the writer has not sent, and while that count reaches max_inflight it stops taking frames until the writer drains, so a client that does not read cannot grow the queue; control notifications are few). An event that does not fit resets its own subscription with reason `overflow`: its queued events are dropped and `sub.reset` takes their place in the queue, so the reset is never stuck behind them. Other subscriptions and requests carry on.
- Unsubscribe drops the subscription's queued events before the result is sent, so no event follows the result.
- No topic retains history yet. `hello.resume` therefore answers every listed subscription with `sub.reset {reason: cursor_expired}` after the welcome. A `subscribe` with a cursor returns a fresh snapshot (cursor "0") and replays nothing: the snapshot is the current state, so there is no gap to report.
- system.ticks counts per subscription from 1 (`seq` = `cursor` = `tick`), `at` from the injected clock. account.changes sends its snapshot and no events (the v1 Account never changes).
- At most 64 subscriptions per connection (welcome `limits.max_subscriptions`); more is `rate_limited`. Rate limiting is not implemented on the local door, so `limits.rate_per_second` is -1.

**Why.** A reset that ends the subscription has one meaning for clients; dropping the lagging subscription's own events keeps the queue bounded without punishing the others.

**Revisit if** a topic with retained history (repo.changes, M2) arrives: subscribe-with-cursor and resume must then replay from the cursor when it is still retained.
