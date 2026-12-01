# m6a-01: the M6a op and topic list, and what is deferred

**Context.** M6a fixes the plumb.v1 contract that M6b (reader) and M7a (shell + Today) consume, before the real engines exist. The plan notes list what stays out.

**Decision.** The catalogue adds these ops and topics (all `x-visibility app` except demo; no `x-mcp-tool` on any: M8 decides MCP tools). Writes are `x-idempotent` with the required `_meta` WriteMeta; reads are `repo:read` with `_meta` ResultMeta. The handoff (handoffs/m6a-01.md) has the full table with params and schema names.

| Area | Reads (repo:read) | Writes |
| --- | --- | --- |
| shell (13) | repos.list (page, topic repos), repos.summary (topic repos.summary), scopes.list (page), today.get (topic today), today.list (page), findings.list (page), findings.get | repos.reconcile, repos.setWatching (repo:maintain); today.ack, findings.setState, judgments.undo, documents.annotate (repo:triage, human-only) |
| reader (13) | documents.get (topic documents.detail), documents.render (page), documents.source (page), documents.overlays (page), documents.sectionDiff (page), documents.connections (page), documents.history (page), documents.verification, documents.implementation (page), claims.get, code.peek | documents.verify, refutations.record (repo:triage, human-only) |
| demo (2, internal, principal) | | demo.changeFile, demo.reset |

Topics (`x-area` shell unless noted, permission repo:read): repos (repo.added.v1, repo.updated.v1, repo.removed.v1), repos.summary (repo.summary.updated.v1), index.progress (index.progress.v1, index.idle.v1), today (today.item.added.v1, today.item.updated.v1, today.item.removed.v1, today.summary.updated.v1), agents.activity (agent.session.started.v1, agent.session.updated.v1, agent.session.ended.v1), notifications (notification.posted.v1), documents.detail (reader: document.updated.v1, document.content_changed.v1, document.overlays_changed.v1, document.deleted.v1).

Choices the card left open:
- Every list op pages (S9), including the ones the card did not call lists: documents.sectionDiff (default 200, max 1000), documents.connections (100/500), documents.implementation (50/200), documents.overlays (2000/2000). documents.verification and claims.get are bounded with maxItems instead (2000 lockfile entries), since a sheet needs the whole proposal at once.
- `findings.setState.state` is `FindingJudgment` (the six human states); `resolved` and `suppressed` exist only in `FindingState` (display). `extent` is required. `expected_evidence_hash` is a map finding_id → hash.
- claims.get's actions map still_true → verified_correct, wrong_now → confirmed, describes_past → historical (`ClaimActionMapping`); the client sends them through findings.setState with the claim's `finding_id`.
- Writes return `JudgmentResult {judgment_id, applied[], undo_until?}`; documents.verify returns `VerifyResult` (the same plus `lockfile` and `validity`); repos.reconcile returns `{job_id}`; repos.setWatching `{paused, repo_ids}`.
- Optional integers are never meaningful at 0 (omitzero): `RenderList.start`, offsets and counts are required; a freshness number that may be 0 sits in the optional object `FreshnessScore`.
- Repository ops identify the repository by `params.scope.repo_id` or `params.repo_id`; clients also set `_meta.repo_id`, which is what the dispatcher authorises against (AM1 5.4, 5.6).
- The Swift type for actors is `ActorInfo`, because `Actor` would shadow Swift's Actor protocol in every module that imports PlumbClient.
- ClientCapability gains `local_files` and `quick_look` (open enum, as before).

Deferred (each arrives with its screen's plan, per design/plans/M6a.json): repos.add/remove/locate and first run (M7c); briefing.get (M7c); documents.list and its topic (M7b); systems.*, decisions.*, ideas.* (M7b); search.query, ask, command palette, Open Quickly (M7c); timeline.*, documents.compare, change reports (M7c); agents.list, sessions.get (M7c); proposals.review; agentContext.*; refusal report; settings and annotation-rule management; exports; binary streams; MCP tool mappings for the new ops (M8); companion and device ops (M10); image and blob bytes (need binary stream frames; RenderImage carries resolution and byte_size, readers show the alt text). Lenses stay client-side data (LensDefinition), no op.

**Why.** It is the smallest set that covers every element of APP_DESIGN 4.4, 4.5.3, 4.5.9, 4.10-4.12 the two milestones build, with each list bounded and paged.

**Revisit if** M6b or M7a needs a screen element no op answers: add an op or member in a minor version (additive), never by widening an existing one.
