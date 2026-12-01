package index_test

import (
	"bytes"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

const mainSnap = `(SELECT id FROM snapshots WHERE ref_name = 'refs/heads/main')`

// seedM4 adds M4's rows to a seeded index: two L1 evidence rows (one cited by the relationship), and two findings
// with L2 evidence, inserted in reverse order when v.reverse is set so the rowids differ.
func seedM4(t *testing.T, db *infra.DB, v dumpVariant) {
	t.Helper()
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		for _, p := range ordered(v, "docs/a.md", "docs/b.md") {
			dumpExec(t, tx, `INSERT INTO evidence (kind, snapshot_id, path, start_line, excerpt, layer, rule_id)
				VALUES ('link', `+mainSnap+`, ?, 3, 'x', 'L1', 'refs@1')`, p)
		}
		dumpExec(t, tx, `UPDATE relationships SET evidence_id = (SELECT id FROM evidence WHERE path = 'docs/b.md')`)
		for _, f := range ordered(v, "fp-1", "fp-2") {
			dumpExec(t, tx, `INSERT INTO findings (snapshot_id, fingerprint, rule_id, rule_version, category, severity, default_state,
				subject_kind, subject_id, title, explanation, evidence_hash, basis, detected_at)
				VALUES (`+mainSnap+`, ?, 'orphan@1', 1, 'orphan', 'low', 'suspected', 'doc', ?, 't', '{}', 'h', 'observed', ?)`,
				f, docD, 1000+v.noise)
			for _, e := range ordered(v, "e1", "e2") {
				dumpExec(t, tx, `INSERT INTO evidence (kind, snapshot_id, path, commit_oid, start_line, layer, rule_id)
					VALUES ('location', `+mainSnap+`, 'docs/a.md', ?, 1, 'L2', 'orphan@1')`, e+f)
				dumpExec(t, tx, `INSERT INTO finding_evidence (finding_id, evidence_id) VALUES (
					(SELECT id FROM findings WHERE fingerprint = ?), (SELECT id FROM evidence WHERE commit_oid = ?))`, f, e+f)
			}
		}
		dumpExec(t, tx, `INSERT INTO meta (key, value) VALUES ('as_of', '1700000000000'), ('ledger_hash', 'abc')`)
		dumpExec(t, tx, `INSERT INTO doc_scores (snapshot_id, doc_id, age_days, baseline_kind, freshness_band, validity, authority,
			explanation, as_of) VALUES (`+mainSnap+`, ?, ?, 'creation', 'fresh', 'unknown', 1, '{}', 1)`, docD, float64(v.noise))
		return nil
	}), "seedM4")
}

func m4Seeded(t *testing.T, v dumpVariant) *infra.DB {
	t.Helper()
	db := openDumpDB(t)
	seedDump(t, db, v)
	seedM4(t, db, v)
	return db
}

func dumpLayers(t *testing.T, db *infra.DB, layers ...store.DumpLayer) (string, string) {
	t.Helper()
	d, err := recindex.NewDumper(db)
	storetest.NoErr(t, err, "NewDumper")
	var buf bytes.Buffer
	sum, err := d.DumpDerived(t.Context(), &buf, store.DumpOptions{Layers: layers})
	storetest.NoErr(t, err, "DumpDerived")
	return buf.String(), sum
}

func TestDumpM4InsertionOrderChangesNothing(t *testing.T) {
	t.Parallel()
	a := dumpVariant{root: "/home/a/repo", puid: "p_aaaaaaaaaaaaaaaaaaab", noise: 1}
	b := dumpVariant{reverse: true, root: "/srv/other/repo", puid: "p_zzzzzzzzzzzzzzzzzzzz", noise: 99}
	dbA, dbB := m4Seeded(t, a), m4Seeded(t, b)
	for _, layers := range [][]store.DumpLayer{{store.DumpL1}, {store.DumpL2}, {store.DumpL1, store.DumpL2}} {
		outA, sumA := dumpLayers(t, dbA, layers...)
		outB, sumB := dumpLayers(t, dbB, layers...)
		if sumA != sumB || outA != outB {
			t.Errorf("layers %v differ between insertion orders:\n%s\n---\n%s", layers, outA, outB)
		}
	}
	out, _ := dumpLayers(t, dbA, store.DumpL1, store.DumpL2)
	for _, want := range []string{
		`"table":"evidence"`, `"evidence_ref":"{`, `"table":"findings_summary"`,
		`"table":"findings_meta"`, `"as_of":"1700000000000"`, `"ledger_hash":"abc"`, `"layers":["l1","l2"]`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dump lacks %s", want)
		}
	}
	for _, not := range []string{`"table":"doc_scores"`, `"table":"findings"`, `"table":"finding_evidence"`} {
		if strings.Contains(out, not) {
			t.Errorf("dump holds %s", not)
		}
	}
}

