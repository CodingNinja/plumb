# m6a-01: gap refetch sends unsubscribe, then subscribe, in that order

Date: 2026-11-25 (lead, while unblocking m6a-01)

**Context.** On a `sub.event` sequence gap, `PlumbClient` ended the old server subscription and bound a new one as
two independent Tasks, so the daemon could see `subscribe` before `unsubscribe`. `PlumbClientFakeServerTests`
gapRefetch expects unsubscribe first and failed in 2 of 4 runs under load.

**Decision.** One Task: `PlumbSession.sendIgnoringReply` writes the `unsubscribe` frame (no reply slot, so the reply is
dropped when it arrives), then `bind` sends the new `subscribe`. Frames on one connection are written in that order.
The unsubscribe reply is not awaited: a lost reply would otherwise stall the refetch (the fake server never answers it).

**Consequence.** Wire order on a gap refetch is always unsubscribe, then subscribe. An unsubscribe error is not seen
by the client; the old subscription is already forgotten locally, and the daemon ends it when the session ends.
