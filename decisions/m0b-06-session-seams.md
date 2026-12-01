# m0b-06: where the local door splits into packages

**Context.** AM1 §3 names a session layer (handshake, auth, principal, subscriptions, back-pressure) and a dispatcher (catalogue op → authz → handler), and §5.1 lists four doors that must share them.

**Decision.**
- `internal/server` is the door: socket, HTTP upgrade, peer check, subprotocol check. It adapts coder/websocket to `session.Conn` (Read, Write, Ping, Close(code), Abort) and enforces max_frame itself (`SetReadLimit(-1)` plus a limited reader) so an oversize frame closes with 4413, not the library's 1009.
- `internal/protocol/session` knows nothing about WebSocket: handshake, heartbeat, in-flight requests, `$/cancel`, subscriptions, send queue and close codes, all with `time` timers so `testing/synctest` drives them. The door hands over an already authenticated `gen.Principal`; the hello's `auth.kind` must match the door's (`peer` locally).
- `internal/protocol/dispatch` owns the params codec, so it can read `_meta` (org/repo target, `deadline_ms`) and a subscription's `topic` before the handler, and authorise both the op's and the topic's permission (m0b-05 handoff). Rule 5 (human-only ops) is checked by the dispatcher itself, before the `Authorizer`. The principal type parameter of `gen.Handlers` is `*gen.Principal`.
- The JSON-RPC envelope is hand-written in session (`envelope.go`), not generated: ids must be non-empty strings, `jsonrpc` must be "2.0", a client response is malformed (the server sends no requests yet).

**Why.** The hosted and LAN doors (later) reuse session and dispatch unchanged; only the door and its `Authorizer` differ. Keeping WebSocket out of session made every time-based rule testable with a fake `Conn`.

**Revisit if** the server starts sending requests (AI job offers, AM1 §5.7): the envelope must then accept responses and route them.
