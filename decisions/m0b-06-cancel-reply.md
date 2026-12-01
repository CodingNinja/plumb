# m0b-06: what a cancelled request answers

**Context.** AM1 §5.4 adds `$/cancel {id}` as in LSP but the catalogue has no "cancelled" plumb_code, and JSON-RPC requires every request to get a response.

**Decision.** A cancelled request still gets a response: the -32000 application error with plumb_code `deadline_exceeded`, message_key `error.cancelled`, retryable true and `details.reason: "cancelled"`. A deadline from `_meta.deadline_ms` (milliseconds from receipt) answers the same code with message_key `error.deadline_exceeded`. Cancelling an id that is not in flight does nothing.

**Why.** Clients keep one rule (every request resolves) and can tell the two cases apart by message_key without a catalogue change.

**Revisit if** the catalogue adds a `cancelled` plumb_code (a minor-version change).
