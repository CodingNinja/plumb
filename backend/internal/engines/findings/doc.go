// Package findings is the pure core of the L2 findings engine (APP_DESIGN §10.12, §9.1.1, §9.1.2, §10.8): it turns
// every candidate the rule engines emitted into a finding through engine.NewFinding (refused without evidence;
// the engine never invents evidence), raises the severity of findings on instruction files by one step, sets
// first_seen_commit and detected_at, computes the fingerprint aliases that let ledger states follow doc_aliases,
// and diffs the result against the previous run. The derive package's eng_findings.go reads the inputs and writes
// the rows.
package findings
