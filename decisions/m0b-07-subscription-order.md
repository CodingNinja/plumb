# m0b-07: subscribe results are applied in wire order

**Context.** plumbd numbers subscriptions per connection (`sub-1`, `sub-2`, …), so after a reconnect a new subscription can get the same id as a resumed one from the old session. The daemon writes `sub.reset` for the resumed ids right after the welcome and starts a topic's events only after its subscribe result (decisions/m0b-06-subscriptions.md). If the client mapped a subscribe result when the awaiting task resumed, that task could run after later notifications had been handled, so a reset of old `sub-1` could hit the new `sub-1`, or the new sub's first events could arrive unmapped.

**Decision.** `PlumbSession.subscribe(_:tag:)` puts its result on the same ordered `inbound` stream as the notifications (`.subscribed(tag:result)`), and `PlumbClient` installs the id mapping and yields the snapshot from that stream. Notifications for ids it does not know are dropped. Each subscription checks that `seq` rises by one; a gap unsubscribes and resubscribes from the last cursor, which yields a fresh `.snapshot`. Raw `client.api.subscribe` calls bypass all this; use `client.subscribe`.

**Why.** One ordered stream makes the order on the wire the order of effects, with no stash or timing assumptions.

**Revisit if** the daemon makes sub ids unique per principal or across sessions; the ordering still holds then, but the collision case goes away.
