# as-03: where the documentation gate runs and what it writes

- **One writer, one table.** Every gate run writes one `ledger.gate_results` row (store/records/ledger/gate.go,
  `GateResults.Write`) and, in the same transaction, a ledger change-feed row with entity `gate_result`
  (`recledger.EntityGateResult`), actor = the calling agent's subject, empty for the daemon's own runs. nt-02 follows
  that feed for the session_doc_debt notification.
- **Status.** `warn` as §10.11; `acknowledged` when the warning's conditions held but a Docs-Not-Needed trailer, a
  report_session `no_doc_change_reason` or "No docs needed" acknowledged it (`gate.Result.Waived`); `info`; `pass`.
  `blocked_once` is left for the opt-in strict Stop hook (not built). Clients see `DocGate` pass|warn|not_checked:
  acknowledged and info read as pass with a sentence that says why (daemon.GateOf).
- **impacted_docs** is `[{doc_id, path, via_paths, updated?}]`: every gating document the change reaches (direct or
  structural, gating intent and lifecycle), the changed files it points at, and whether the change updated it. path
  was added beside the schema comment's doc_id/via_paths so receipts need no lookup (as-02 asked for it).
- **range_spec** says what was judged: `session` (the session's written files), `session <base>..<tip>` (plus its
  commits, read for their files and Docs-Not-Needed trailers), or `worktree` (uncommitted changes).
- **When it runs.**
  - Session end (SessionEnd or quiet end): the spool loop calls `Daemon.GateEndedSessions` after each ingest pass,
    outside `IngestSpool`, so the Stop hook's agents.sessions call stays fast. It judges sessions ended in the last
    24 h that have no row written after their end, newest first, at most 5 per pass (S10). A session whose repository
    is still indexing is tried again on the next pass. The reason of the session's newest report_session is used as
    its acknowledgement.
  - impact_of_changes with `session_id`: an ended session with a verdict written after its end gets that same
    verdict (no new row); a live session is judged on its work so far; an id Plumb never recorded (no hooks) judges
    the worktree's uncommitted changes. Without session_id there is no gate.
  - report_session: judged with its `no_doc_change_reason`, the same way; the answer's status is the DocGate status.
- **Never blocks.** A gate that cannot run answers not_checked with the reason; tool calls never fail because of it.
- **Stop hook:** not wired to the gate here: the Stop hook's line comes from agents.sessions' receipt (as-02), which
  reads the newest gate row. Running the gate on every Stop would notify per turn.
- **Sources per document:** the impact engine reports one best path per document, so it named one file. The gate
  now adds every changed file the document links directly (one page of its outbound edges), so the warning names
  all the files that implicate it, as §10.11 asks.
