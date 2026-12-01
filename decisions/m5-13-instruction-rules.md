# m5-13: instruction rules (instrules)

Context: m5-12 (instructions: stacks, scope, origin) had not merged when this was built, and nothing yet fills the
directive or decision stores.

Decision:
- The adapter (indexer/derive/eng_instrules.go) re-extracts directives through Env.Extractor.Output for documents with
  intent agent_instructions and derives scope and origin itself: scope is the directory of a nested CLAUDE.md,
  AGENTS.md or GEMINI.md, else the whole repository; origin is agent when the blame commit of the line has an L1
  agent_kind, human when it has none, unknown without a blamer or tip. When m5-12 persists stacks and scopes, swap
  agentScope for its output; the pure package is unchanged.
- Conflicts need only overlapping scope, not the same agent: the fixture's cursor rule conflicts with CLAUDE.md.
  Same member with opposite modality, or two different members of a lexicon category both asked for (unless one
  directive names both). Subject is the directive that asks for the ruled-out member. Anything else is M9.
- duplicate_drift: anchors are lines unique in their file (at least 12 normalised characters) shared by two files;
  anchors are kept monotone (longest increasing run), split where a gap exceeds 3 lines, and a block needs 6 lines,
  3 anchors, at least one differing line and at most half differing. Identical blocks belong to the dups engine.
- stale_vs_decision reads accepted decisions from ADR documents (intent decision) through the extractor, never
  agent or AI sourced ones; the decision must be dated after the directive's line was written (blame commit time,
  else the file's last change). The decisions store (m5-17 columns) is not read: its columns are not in the DAG yet.
- Severities (before the findings engine's +1 on instruction files): dead_reference and points_to_superseded high,
  conflict and stale_vs_decision medium, absolute_unscoped and agent_written_unreviewed low, duplicate_drift info.
  points_to_superseded uses the L1 lifecycle_base (not lifecycle_final).

Revisit if: m5-12 lands stack and scope data, or m5-17 lands decisions_visible/decision_effective (then read accepted
decisions from there).
