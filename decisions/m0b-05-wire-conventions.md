# m0b-05: wire conventions the catalogue fixes

**Context.** AM1 5.2-5.5 and 6.1 give the message shapes but not these details, and m0b-06, m0b-07 and m0b-09 need them settled.

**Decision.**
- JSON-RPC request ids in plumb.v1 are **strings** (`x-framing.request_id`); `$/cancel {id}` takes a string. Our clients are all generated, so no integer ids are needed.
- Optional members are `omitzero` in Go: the zero value means absent (an empty nonce, `interval_ms` 0 = default 1000, `deadline_ms` 0 = server default). Optional objects are pointers. Required arrays and maps always encode (`[]`, `{}`).
- Timestamps are RFC 3339 UTC strings (`format: date-time`): Go `time.Time`, Swift `Date` through `PlumbCoding.makeDecoder()/makeEncoder()` (with or without fractional seconds), TypeScript `string`.
- Integers are int64 (Swift Int64, TypeScript number); never string-encoded (S17).
- Account `limits` values are integers where **-1 means unlimited**; an absent feature key means off. `session.welcome.limits.rate` is `rate_per_second` (requests per second per connection).
- Enums are closed (Go Validate rejects unknown values) except where an older peer must tolerate newer values: `ClientCapability` (servers ignore unknown capabilities), `SubResetReason` and `BillingState` are open. Swift models every enum as an open RawRepresentable struct, so the app never fails to decode a newer daemon's value.
- system.ping echoes an optional `nonce` (at most 128 characters). system.ticks takes `interval_ms` (0-60000) and its events are `system.tick.v1 {tick, at}`.
- Validation in Go is generated `Validate()`: minLength/maxLength (in characters), minimum/maximum, closed enums, union tag match, recursively, with sorted map keys so the reported path is stable. Required strings that must be present have `minLength: 1`.

**Why.** Each of these is a choice two sides must agree on; writing them into the catalogue makes the generated code agree for them.

**Revisit if** an external JSON-RPC client that sends integer ids has to talk plumb.v1 directly (allow `string | integer` then; it is a minor-version change).
