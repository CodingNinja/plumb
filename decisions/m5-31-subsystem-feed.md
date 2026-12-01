# m5-31: subsystems feed islands, topics and families

- Context: m4 left seams (islands.Input.Subsystems, topics.Input.Groups, families.Families scope). m5-16 stores subsystems, coverage and doc members.
- Decision: one reader (`readSubsystemFeed`, indexer/derive/eng_islands_subsystems.go) reads subsystems and their doc members through the index records (no engine reads a store). The remainder subsystem `other` and removed subsystems are left out.
  - Islands: each subsystem is a node, united (structural tier) with all its doc members; a component with a documented subsystem (coverage) is not an island.
  - Topics: one `subsystem_topic` group per (subsystem, intent family) with at least 2 docs, exempt intents left out. The union with duplicate/version/same-topic links is unchanged (a doc has one cluster).
  - Families: scope = primary subsystem key. A scoped doc is grouped by (subsystem, stem) so version families can span directories of one subsystem; unscoped docs keep (directory, stem). Family.Dir is the shared directory, "" when members differ.
  - A doc in several subsystems counts for its primary one (highest weight, then smaller key) in topics and families, so subsystems do not merge into one giant cluster. Islands use every membership (a doc in two subsystems really connects them).
- Why: bounded work (one pass over members, no per-commit work), deterministic (sorted keys, ties by key).
- Revisit if: cross-directory version families give false positives; then restrict scope to direct-tier members.
