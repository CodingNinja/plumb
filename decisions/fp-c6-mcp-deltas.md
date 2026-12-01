# fp-c6: plumb.v1 contract for the MCP spec 12.2 deltas

Date: 2026-11-29 · Ticket: fp-c6

1. **New request parameters (all optional, additive):** `search` `intent[]` (existing `Intent`) and `min_authority`
   (existing `AuthorityLabel`); `getDocument` `include[]` (new `KnowledgeDocumentInclude`: claims, findings, links,
   history, authority); `getContext` `sections[]` (new `KnowledgeContextSection`, the capsule section ids that
   `omitted[].section` already uses); `docsForPaths` `line` (one integer for the whole request); `findDecisions`
   `include_options` (default true; `omit_options` is kept and marked deprecated; `include_options` wins when both come);
   `registerDecision` `evidence[]` (new `KnowledgeEvidenceInput`: path, line?, commit?, quote?).
2. **`getHistory` rows:** `HistoryCommit` gains optional `sections[]` (`SectionChange`), `facts[]` (`ChangeFact`)
   and `headline`. Optional because most commits have none worked out yet; `summary` stays required.
3. **`impactOfChanges` already had `session_id` and `gate`** (shared `DocGate`: pass | warn | not_checked, message, docs;
   the same shape the session receipt shows). The ticket's names ok | needs_update | unknown are the same three
   states; I kept the existing names so receipts and this result cannot disagree. Spec wording to be updated, not the contract.
4. **Tool annotations:** write tools (not read-only) now carry `destructiveHint: false` beside `idempotentHint: true`.
5. **Not added here:** extra result fields for `getDocument include[]` and `search` (known_non_facts, refuted): the
   shape belongs with the handler tickets fp-53a..d, which can add optional members without breaking callers.
6. Protocol version stays 1.6.0 (additive).
