# m0b-07: what the client does when a connection ends

**Context.** AM1 5.3 gives the back-off (0.5 s doubling to 30 s, with jitter) and the close codes; 5.5 gives resume. It does not say which codes end the client or what happens to requests in flight.

**Decision.**
- Back-off: attempt n waits `min(0.5 s × 2^(n−1), 30 s)` spread uniformly over ±20%, rounded to whole milliseconds and never above 30 s. Attempts are counted from the last session that opened; a dropped session starts again at attempt 1.
- 4503 (daemon restarting): reconnect at once, no wait (AM1 5.3), then back off as usual if the socket is not back yet.
- 4401, 4403, 4409, or an RPC error to `session.hello`: stop for good (`PlumbConnectionState.stopped`), fail waiting requests and end subscriptions with `PlumbClientError.stopped`. Reconnecting with the same hello cannot succeed. When token auth exists, 4511 should refresh the token before reconnecting; today it reconnects with back-off like the remaining codes (4400, 4408, 4413, 4429, 4500, a drop without a close frame).
- Requests in flight when the connection ends fail with `connectionLost` and are never resent: a write may already have been applied, and the idempotency key (AM1 5.4) is the caller's to reuse. New requests wait for the next session (they start the client if needed) and honour task cancellation; a cancelled in-flight request sends `$/cancel`.
- Heartbeat: the client also pings every 20 s and drops the connection after two missed pongs, like the daemon.
- Resume: the next `hello` carries `resume {session_id, subscriptions: [{sub, topic, cursor}]}` for every subscription that had a daemon id. The old ids stay mapped until the daemon either replays under them or sends `sub.reset`; on a reset the client yields `.reset(reason)`, resubscribes from its last cursor and yields the new `.snapshot`. Subscriptions without a daemon id are subscribed afresh after the welcome.

**Why.** Fatal codes are the ones only a person or a new build can fix; retrying them would spin forever. Not resending keeps writes safe without the client guessing.

**Revisit if** token or OIDC auth lands (4511 refresh), or a daemon starts replaying resumed subscriptions (the code already accepts that; add a test then).
