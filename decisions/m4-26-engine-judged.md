# m4-26: engine-judged

## Context
§8.6 and §10.7 define lifecycle_judged, lifecycle_final and is_session_artifact (L2). The store writes the four
lifecycle columns as one group (`ScoreTx.SetLifecycleL2`), and the DAG forbids one spec that both feeds freshness
(judged) and reads freshness's band (final).

## Decisions
- Two engines, `judged` and `lifecycle_final` (pack core, L2). `judged` writes the group with Final = Judged and a
  provisional basis; `lifecycle_final` runs after freshness and validity (it reads their columns) and rewrites the
  group, passing lifecycle_judged through. The last write wins, so the stored row is always the final one.
- lifecycle_final order is exactly §10.7: human override, lifecycle_base when not active, needs_review (band stale,
  validity evidence_broken or drifted; basis `stale`, `evidence_broken`, `drifted`), draft, active. Basis values:
  override, lifecycle_base, stale, evidence_broken, drifted, agent_draft, active.
- "Created by an agent" is documents.created_by_agent (L1 trailers/signatures) or a creation time inside a ledger
  agent_sessions window. "Human commit since" is a later revision whose commit has no agent evidence and is not inside a
  session window; the creating commit and deletions are skipped. Draft needs a known creation time (else active).
  The seven-day window is `as_of - created < 7 d`, and a creation after as_of (the day-boundary tick) counts as recent.
- is_session_artifact: "created inside a session" is the union of a ledger window and an L1 burst membership (§10.7
  says "hooked, or burst-attributed"; the card's "else" would lose burst documents once any session is recorded).
  Scratch directories: root, or top-level notes, scratch, scratchpad, tmp, temp, .scratch, sessions, .claude. File name
  patterns are case-sensitive on the base name.
- Inbound links are links@1 References/Documents edges at L1 from any other node, as in the orphans engine.
- freshness keeps its own copy of the judged rule (eng_freshness.go is outside this task); both follow §8.6, and
  the duplicate can collapse onto `judged.Judge` later.

## Revisit if
- Freshness is changed to read the lifecycle_judged column (then the DAG orders it after `judged`).
- A doc_overrides lifecycle value outside the five judged lifecycles is added.
