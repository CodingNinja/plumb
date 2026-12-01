# fp-c6 handoff

Done: the six new request parameters, `HistoryCommit` sections/facts/headline, `destructiveHint: false` on write
tools, new schemas (KnowledgeDocumentInclude, KnowledgeContextSection, KnowledgeEvidenceInput), clients and
mcp_tools.json regenerated, one test (`TestMCPCatalogueSpecDeltas`). Decisions: decisions/fp-c6-mcp-deltas.md.

Not done (other tickets): handlers and renderers for the new parameters (fp-53a..d), bridge behaviour (fp-53e).
`getDocument include[]` result members are left for fp-53 to add as optional fields. `impact_of_changes` already had
`session_id` and `gate` (kept the existing pass/warn/not_checked names).