func TestDumpL2OnlyChangeLeavesL1Alone(t *testing.T) {
	t.Parallel()
	db := m4Seeded(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab", noise: 1})
	_, l1 := dumpLayers(t, db, store.DumpL1)
	_, l2 := dumpLayers(t, db, store.DumpL2)
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		dumpExec(t, tx, `UPDATE findings SET severity = 'high' WHERE fingerprint = 'fp-1'`)
		dumpExec(t, tx, `UPDATE doc_scores SET age_days = 50`)
		dumpExec(t, tx, `UPDATE meta SET value = 'def' WHERE key = 'ledger_hash'`)
		return nil
	}), "L2 change")
	_, l1After := dumpLayers(t, db, store.DumpL1)
	_, l2After := dumpLayers(t, db, store.DumpL2)
	if l1 != l1After {
		t.Error("an L2-only change changed the L1 dump")
	}
	if l2 == l2After {
		t.Error("a changed severity and ledger_hash left the findings summary alone")
	}
}

func TestDumpSummaryFollowsFindingsAndEvidence(t *testing.T) {
	t.Parallel()
	v := dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab", noise: 1}
	_, base := dumpLayers(t, m4Seeded(t, v), store.DumpL2)
	_, again := dumpLayers(t, m4Seeded(t, v), store.DumpL2)
	if base != again {
		t.Error("two identical cold runs give different summaries")
	}
	for name, q := range map[string]string{
		"severity":       `UPDATE findings SET severity = 'critical' WHERE fingerprint = 'fp-2'`,
		"evidence line":  `UPDATE evidence SET start_line = 9 WHERE commit_oid = 'e1fp-1'`,
		"evidence ref":   `UPDATE evidence SET commit_oid = 'zz' WHERE commit_oid = 'e2fp-2'`,
		"evidence link":  `DELETE FROM finding_evidence WHERE evidence_id = (SELECT id FROM evidence WHERE commit_oid = 'e1fp-2')`,
		"default state":  `UPDATE findings SET default_state = 'confirmed' WHERE fingerprint = 'fp-1'`,
		"rule":           `UPDATE findings SET rule_id = 'orphan@2' WHERE fingerprint = 'fp-1'`,
		"finding gone":   `DELETE FROM findings WHERE fingerprint = 'fp-1'`,
		"as_of":          `UPDATE meta SET value = '1' WHERE key = 'as_of'`,
		"detected_at ok": ``,
	} {
		db := m4Seeded(t, v)
		if q != "" {
			storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error { dumpExec(t, tx, q); return nil }), name)
		} else {
			storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
				dumpExec(t, tx, `UPDATE findings SET detected_at = 5, explanation = '{"x":1}', title = 'other'`)
				return nil
			}), name)
		}
		_, sum := dumpLayers(t, db, store.DumpL2)
		if (q == "") != (sum == base) {
			t.Errorf("%s: summary equal to base = %v", name, sum == base)
		}
	}
}

func TestDumpL1EvidenceIsDumped(t *testing.T) {
	t.Parallel()
	v := dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab", noise: 1}
	for name, q := range map[string]string{
		"evidence row":      `UPDATE evidence SET excerpt = 'changed' WHERE path = 'docs/a.md' AND layer = 'L1'`,
		"cited evidence":    `UPDATE evidence SET start_line = 8 WHERE path = 'docs/b.md'`,
		"relationship link": `UPDATE relationships SET evidence_id = (SELECT id FROM evidence WHERE path = 'docs/a.md' AND layer = 'L1')`,
	} {
		db := m4Seeded(t, v)
		_, base := dumpLayers(t, db, store.DumpL1)
		storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error { dumpExec(t, tx, q); return nil }), name)
		if _, sum := dumpLayers(t, db, store.DumpL1); sum == base {
			t.Errorf("%s did not change the L1 dump", name)
		}
	}
}
