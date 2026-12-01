# as-02: how the receipt reads ledger.gate_results (for as-03)

- The receipt's `gate` is the newest `gate_results` row for the session: `WHERE session_id = ? ORDER BY at DESC, id DESC LIMIT 1`. It is read on every agents.sessions call (not frozen in the stored receipt), so a gate written after the receipt was stored still shows.
- Status mapping to DocGateStatus: `warn`, `blocked_once` -> warn; `pass`, `info`, `acknowledged` -> pass. No row -> not_checked. Live sessions have no gate.
- `impacted_docs` items are read as `{"doc_id": "...", "path": "docs/x.md", "via_paths": ["src/a.go"]}`. Please write `path` (repo-relative) beside doc_id: the receipt shows paths, and without one an item falls back to its doc_id. The reason line is built from via_paths ("describes src/a.go, which this session changed").
- `ack_reason` is shown in the pass message when status is acknowledged.
