# m0b-06: which close code for which failure

**Context.** AM1 §5.3 lists the codes but not every mapping.

**Decision.**
- The peer check and the subprotocol check run after the WebSocket upgrade, so the client always gets a code: peer of another uid 4403, unreadable peer credentials 4401, subprotocol missing or other than `plumb.v1+json` 4409. Peer first, so a stranger learns nothing else.
- First message not a `session.hello` request (another method, or hello as a notification): 4401. Hello params invalid: a -32602 error response, then 4400. `want.ops_version` not `plumb.v1.<minor>`: 4409 (any v1 minor is accepted). `auth.kind` other than the door's: 4401.
- Malformed frame after the handshake (not JSON, duplicate member, invalid UTF-8, `jsonrpc` not "2.0", non-string or empty id, params not an object, a response from the client, any binary frame): 4400. Over 1 MiB: 4413 (exactly 1 MiB is read).
- Shutdown: 4503, also before the hello.
- Two missed pongs: the connection is dropped without a close frame (no catalogue code fits, and the peer is presumably gone). A failed write drops it the same way.
- Queued frames (for example the hello error response) are flushed before the close frame, for at most 5 s.

**Why.** Each case needs one answer that clients (m0b-07, m0b-09) can rely on; the golden transcripts pin them.

**Revisit if** the catalogue gains a heartbeat-timeout code, or clients need a JSON-RPC parse error (-32700) instead of 4400.
