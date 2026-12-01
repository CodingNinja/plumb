# mp-02: honest "not computed" forms for engine-backed fields

**Context.** The M4/M5 engines (findings, freshness, authority, validity, intent, claims, health) do not exist yet, but the real service must answer shell and reader ops now. It must never invent a number, so every result field only an engine can fill needs a way to say "not computed".

**Decision.** Two additive forms, no member removed, renamed or made optional (making a required member optional changes the generated Swift types and breaks every consumer; an optional integer also cannot carry a meaningful 0 because Go optional members are omitzero):

1. **Enums gain an `unknown` value** (open enums on the wire, so old clients treat it as an unknown string): `Intent`, `IntentFamily`, `IntentBasis`, `AuthorityLabel`, `Lifecycle`, `Basis`, `RepoHealth`, `HeadlineTemplate`. `FreshnessBand` and `ValidityState` already had `unknown`. Sibling members that must be present (confidence, text) carry neutral values with `unknown`.
2. **Counts get an optional `not_computed` string list** naming the members of the same object that no engine has computed. Their values are placeholders (0) and a client shows them as unknown, never as a number. Added to: `RepoRow` (needs_you_count), `SidebarCounts` (today, systems, decisions, ideas, agent_context, agents_live, findings, safe_to_archive, conflicts, agent_files), `MenuBarStats` (awaiting_review, broken_refs), `TodaySummary` (needs_you_count, later_count, chips, resolved_week), `NotInMain` (conflicts, findings), `FindingCounts` (every state), `TabCounts` (findings, lock, claims, claims_supported, implementation).

New op fields follow the same rule: `DocumentRow` engine columns (intent, authority, freshness, validity) are optional members; absent means not computed.

**Why.** Absent-or-unknown is honest, additive (minor bump 1.2.0) and keeps the 0 a real count can have. A list of names is one rule for every counter object instead of a flag per member.

**Revisit if** a client prefers per-member optionals once the engines land (a 2.0 change).

## Deviation from the card, and demo events (finisher, review findings)

**Counters.** The card asked for an optional member or an existing unknown value. For counters this work keeps the required integers filled with 0 plus the `not_computed` list. This is a deliberate deviation: an optional integer cannot carry a real 0 (Go omitzero), and making a required member optional breaks every generated consumer. It needs the lead's OK (raised in handoffs/mp-02.md). A client that ignores the list would show 0 as a count, so the real service MUST fill `not_computed` for every counter it has not computed, and never emit a bare 0 for one.

**Demo events.** documents.list now receives document.listed.v1 whenever the demo edits a document (agent edit, drift, demo change), so the list stays equal to documents.get. repo.changes stays snapshot-only: the demo's edits are recorded in the area, not as commits in the world's history, so there is no entry to announce; the timeline.entry.added.v1 kind is covered by the codec and conformance tests only.
