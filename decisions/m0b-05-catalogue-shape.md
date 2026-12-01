# m0b-05: how the plumb.v1 catalogue is laid out

**Context.** AM1 5.8 names openrpc.json plus schemas/*.json with per-method `x-` extensions, but leaves open where topics, close codes, framing and the permission vocabulary go, and how much of JSON Schema the generator must handle.

**Decision.**
- Every named type is one file `schemas/<Name>.json` (title = file name). Nested objects are always named. Inline objects are allowed only as maps (`additionalProperties` of string, integer or boolean). A method's params are by-name OpenRPC content descriptors; the generator makes the `<Method>Params` type from them.
- Top-level extensions in openrpc.json: `x-framing` (subprotocol, path, frame and chunk sizes, handshake and heartbeat times, request id type), `x-permissions` (the 6.3 vocabulary plus `none` for session.hello and `principal` for "any authenticated principal, on its own session or account"), `x-close-codes`, and `x-topics` (name, permission, visibility, params, snapshot, and versioned event kinds, seam 21). Error codes are `components.errors`, with `x-data` naming the ErrorData schema.
- Every method must state `x-direction`, `x-permission`, `x-human-only`, `x-idempotent`, `x-stream` and `x-visibility`; a missing one is an error, not a default. `x-topic` on a method names the topic whose snapshot it returns (account.get ↔ account.changes). Every client request ends with the optional `_meta` (RequestMeta). The server sends only notifications.
- The generator accepts a strict subset (listed keywords only) and fails on anything else, so a catalogue edit that a target cannot express fails loudly.
- MCP tools: system.ping (`system_ping`) and account.get (`account_get`). Visibility: account.get and account.changes are `app`, system.ticks is `internal`, the session and subscription methods are `public`.

**Why.** One file per type gives each target a name to use. Missing extensions defaulting to permissive values would be a security bug waiting to happen. A strict subset keeps the generator small (V56).

**Revisit if** a type needs `oneOf` without a tag, string patterns or numeric formats, or if the PO wants a different MCP tool set (it is one line per op).
