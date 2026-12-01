# m0b-07: our own RFC 6455 framing over NWConnection (the V59 fallback)

**Context.** AM1 §7 planned `NWProtocolWebSocket` over `NWEndpoint.unix(path:)`. The spike (decisions/verify/V59.md) showed that combination never sends a byte: the connection goes `preparing` → `waiting(ECONNABORTED)`. The same options over a `ws://` URL endpoint send a correct upgrade, and a plain `NWConnection` to the Unix socket works.

**Decision.**
- `Transport/` implements the client half of RFC 6455 itself: the opening handshake (`WebSocketHandshake`, `Sec-WebSocket-Accept` via CryptoKit `Insecure.SHA1`), masked client frames, server frame decoding with fragmentation and control frames (`WebSocketFrame.swift`), and a `WebSocketConnection` actor that answers pings and the peer's close itself.
- It runs on a `ByteStream` protocol; `NWByteStream` wraps `NWConnection` (`.unix(path:)` with `.tcp` parameters). A connection that goes to `waiting` fails at once, because the client owns retrying.
- The request is `GET /v1/ws`, `Host: localhost`, subprotocol `plumb.v1+json`, no `permessage-deflate` (AM1 5.2: none on the Unix socket). The response must be 101 with the right accept value and the same subprotocol.
- Limits: a message may be at most `PlumbProtocol.maxTextFrameBytes` (1 MiB); larger closes with 1009, other violations with 1002 (RFC 6455 §7.4.1), and the reader reports the connection closed.

**Why.** It is about 600 lines with no dependency, unit-tested against the RFC examples, and the same code will run over a TLS `NWConnection` for the LAN door, so there is one WebSocket implementation for every door instead of two.

**Revisit if** a later OS lets `NWProtocolWebSocket` run over a Unix endpoint (rerun the spike in V59.md), or the LAN door needs `permessage-deflate` (add it to this layer, or use `NWProtocolWebSocket` over TLS there).
