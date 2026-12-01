# m5-33: dump covers M5's tables

Context: invariants #7 and #1 compare the L1 dump byte for byte; M5 fills 13 more L1 tables.

Decision: dumpTables gains claims, epistemic_vocab, claim_evidence, directives, instruction_stacks, subsystems, entity_members, decisions, decision_options, ideas, knowledge_visibility, change_reports, cochange_stats. Natural keys: claims (content oid, claim_key, ordinal by position), decisions/ideas (key, source content oid), subsystems (view, key), entity_members owner by key, knowledge_visibility entity by key@content oid. repo_id is not dumped. subsystems.coverage and canonical_doc_id are left out (L2 placeholder at L1). claim_states, claim_refutations, decision_effective, capsules, briefings, health_reports moved to dumpExcluded (compared through the findings summary and own goldens).

Revisit if: the subsystem engine makes coverage L1; or decisions.assumptions evidence_ids hold rowids (they would break byte equality).
