# pf-06: the heartbeat during a forced reindex

Ticket pf-06, 2026-11-29. Decision: [decisions/pf-06-heartbeat-counts-activity.md](../../decisions/pf-06-heartbeat-counts-activity.md).

## Method

A throwaway probe (kept in `.build/pf-06/hbprobe`, not committed; it reuses the read bench's client) starts plumbd
on a fresh APFS clone of the read-bench snapshot (20261129T013832Z, fish-mfd), keeps one session open like the app,
forces a deep reindex (`repos.reconcile deep`, retried until accepted), and fires a burst of 40 concurrent reads
(`repos.list` and `documents.list` limit 200) every 3 s. That is more than `max_inflight` (32), so back-pressure
and rate limiting really happen. It also pings plumbd once a second and records the round trip. At the end it
counts `two heartbeat pongs missed` in the copy's plumbd.log. The installed plumbd and its data dir were not
touched.

## Results (20 minutes each, forced reindex running)

| Run | plumbd | Load (1 min, at end) | Drops in plumbd.log | Ping round trip p50 / p99 / max | Pings failed |
|---|---|---|---|---|---|
| before | fdd9d47a (master) | 27.1 | **0** | 0 / 47 / 139 ms (1193 pings) | 0 |
| after | 10f3c3d8 (this ticket) | 35.6 | **0** | 2 / 86 / 137 ms (1179 pings) | 0 |

During the after run the reindex published two snapshots (22:42, 22:52), and the repository still showed as
indexing when the run ended. **a2 holds:** no `two heartbeat pongs missed` over 20 minutes of forced reindex.

An earlier after attempt is not counted: its first reindex request was refused as rate-limited by the burst, so
the probe now starts the reindex before the load. That attempt did log one late pong, which shows what the new log
line is for:

    heartbeat pong was slow client="plumb-readbench 0 (macos)" ping_wait=6.175s last_frame_in=9.485s
    last_frame_out=9.484s inflight=32 unsent_responses=0

All 32 requests were in flight and nothing had moved in either direction for 9.5 s. The pong took 6.2 s even though
the read loop was free (no unsent answers). That points to plumbd's CPU being starved on a loaded machine, not to
the pong queueing behind an answer.

## What this does and does not show

- **The 20-minute soak does not reproduce the 38 drops.** The before run had 0 drops too, at today's load
  (pf-03's lower indexing priority is already on master). All 38 drops in the real plumbd.log are from 2026-11-28
  (05:56 to 19:27), while `cold_documents` runs took up to an hour (3.6 M ms). There were none on 11-29, through
  the same kind of indexing.
- That log line had no client name or reason, so the 11-28 drops cannot be traced to a client now. From this
  ticket on, the drop line and two new lines (`heartbeat pong was slow`, `heartbeat pong missed while the peer was
  active; keeping the connection`) say which client it was, how long the ping waited, when the peer last sent or
  took a frame, and how many requests and unsent answers there were.
- **Evidence for the fix:** `TestHeartbeatKeepsAnActivePeerWhosePongsAreLate` drops the client before this change
  and keeps it after. In that test every pong is missing while the client sends a request every 10 s for five
  minutes. Once the client falls silent it is still dropped within two heartbeats.

## Follow-up found (outside this ticket's scope)

A slow-reading client (the probe paused 2 s after each message, 6 minutes, same load) lost its connection in both
the before and the after builds. It did not go through the heartbeat: 0 heartbeat drops in either log, and the
client saw "plumbd closed the connection" and then broken pipes. The likely path is coder/websocket's fixed 5 s
timeout for writing a control frame. When the reader answers the client's own ping while a large answer holds the
write lock, that timeout fails the read, and the session ends as "connection closed". The fix belongs in
`internal/server` (the `wsConn` adapter, or how answers are written), not in the session. Sent to the conductor.
