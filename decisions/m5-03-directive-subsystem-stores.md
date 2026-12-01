# m5-03: directive and subsystem store contracts

## Context
m5-03 adds DirectiveStore (directives, instruction_stacks) and SubsystemStore (subsystems, entity_members). The plan
note says "same shape as m5-02", but m5-02 had not landed; the shapes follow graph.go and the content store.

## Decisions
- Directives are written per (content oid, doc uid) with ReplaceDocDirectives, content-addressed like claims.
  Natural key (doc uid, directive_key, line); a duplicate (key, line) is rejected. Directives(key, filter) reads
  through snapshot_documents, so a snapshot sees the directives of each document's current content only.
- DirectiveFilter.Agent keeps directives listing the agent or "*". Scope is a pointer: nil means any, a pointer to ""
  means the unscoped ones, else an exact scope_glob match (globs are not matched here: that is an engine's job).
- ReplaceStacks replaces all stacks of a snapshot (one owner, the instructions engine). Entries are stored as the JSON
  the schema documents; Doc is a typed core.DocUID in the record.
- ReplaceSubsystems takes subsystems AND their members in one call, so members never refer to stale subsystem rows;
  members name owners by key (S8). ReplaceTopicMembers writes the topic_cluster owners separately because the topic
  engine owns them; every cluster must already exist (ErrNotFound otherwise). The two calls leave each other's
  members alone. If ScoreTx.ReplaceTopicClusters replaces clusters, the topic engine must rewrite its members after
  it (entity_members has no foreign key to topic_clusters).
- SubsystemRecord.Derivation is typed (rule, reasons), not raw JSON (S17). Root paths are repo-relative, no leading
  or trailing slash. SubsystemOf matches on a path boundary, longest root wins, ties to the smaller key, and ignores
  removed subsystems (a removed subsystem owns no files).
- Feed rows: "directives" per (content, doc) in the primary view; "instruction_stacks", "subsystems" and
  "topic_members" per replace in the snapshot's view, with a content hash over the stored rows.
- Bounds (S10): 10,000 directives per doc replace, 50,000 stacks / subsystems / members per replace.

## Revisit if
The claims store (m5-02) lands with a different unit or feed convention: align the feed ids then.
