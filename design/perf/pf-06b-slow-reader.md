# pf-06b: a slow-reading app keeps plumbd while plumbd writes a large answer

Ticket pf-06b, 2026-11-30. Follows [pf-06-heartbeat.md](pf-06-heartbeat.md), which found the drop.

## What went wrong

A client that reads slowly lost its connection with 0 heartbeat drops logged; the client saw "plumbd closed the
connection". The cause is in how plumbd wrote answers, not in the heartbeat:

1. plumbd wrote each answer as one WebSocket frame. coder/websocket holds its write lock for a frame until the
   whole frame has gone onto the socket, which for a large answer means until the client has read nearly all of it.
2. When the client pings plumbd (the app does, and so does the probe), plumbd's reader answers with a pong. The
   library gives that pong a fixed 5 s to get the write lock and reach the wire.
3. If the pong cannot get the lock within 5 s, the library fails the read with that error
   (`failed to write control frame opPong: failed to acquire lock: context deadline exceeded`, captured from a
   real plumbd under the probe below), and the session ends as "connection closed": plumbd drops a client that is
   still reading.

Two things kept the lock busy for that long. One was a large answer in a single frame. The other was a slow client
that stopped reading for more than 5 s, because it was itself waiting: its own pong to plumbd's ping, or a request,
could not be written while plumbd had stopped taking requests (32 answers unsent, AM1 §5.5).

Reproduced first in `TestSlowReaderKeepsTheSessionWhilePlumbdWritesALargeAnswer` (`backend/internal/server`): a 2 MB
answer, read at 64 KB every 200 ms, with a client ping as the answer starts. Before the fix the answer broke off
after 1.6 MB at 5.1 s (`unexpected EOF`); after it the whole 2 MB arrives in 6.5 s, the ping is answered and the
next request on the same session gets its answer.

## The fix (one place: `wsConn` in `internal/server/server.go`)

**A pong that misses the library's 5 s window is skipped, not fatal.** When a read fails only because that pong
could not get the write lock in time, the ping frame has been read in full and nothing was written, so the
connection is intact. `wsConn.Read` logs `pong to the client's ping not sent: plumbd was still writing to a client
that reads slowly; keeping the connection` and reads on. The client misses one pong. Its heartbeat allows that:
the app drops only after two pongs in a row are missed, and any pong resets the count. Before the fix, plumbd
dropped the client instead.

**Large answers go out in fragments.** An answer longer than 32 KB now goes out as one message in 32 KB fragments (RFC 6455 §5.4). The write lock is free
between fragments, so a pong, or plumbd's own heartbeat ping, waits for at most one fragment's worth of the client's
reading instead of the whole answer. Answers of 32 KB or less are written exactly as before. So a client that is still reading gets its pong late,
not never. The bytes the client
gets are identical: every WebSocket client reassembles fragments (coder/websocket's reader, and the app's own
`WebSocketMessageAssembler`, which also accepts a ping or pong between fragments). The websocket library and
SQLite driver are unchanged.

## Before and after (real plumbd, slow-reading client)

Method: pf-06's probe (`.build/pf-06/hbprobe` in the pf-06 worktree, not committed) on a fresh APFS clone of the
read-bench snapshot (fish-mfd), with a forced deep reindex. One session, a burst of 40 reads (`repos.list`,
`documents.list` limit 200) every 3 s, a client ping every second, and a reader that pauses 2 s after every
message. The run script and logs are in `.build/pf-06b/` (not committed). Each run lasted 4 minutes; the runs were
one after another on the same machine. The installed plumbd and its data were not touched.

| Run | plumbd | Load (1 min, at end) | Connection | "plumbd closed the connection" | Client pings ok / sent |
|---|---|---|---|---|---|
| before | master (48c41595) | 43 | lost after 70 s | 4 | 10 / 178 |
| fragments only | first step of this ticket | 31 | lost after 102 s | 16 | 3 / 139 |
| **after** | this ticket | 17 | **kept for 4 min 29 s** | **0** | 24 / 26 |

- After a loss, every later call fails at once on a broken pipe. That is why the before runs count about 2,200
  "calls" and the after run only 120. In the after run all 120 were answered, except 24 that plumbd's
  per-connection limits refused (`too many requests in flight`), as intended.
- After: plumbd logged `pong to the client's ping not sent` twice; the two failed client pings are exactly those.
  The other pongs were slow (p50 1.0 s, max 27 s) because the client reads them only between its 2 s pauses.
- Heartbeat drops (`two heartbeat pongs missed`): 0 in every run. pf-06's activity rule kept plumbd's own
  heartbeat from dropping this client too (`heartbeat pong missed while the peer was active; keeping the
  connection`).
- Load was lower during the after run (17 against 43). The loss is not a load effect: it comes from the mechanism
  above, which the test reproduces on an idle machine, and fragments alone did not prevent it at load 31.

## What this does not change

If a pong did get the write lock but then could not reach the wire within 5 s, because the client's socket stayed
full, the library itself closes the connection. That needs a client that has stopped reading altogether, and it did
not happen in the after run. plumbd's heartbeat drops such a peer after about 60 s anyway. The fix is for a client
that is slow but still reading, which is what the app is when its machine is busy.
