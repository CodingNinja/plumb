# as-01: plumb.v1 contracts for full session receipts, the documentation gate, Session review and discovery

Date: 2026-11-28 · Ticket: as-01 · PO decision 0006 (sessions + receipts end to end, and Session review)

## Decisions

1. **Additive only.** Every new AgentSessionReceipt field is optional (`omitzero`), so old clients and the current
   real `agents.sessions` handler stay valid; `docs_written` stays. `knowledge.impactOfChanges` gains an optional
   `session_id` param and an optional `gate` result field; `report_session`'s `KnowledgeSessionGate` is unchanged
   (as-03 fills it for real). Protocol version left at 1.6.0, as an-00 did.
2. **One gate shape: `DocGate {status, message, docs[{path, reason}]}`** on receipts and on impact_of_changes.
   `DocGateStatus` is `pass | warn | not_checked` (closed: a tri-state the UI must handle in full). It is a new
   type rather than `GateResult` (`pass | warn | fail`): the gate is warn-only and never fails (APP_DESIGN 12.5).
3. **Open enums where more values will come** (seam rule 14: clients render unknown kinds generically):
   `AgentDetection` (hooked, mcp, inferred: more agents and signals later), `SessionFault` (the card's five of
   APP_DESIGN 4.5.22's ten classes), `CorrectionAction`. `PremiseStrength` is closed (stated / hedged / inferred).
4. **Results are objects**, so `sessions.transcripts` answers `{transcripts, _meta}` and `sessions.discover`
   answers `{enabled, files, _meta}` (the card wrote bare arrays). `enabled` lets the picker say "finding recent
   sessions is off" instead of showing an unexplained empty list (CLAUDE.md: every state says what is happening).
5. **Small additions beyond the card, each so a client can act without guessing:**
   - `sessions.why` takes an optional `sentence` (the selected sentence; APP_DESIGN 4.5.22 "select a sentence").
   - `CorrectionFix` carries `why` (the spec's "each with its why"), `doc_uid` (for documents.annotate) and
     `refutation {subject, predicate, object, correct_statement}` so add_known_non_fact can call
     `refutations.record` as is (sr-04's fix buttons call existing ops).
   - `PremiseSource` / `NeverReadDoc` carry `doc_uid` to open the document in the reader.
   - `TranscriptHeader` carries `adapter`, `source_path`, `kept_copy`, `redactions` and `reads_known` (the spec's
     "No reads recorded" state); `TranscriptTurn` carries `truncated` when the 2 KB cap cut the text.
6. **Permissions.** `sessions.import` stores activity data from a file the person chose: `repo:maintain`,
   human-only, WriteMeta. The four reads are `repo:read`. All five are `x-area shell`, `x-visibility app` (no MCP
   tool). Errors: `error.sessions.unknown_format` (invalid_params), `error.sessions.file_missing` (not_found),
   `error.sessions.not_assistant_turn` (invalid_params), `error.not_found.transcript`.
7. **`TranscriptSummary.session_id` is the receipt's `session_id`** when Plumb saw the session, so Agents › a
   session › Review finds its transcript (sr-05) without a new field on the receipt.
8. **Setting `agents.discover_transcripts`** (repo scope, bool, default false, no re-index). sessions.discover lists
   files only; nothing is read until the person imports one (APP_DESIGN 12.8 "transcripts are never read by default").

## Demo bindings

- `agents.sessions` now lists the world's ended sessions too (the transcript session and the four inferred from
  Co-Authored-By commits), so detection, confidence, artifacts, reads with findings and the gate are all visible.
  The demo gate stands in for code impact with what the world has: documents linking to a document the session
  changed, and documents named after the branch topic (feature/can-decoder → docs/can-decoder-timeouts.md).
- Session review serves the entropy-small transcript (copied into sessionreview_data.go: the fixture is not in
  git). Turns containing "S12X" get the designed trace of APP_DESIGN 4.5.22; other assistant turns are traced by
  word overlap with the lines read before them. Every imported .jsonl serves that one transcript.
