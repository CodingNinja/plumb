# m7a-02: the demo's seven simulated days are an export, not a clock-advance op

**Context.** The demo clock follows real time, so a Swift test cannot live through 7 days of `plumbd -mode demo`. The Go rig can (synctest). M7a's 7-day replay test needs the notifications the demo would post.

**Decision.** `TestExport` also writes/checks `fixtures-demo/events/shell/notifications/week.jsonl` (same `-update` flag). A synctest bubble runs the shell timer at 30 s steps for 7 days + 1 minute from as_of; the file is JSON Lines:
- line 1 (header): `{as_of, step:"30s", days:7, caps:{per_repo_day:2, overall_day:4, per_rule_hour:1, digests_day:1}, quiet_start:[{repo_id, until}]}`; `until` is when each repository's quiet start ends (as_of + (of - day + 1) days, matching `quietNow`).
- then one `NotificationPosted` per line in posted order (each `Validate()`d), stable-sorted by `posted_at`: the preloaded ones before as_of (they count toward the caps), the one at as_of (daily summary), the real-time ones, and each day's daily summary.
- last line (totals, not a notification): `{"rolled_into_digest": {"<UTC day>": n}}`, the candidates the policy refused that day. They are tried every sixth step, so the counts are high (hundreds a day) once a cap is reached; the summaries' bodies carry the per-digest count. A reader tells the lines apart by the first key (`as_of`, `notification_id`, `rolled_into_digest`).

Without `-update` the committed file is compared and drift fails the test. `hosttest.Export` cannot carry an extra file (it wipes and checks all of `events/shell/`, and its files come only from `host.Export`), and `hosttest` is not in this task's scope, so `TestExport` now runs `host.Export` itself in the bubble, adds the week file (built by `weekExport` in its own bubble) and does the write/compare in a local `checkExport` (same rules and messages as hosttest's; it reads the `-update` flag hosttest defines through `flag.Lookup`). Size is checked (under 200 KB; it is about 18 KB). There is no events `index.json` in the export format, so nothing is registered.

**Why an export and not a clock-advance op.** No protocol change, no new op, no regenerate; an op that jumps the clock would be a seam only a test uses, and the daemon's timer is deliberately real-time.

**Also.** `ledger.refused` (day -> refused candidates) is new bookkeeping in `notify.go`; behaviour is unchanged.

**Revisit if** a client needs the other topics over the week, or the format gains an index.
