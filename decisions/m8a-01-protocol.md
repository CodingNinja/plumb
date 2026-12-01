# m8a-01: the knowledge contract (plumb.v1.2, area knowledge)

## Context
M8a lets agents ask Plumb through three read-only MCP tools. This task writes only the contract: catalogue
entries, schemas, generated Go/Swift/TS and mcp_tools.json, plus the agent principal at the local door. Handlers
(m8a-03, m8a-04) and the bridge (m8a-05) come later.

## Decision

| MCP tool | plumb.v1 op | Spec | Params (besides `repo_path`, `_meta`) | Result |
|---|---|---|---|---|
| `search` | `knowledge.search` | §12.2.1 `search`, subset | `query` 1-512, `kinds?` [doc, section], `path_prefix?`, `mode?` exact/hybrid (absent = hybrid), `limit?` 1-25 (absent = 10) | `KnowledgeSearchResult {index, trust, mode_used, results[KnowledgeSearchHit], _meta}` |
| `get_document` | `knowledge.getDocument` | §12.2.1 `get_document`, subset | `doc?`, `path?` (one required, checked by the handler), `part?` outline/section/full (absent = outline), `section?`, `max_tokens?` 100-8000 (absent = 1500) | `KnowledgeDocumentResult {index, trust, doc, outline?, content?, _meta}` |
| `list_decision_docs` | `knowledge.decisionDocs` | new | `query?`, `status?[]`, `path_prefix?`, `cursor?`, `limit?` 0-200 (0 or absent = 50) | `KnowledgeDecisionDocsResult {index, trust, total, decisions[KnowledgeDecisionDoc], next_cursor?, _meta}` |

All three: `x-area knowledge`, `x-direction client`, `x-permission repo:read`, `x-human-only false`,
`x-idempotent false`, `x-visibility public`. The area has its own `KnowledgeHandlers` / `BindKnowledge` and
nothing binds it yet, so the ops are absent from welcome `ops[]` and answer method-not-found until m8a-03/m8a-04.

- **Subset rule.** Field names, types and defaults are §12.2.1's. Whatever is not served now is absent from the
  schema (authority, freshness, intent, lifecycle, `known_non_facts`, `refuted`, `include[]`, `claim_states`,
  `vector_sim`, `index.as_of`, `pending_fs_changes`, `app_running`). Later milestones add them as optional members,
  widen input enums or add tools; nothing published changes. Search hit `doc` is optional, as in the spec (a later
  `symbol` hit has no document); making it required now would block that.
- **Enums.** Input enums (`KnowledgeKind`, `KnowledgeSearchMode`, `KnowledgeDocumentPart`) are closed, so the
  generated validators reject values not served yet; they may only widen. Output enums that will grow
  (`KnowledgeResultKind`, `KnowledgeResolution`, `KnowledgeDateSource`, `KnowledgeStatusSource`) are open
  (`x-open-enum`), so older clients decode new values.
- **Envelope.** `index` is `KnowledgeIndexInfo {repo, worktree?, branch?, head?, resolution?, indexed_at?}`;
  `resolution` adds `only` (the only registered repository) to §12.2's four. `trust` is a required string whose
  value is the generated constant `TrustNotice` (§12.2 text). Results also carry the required `_meta` ResultMeta:
  the catalogue requires it on every app-area read (AM1 5.4, "every result that reads indexed state"). Settled
  here: the generated MCP `outputSchema` omits `_meta` (as `inputSchema` omits the request `_meta`), so
  `structuredContent` carries no `_meta` and conforms. The bridge (m8a-05) must move `ResultMeta` into
  `CallToolResult._meta`; protogen strips it in `withoutMeta` (mcptarget.go).
- **Hello fails closed.** If a door's `ClientPrincipals.PrincipalFor` returns a principal that is neither the door's
  own nor an agent/device acting for it in the same org, the session ends with close 4403 (forbidden) and sends no
  welcome; it never falls back to the door's (owner) principal.
- **Why `list_decision_docs` is not `find_decisions`.** §12.2.1 `find_decisions` returns M5 DecisionStore rows keyed
  `adr:0007`-style. Serving document paths under that name now would change its key meaning when M5 lands. So the
  listing gets its own name and stays a document listing (it may gain `decision_key` later).
- **Version.** No tag contains mp-02 (dfc02f9; `git tag --contains` is empty), so plumb.v1.2 has never shipped:
  the ops join 1.2, no bump, and no golden changes (unbound ops are not in any welcome).
- **New plumb codes** (PlumbCode.json, granted by the lead): `repo_not_registered` (§12.2's actionable message),
  `ambiguous_repo`, `anchor_not_found`. `not_found` and `invalid_params` are reused.
- **Agent principal (§15.3 #10, AM1 6.1, 6.3).** A `session.hello` whose `client.name` is the generated constant
  `MCPBridgeClientName` (`plumb-mcp`) gets `Principal{subject agent:plumb-mcp, kind agent, acting_for user:local,
  org local, scopes [repo:read]}` at the local door. `server.LocalAuthorizer()` builds it (`server.LocalAgent`) and
  implements `session.ClientPrincipals`; the session swaps it in before the welcome, so `welcome.principal` and
  `ops[]` reflect it. The session accepts only a principal that acts for the door's own principal in its org, so a
  client can lower its rights but never raise them (the peer uid is the same either way).
  `dispatch.LocalOwner` lets such an agent do exactly its scopes plus `principal`, never `repo:triage` even if a
  scope names it; the human-only check stays first in the dispatcher.

## Generator changes (plumb-protogen)
- `x-constants` (root): named strings emitted as Go consts, Swift `PlumbConstant`, TS `PlumbConstant`.
- Area `knowledge` added to the area list.
- S9/S10 paging check: a `limit` without a `cursor` is allowed when the result is not a page and the limit is an
  optional bounded integer (a ranked top N, like search). A cursor still requires a page.
- MCP `readOnlyHint` is now `!x-idempotent && x-permission is not a write permission` (was `!x-idempotent`).
- gen_test: an app-area op may be public only as a knowledge MCP tool (was: never public).

## Why
§12.2 and the M8a plan's contract rule: a published tool never changes, so serve a strict subset now and only add
later. Wiring the agent principal through the Authorizer keeps `cmd/plumbd` untouched (outside this task's scope)
while the local door still decides.

## Revisit if
- An explicit `session.Config` hook is preferred over the optional interface on the Authorizer (needs plumbd and
  test harness edits).
- A build is tagged before m8a lands with a different catalogue: then the knowledge ops need plumb.v1.3.
