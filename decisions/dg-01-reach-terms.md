# dg-01: two more reach terms (system centrality, briefing membership)

Status: built. Extends decisions/pp-11-reach.md; read that first. Engine `attention` version 2 to 3 (indexes re-derive).

## Formula now

    reach = 1
          + min(40, 8 * log2(1 + inbound))          // pp-11: other documents linking here
          + 25 if a root document links here        // pp-11
          + 34 if an agent instruction file         // pp-11
          + min(15, 6 * log2(1 + dependents))       // dg-01: other systems depending on this document's system
          + 12 if the agent briefing names it       // dg-01 (not for agent instruction files)
    clamped to 100, rounded.

The constants live in engines/attention/reach.go (ReachSystemFactor, ReachSystemMax, ReachBriefing).

## System centrality
- Source: the stored `system_graphs.graph` row of the snapshot (written by the system_graph engine while deriving).
  An edge `from -> to` means documents of `from` point at `to`; the dependents of a system are the distinct `from`
  systems with an edge to it (self-edges ignored). Only `from` and `to` are read: the edge's kind field (m89-09
  adds code-import edges) is ignored, and several edges between one pair count once, so the term works before and
  after that change and an import edge counts the same as a link edge.
- Document to system: `entity_members` of each system that has dependents (same read the system_graph engine does).
  A document in several systems takes the largest dependents count, not the sum.
- Values: 1 dependent = 6, 3 = 12, 6 or more = the cap 15. Diminishing returns like the inbound-link term.
- The graph keeps at most MaxEdges connections (the rest counted in `more`), so a system's count can be low on a
  huge repo; the term errs small, never wrong. Not measured at scale.

## Briefing membership
- Source: the stored deterministic briefing (`briefings`, stage deterministic), decoded once. A document counts when
  the briefing names its path under read first, decisions, active work, or a system's main (canonical) document:
  the places agents are told to start from or act on.
- Left out on purpose: "most linked" (the inbound-link term already counts it, so it would count twice); agent files
  (already ReachAgentContext, 34; they get one term, not two); thin spots (system folders, not documents) and
  "probably abandoned" (agents are told to avoid them).
- Value 12: roughly what a document with nine inbound links gets. A briefing document outranks a leaf and stays
  below a heavily linked one (7 links = 24, 31 = 40).

## Why these weights
- Agent instruction files and heavily linked documents must still lead. An agent file alone is 35; with a central
  system (3 dependents) and root link it goes well past a briefing-only document (13) or a central-system-only
  document (13). A document with 31 inbound links is 41, above anything the new terms give alone (max 15 + 12 + 1 =
  28), so the new terms break ties and nudge, they do not overturn link authority.
- The two terms together can add at most 27, so a leaf never beats a document 31 others link to.
- Reach still sits after severity and kind in the ranker (BriefingRanker), so none of this reorders findings by
  seriousness.

## Layering and order
- attention stays L2 and declares the columns it now reads: `system_graphs.graph`, `subsystems.key`,
  `subsystems.status`, `entity_members.member_id`, `briefings.stage`, `briefings.json`. Those are written by
  engines of the same layer (system_graph, briefing, subsystems), so the engine order puts attention after them
  (test TestAttentionRunsAfterSystemGraphAndBriefing). No new table, no migration, no l2Tables change.
- A repository with no stored graph or briefing (first pass of a fresh index, or the demo) gets zero for the
  missing term, never an error.
- Cost: one graph row read, one briefing row read, and one member listing per system that has dependents, per
  snapshot while deriving. Nothing per request, per commit or from history. Not measured.

## UI
Today has no "why it is ranked here" or reach explanation anywhere (grep of PlumbShell Today/ finds none), so no
copy was added. When one is built, the two new reasons in plain words: "Many project areas depend on this" and
"Agents are told to start from this".
