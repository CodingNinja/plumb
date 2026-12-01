# fp-53a: MCP search filters by intent and minimum authority

Done
- `knowledge.search` honours `intent` (any of the given purposes) and `min_authority` (at least that trusted, order:
  source_of_truth, current, proposal, working_notes, historical, superseded). Absent parameters change nothing.
  Code: `backend/internal/service/knowledgesearch/filter.go`, used from `rank.go` for names and text hits.
- A document with no authority label counts as unknown and does not pass a minimum. Systems, decisions and ideas
  (not documents) are left out when either filter is given, as with `path_prefix`. `min_authority: unknown` filters nothing.
- Labels read from the working copy's snapshot, else the default branch's (as the other read tools do), once per search and only
  when `min_authority` is given.
- MCP text now ends a hit with "(matched: ...)" from `why.match` (`mcp/render.go`, conductor Q14 agreed).
- Tests: `filter_test.go`, `mcp/render_search_test.go`.

Not done
- `known_non_facts` and `refuted` flags on hits: `gen.KnowledgeSearchHit` (contract fp-c6) has no such fields, so
  nothing can carry them. Needs a contract change first (agreed with the conductor to skip).
- The min_authority test only proves nothing below the minimum is returned; the scratch repo may have no labelled documents.
