package index_test

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/storetest"
)

// seedM5 adds claims, a decision with an option and a visibility row to the seeded index, inserting in the given
// order so the rowids differ between variants.
func seedM5(t *testing.T, db *infra.DB, reverse bool) {
	t.Helper()
	claims := [][]any{{"k1", 0, 5}, {"k1", 40, 50}, {"k2", 10, 20}}
	if reverse {
		claims = [][]any{claims[2], claims[1], claims[0]}
	}
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		for _, c := range claims {
			dumpExec(t, tx, `INSERT INTO claims (content_id, doc_id, claim_key, value_signature, text, checkable_tokens, assertion,
				start_byte, end_byte, extractor, basis) VALUES ((SELECT id FROM contents WHERE content_oid = 'oa'), ?, ?, 'v', 't', '[]',
				'asserted', ?, ?, 'rule:x@1', 'observed')`, docD, c[0], c[1], c[2])
		}
		dumpExec(t, tx, `INSERT INTO decisions (repo_id, key, title, status, source_kind, source_content_id, basis)
			VALUES ('repo1', 'dec1', 'T', 'accepted', 'adr', (SELECT id FROM contents WHERE content_oid = 'oa'), 'observed')`)
		dumpExec(t, tx, `INSERT INTO decision_options (decision_id, ordinal, title, outcome)
			VALUES ((SELECT id FROM decisions WHERE key = 'dec1'), 0, 'O', 'chosen')`)
		dumpExec(t, tx, `INSERT INTO knowledge_visibility (snapshot_id, entity_kind, entity_id)
			SELECT s.id, 'decision', (SELECT id FROM decisions WHERE key = 'dec1') FROM snapshots s WHERE s.kind <> 'commit' LIMIT 1`)
		return nil
	}), "seed m5")
}

func TestDumpM5TablesUseNaturalKeys(t *testing.T) {
	var sums []string
	for _, rev := range []bool{false, true} {
		db := openDumpDB(t)
		seedDump(t, db, dumpVariant{root: "/r", puid: "p_1"})
		seedM5(t, db, rev)
		out, sum := dumpOf(t, db)
		sums = append(sums, sum)
		for _, want := range []string{`"table":"claims"`, `"table":"decisions"`, `"table":"decision_options"`, `"table":"knowledge_visibility"`} {
			if !strings.Contains(out, want) {
				t.Fatalf("dump lacks %s", want)
			}
		}
		if !strings.Contains(out, `"ordinal":1`) {
			t.Fatal("second claim of a key lacks ordinal 1")
		}
	}
	if sums[0] != sums[1] {
		t.Fatal("M5 tables dump differently when inserted in another order")
	}
}
