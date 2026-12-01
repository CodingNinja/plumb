package index

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json/v2"
	"slices"
)

// summaryEvidence is one evidence ref of a finding in the findings summary.
type summaryEvidence struct {
	Kind string  `json:"kind"`
	Ref  string  `json:"ref"`
	Path *string `json:"path"`
	Line *int64  `json:"line"`
}

// summaryFindings lists the findings every dumped snapshot shows: its own and, for an overlay, those it inherits
// from its base (lead-77), so the summary does not depend on which rows an overlay stores itself.
var summaryFindings = dumpTable{name: "findings_summary", query: `SELECT ` + view("s", "w") + ` AS view, f.id, f.fingerprint, f.rule_id, f.severity, f.default_state
	FROM snapshots s LEFT JOIN worktrees w ON w.id = s.worktree_id JOIN findings f ON f.snapshot_id = s.id
		OR (f.snapshot_id = s.base_snapshot_id AND ` + inheritedFinding("s.id", "f") + `)
	WHERE s.kind <> 'commit'`}

// findingsSummary returns the L2 side of a dump: one line per finding sorted by fingerprint within its snapshot view
// ({fingerprint, rule_id, severity, default_state, sorted evidence refs}), then one line with meta.as_of and
// meta.ledger_hash, the two inputs every L2 timestamp and ledger-derived row follows. It is what "the same findings"
// means for the incremental-equals-cold comparison: no other L2 table is encoded for byte equality. A finding's ref
// is the symbol key, else the content oid, else the commit oid of its evidence; the row ids, detected_at and the
// explanation text stay out.
func findingsSummary(ctx context.Context, tx *sql.Tx, n *normaliser) ([][]byte, error) {
	rows, err := tx.QueryContext(ctx, summaryFindings.query)
	if err != nil {
		return nil, err
	}
	type finding struct {
		id                                              int64
		view, fingerprint, rule, severity, defaultState string
	}
	var fs []finding
	for rows.Next() {
		var f finding
		if err := rows.Scan(&f.view, &f.id, &f.fingerprint, &f.rule, &f.severity, &f.defaultState); err != nil {
			_ = rows.Close()
			return nil, err
		}
		fs = append(fs, f)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	evRows, err := tx.QueryContext(ctx, `SELECT fe.finding_id, e.kind, COALESCE(e.symbol_key, e.content_oid, e.commit_oid, ''), e.path, e.start_line
		FROM finding_evidence fe JOIN evidence e ON e.id = fe.evidence_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = evRows.Close() }()
	evidence := map[int64][]summaryEvidence{}
	for evRows.Next() {
		var id int64
		var e summaryEvidence
		if err := evRows.Scan(&id, &e.Kind, &e.Ref, &e.Path, &e.Line); err != nil {
			return nil, err
		}
		if e.Path != nil {
			p := n.rel(*e.Path)
			e.Path = &p
		}
		evidence[id] = append(evidence[id], e)
	}
	if err := evRows.Err(); err != nil {
		return nil, err
	}

	var lines [][]byte
	for _, f := range fs {
		ev := evidence[f.id]
		slices.SortFunc(ev, func(a, b summaryEvidence) int {
			x, _ := json.Marshal(a, json.Deterministic(true))
			y, _ := json.Marshal(b, json.Deterministic(true))
			return bytes.Compare(x, y)
		})
		if ev == nil {
			ev = []summaryEvidence{}
		}
		row := map[string]any{
			"view": n.relView(f.view), "fingerprint": f.fingerprint, "rule_id": f.rule, "severity": f.severity,
			"state": f.defaultState, "evidence": ev,
		}
		line, err := json.Marshal(map[string]any{"table": "findings_summary", "row": row}, json.Deterministic(true))
		if err != nil {
			return nil, err
		}
		lines = append(lines, append(line, '\n'))
	}
	slices.SortFunc(lines, bytes.Compare)

	meta := map[string]any{"as_of": nil, "ledger_hash": nil}
	for _, k := range []string{"as_of", "ledger_hash"} {
		var v string
		switch err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, k).Scan(&v); {
		case err == nil:
			meta[k] = v
		case err != sql.ErrNoRows:
			return nil, err
		}
	}
	line, err := json.Marshal(map[string]any{"table": "findings_meta", "row": meta}, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	return append(lines, append(line, '\n')), nil
}
