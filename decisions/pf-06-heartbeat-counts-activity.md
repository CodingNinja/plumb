# pf-06: the heartbeat drops only a peer that has gone silent

Date: 2026-11-29. Ticket pf-06. Code: `backend/internal/protocol/session/session.go` (`heartbeat`).

## Decision

AM1 §5.3 says "WebSocket ping every 20 s; two missed pongs close the connection". A ping now counts as **missed**
only when the peer was silent for the ping's whole wait: it sent no frame, and none of our frames finished being
written to it. A late pong from a peer that is sending requests or reading our answers resets the count, as a pong
would.

## Why

The heartbeat is there to find a peer that is gone: one that is not reading, not writing, or whose socket is dead.
A pong can be late while this side is busy and the peer is fine:

- coder/websocket sends the ping, and the pong for the app's own ping, through the same write lock as the answers.
  While a large answer (up to 1 MB) is going to a client the machine is starving, the ping cannot get onto the wire
  within its 5 s control-frame timeout. That counts as a miss even though the client is busy reading our answer.
- coder/websocket only reads a pong while the session's read loop is inside `Read`. The read loop stops reading
  while `max_inflight` answers are waiting to be written (AM1 §5.5 back-pressure), so a pong that has arrived
  waits behind the answers ahead of it.
- On a loaded machine, either side can be starved for tens of seconds (the brief's 11-28 log:
  `cold_documents` up to 3.6 M ms while the swarm ran).

In each case the app lost plumbd, reconnected and refetched, which made a busy machine busier. A frame from the
peer, or a write the peer takes, is a stronger sign of life than a pong. gRPC keepalive and HTTP/2 implementations
work the same way: they only need a ping answer when nothing else has come from the peer.

## What stays the same

- A peer that stops reading and sending still misses two pongs and is dropped after about 60 s, as before
  (`TestHeartbeatDropsAfterTwoMissedPongs` is unchanged).
- Back-pressure is unchanged: while `max_inflight` answers wait unsent, no more requests are taken. A peer that
  never reads soon stops being counted as active, because its requests are no longer read.
- The log line `two heartbeat pongs missed; dropping the connection` keeps its wording.

## Diagnosis in the log

So that a late pong in the field can be explained, three INFO lines now say which client it was, how long the ping
waited, when the peer last sent a frame and last took one, and how many requests and unsent answers the
connection had:

- `heartbeat pong was slow`: the round trip took 5 s or more.
- `heartbeat pong missed while the peer was active; keeping the connection`
- `two heartbeat pongs missed; dropping the connection`

## Spec note (for PO approval)

AM1 §5.3 should read: "WebSocket ping every 20 s; two pongs missed in a row, with no other frame from the peer and
none taken by it in between, close the connection." The edit to AM1 is left for the PO: AM1 is outside this
ticket's scope.
