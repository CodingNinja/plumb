# m5-32: attention budget, quiet start, extra sources, decay factor

## Context
APP_DESIGN §10.12: per repo per local day show all critical/high and at most 5 other new items, the rest Later; 7-day quiet start. Engines never see time, git or run history, and a cold rebuild must equal an incremental run.

## Decision
- Zone: an explicit L2 input, `derive.SetAttentionZone(*time.Location)` (default UTC, so tests are deterministic). The adapter turns instants into day numbers (days since 1970-01-01 in the zone); the engine only sees ints (`Input.Today`, `Finding.Day`, `Doc.Day`) and formats "YYYY-MM-DD" with pure arithmetic (`attention.DayKey`).
- "New" is a property of the item: its day is the local day of its own commit time (unknown or future = today). Per day, the best 5 non-critical/high items by priority (then key) are shown; the rest are Later. Items older than 7 local days (`BudgetWindowDays`) are Later (keeps a cold rebuild bounded). Critical/high items (findings and high conflicts) are always shown and do not use the 5.
- Quiet start: the adapter reads the repository's `AddedAt`/`QuietStartUntil` (ledger.repositories) and compares with as_of: `Input.QuietDay` 1..7, else 0. During it only observed high/critical findings and session receipts are shown; everything else is Later with `held_by_quiet_start`. `attention.HeldCount(items)` is the banner count. A repository with no ledger row has no quiet start.
- Payload fields added (stable names for M7a's Today client): `list` ("needs_you" | "later"), `day` ("YYYY-MM-DD"), `held_by_quiet_start` (true only when held).
- Extra sources: tripwire hits become kind `dejavu`, restated refutations kind `refutation` (key stays `finding:<fingerprint>` so triage marks keep their subject); contested topic clusters give `conflict:<cluster>` items (high when a member is architecture or agent_instructions); Confirm-from-iPhone gives `confirm:<fingerprint>` items for a live finding with a companion "historical" state and no human state ("Mark X Historical? You marked its finding Historical on your iPhone."). Session receipts (`session`) are exempt from the quiet start; their producer arrives with M8.
- Decay: `attention.DecayFactor(p) = 0.5 + p` replaces the neutral 1.0 (p = doc_scores.decay_sensitivity; no value = 1.0).
- Freshness: the adapter appends `"monitoring":{"sentence","basis":"inferred"}` to the explanation JSON from cochange_stats (the highest reported risk scope; `decay.Sentence`), byte-preserving when there is none.

## Why
Day-of-own-commit needs no run history, so rebuilds are identical. 0.5 + p keeps decay a mild nudge (0.5..1.5) like the other factors.

## Revisit if
The PO wants carried-over items to keep their slot beyond 7 days, or wants `attention_budget` counters written (that table is the app's, S31; this engine does not write it).
