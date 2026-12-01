# m0b-06: how the conformance transcripts run

**Context.** The card asks for golden transcripts replayed by a test client, and for every time-based behaviour to be tested with `testing/synctest`.

**Decision.** `core/tests/conformance` replays `testdata/*.jsonl` (format in the package doc) through the real stack (package server's `http.Server`, coder/websocket on both ends, package session) over `net.Pipe` inside a synctest bubble. The fake clock makes timeouts, heartbeats and tick timestamps exact (`at_ms` checks the fake time; the bubble's clock starts at 2000-01-01T00:00:00Z). Frames are compared as JSON values, so member order does not matter. The session id generator is injected (`ses_test`). One real Unix socket test (cmd/plumbd) covers the door itself: modes 0700/0600, a handshake and ping, shutdown with 4503 and socket removal. Transcripts were written by hand; the error messages in them were copied from observed output and checked to be the intended wording.

**Why.** net.Pipe blocks durably inside the bubble, so the full stack runs on fake time; a real socket would leave goroutines in non-durable network waits and the clock would never advance.

**Revisit if** a future coder/websocket or net/http version starts goroutines that outlive the connection (the bubble would then report a leak), or when the Swift client (m0b-07) can replay the same files.
