# m6a-03: demo fixture export format (read by the Swift FixtureReaderBackend, M6b)

**Context.** The clients' daemon-free tests replay the demo's answers from files. The files must be exactly what plumbd -mode demo sends, deterministic, and kept current.

**Decision.** `host.Export` runs real sessions (in-process Conn, the session's own encoder) and returns these files under `fixtures-demo/`; `hosttest.Export(t, spec, cfg, areas...)` runs it inside a synctest bubble and, with `-update`, replaces `responses/<area>/` and `events/<area>/`, otherwise fails naming the first missing, stale or extra file. Areas wire it as `go test ./internal/demo/<area> -run TestExport -update`.

- `responses/<area>/index.json` (format 1, two-space indent):
  `{"format": 1, "area": "<area>", "calls": [{"method": "<method>", "params": {…}, "outcome": "result" | "error", "file": "<method>/<name>.json"}]}`
  `params` is the request's params **without `_meta`**, canonicalised (RFC 8785 member order; the file may re-indent it). A reader finds an answer by method plus structural JSON equality of params (minus `_meta`); do not compare strings. Each (method, params) appears once; calls run in the declared order on one fresh host, so a later call sees earlier writes.
- `responses/<area>/<method>/<name>.json`: one compact JSON value and a newline: the response's `result` member, or its `error` object (`{code, message, data?}`), exactly as on the wire. `<name>` is the area's chosen name or the first 12 hex digits of SHA-256 of the canonical params.
- `events/<area>/<topic>/<name>.jsonl`: line 1 is the subscribe result (`{sub, topic, cursor, snapshot}`), then the first N `sub.event` params (`{sub, seq, cursor, kind, data}`), one compact JSON object per line. Each run gets a fresh host whose demo clock starts at as_of on the bubble's fake clock, with the demo timer at `cfg.Events` (default 2 s), after optional scripted calls sent right after the subscribe result.

**Why.** Recording through the session guarantees "exactly as on the wire"; canonical params without `_meta` make lookups independent of trace ids and idempotency keys; one directory per area keeps m6a-04 and m6a-05 from touching each other's files.

**Revisit if** a fixture needs answers that differ only by `_meta` (for example by repo_id in `_meta`), or a client needs events past a reset (format 2).
