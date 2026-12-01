package index_test

import (
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

const m5MainSnap = `(SELECT id FROM snapshots WHERE ref_name = 'refs/heads/main')`

// seedM5All fills every M5 L1 table and the M5 L2 tables (which the dump must ignore). The rows are inserted in the
// given order (rowids differ) and the provisional uid and the L2-only columns come from the variant.
func seedM5All(t *testing.T, db *infra.DB, v dumpVariant, coverage string) {
	t.Helper()
	oa := `(SELECT id FROM contents WHERE content_oid = 'oa')`
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		for _, k := range ordered(v, "k1", "k2", "k3") {
			dumpExec(t, tx, `INSERT INTO claims (content_id, doc_id, claim_key, value_signature, text, checkable_tokens, assertion,
				start_byte, end_byte, extractor, basis) VALUES (`+oa+`, ?, ?, 'v', 't', '[]', 'asserted', ?, ?, 'rule:x@1', 'observed')`,
				docD, k, len(k)*3, len(k)*3+2)
		}
		dumpExec(t, tx, `INSERT INTO epistemic_vocab (repo_id, label, maps_to, occurrences, doc_count, adopted, examples)
			VALUES ('repo1', 'INFERRED', 'hedged', 6, 2, 1, '[]')`)
		dumpExec(t, tx, `INSERT INTO evidence (kind, snapshot_id, path, start_line, end_line, rule_id) VALUES ('path_mention', `+m5MainSnap+`, 'a.go', 1, 2, 'r@1')`)
		for _, k := range ordered(v, "k1", "k2") {
			dumpExec(t, tx, `INSERT INTO claim_evidence (claim_id, snapshot_id, evidence_id, stance, tier, confidence)
				VALUES ((SELECT id FROM claims WHERE claim_key = ?), `+m5MainSnap+`, (SELECT id FROM evidence WHERE path = 'a.go'), 'supports', 'direct', 0.9)`, k)
			dumpExec(t, tx, `INSERT INTO claim_states (claim_id, snapshot_id, state, basis)
				VALUES ((SELECT id FROM claims WHERE claim_key = ?), `+m5MainSnap+`, 'supported', 'observed')`, k)
		}
		dumpExec(t, tx, `INSERT INTO directives (content_id, doc_id, directive_key, text, line, modality, subject_tokens, agents, is_absolute, rule_id)
			VALUES (`+oa+`, ?, 'dk', 'never x', 3, 'must_not', '[]', '["*"]', 1, 'r@1')`, docD)
		dumpExec(t, tx, `INSERT INTO instruction_stacks (snapshot_id, agent, directory, stack, tokens_est)
			VALUES (`+m5MainSnap+`, 'claude-code', '.', ?, 10)`, fmt.Sprintf(`[{"doc_id":"%s","path":"docs/p.md"}]`, v.puid))
		for _, k := range ordered(v, "sysA", "sysB") {
			dumpExec(t, tx, `INSERT INTO subsystems (snapshot_id, key, title, title_basis, kind, status, root_paths, source_files, source_lines,
				coverage, derivation) VALUES (`+m5MainSnap+`, ?, ?, 'path', 'module', 'implemented', '[]', 1, 2, ?, '{}')`, k, k, coverage)
		}
		dumpExec(t, tx, `INSERT INTO entity_members (snapshot_id, owner_kind, owner_id, member_kind, member_id, weight, tier, reason)
			VALUES (`+m5MainSnap+`, 'subsystem', (SELECT id FROM subsystems WHERE key = 'sysB'), 'doc', ?, 1, 'direct', 'r')`, v.puid)
		for _, k := range ordered(v, "decA", "decB") {
			dumpExec(t, tx, `INSERT INTO decisions (repo_id, key, title, status, source_kind, source_content_id, basis)
				VALUES ('repo1', ?, 'T', 'accepted', 'adr', `+oa+`, 'observed')`, k)
			dumpExec(t, tx, `INSERT INTO decision_options (decision_id, ordinal, title, outcome)
				VALUES ((SELECT id FROM decisions WHERE key = ?), 0, 'O', 'chosen')`, k)
		}
		dumpExec(t, tx, `INSERT INTO decision_effective (repo_id, key, effective_basis, effective_status)
			VALUES ('repo1', 'decA', 'observed', 'accepted')`)
		dumpExec(t, tx, `INSERT INTO ideas (repo_id, key, title, status, source_content_id, extractor, basis)
			VALUES ('repo1', 'idea1', 'I', 'proposed', `+oa+`, 'rule:x@1', 'observed')`)
		dumpExec(t, tx, `INSERT INTO knowledge_visibility (snapshot_id, entity_kind, entity_id)
			VALUES (`+m5MainSnap+`, 'idea', (SELECT id FROM ideas WHERE key = 'idea1'))`)
		dumpExec(t, tx, `INSERT INTO knowledge_visibility (snapshot_id, entity_kind, entity_id)
			VALUES (`+m5MainSnap+`, 'decision', (SELECT id FROM decisions WHERE key = 'decB'))`)
		dumpExec(t, tx, `INSERT INTO change_reports (old_content_oid, new_content_oid, rule_version, report, rewrite_ratio)
			VALUES ('oa', 'ob', 1, '{}', 0.25)`)
		dumpExec(t, tx, `INSERT INTO cochange_stats (repo_id, doc_id, scope_kind, scope_id, scope_changes, co_updates, missed_since_doc_change,
			p_update, lift, through_commit_oid) VALUES ('repo1', ?, 'file', 'a.go', 4, 2, 1, 0.5, 2.0, 'c1')`, docD)
		return nil
	}), "seed m5 all")
}

func m5All(t *testing.T, v dumpVariant) (*infra.DB, string, string) {
	t.Helper()
	db := openDumpDB(t)
	seedDump(t, db, v)
	seedM5All(t, db, v, "missing")
	out, sum := dumpOf(t, db)
	return db, out, sum
}

var m5L1Tables = []string{"claims", "epistemic_vocab", "claim_evidence", "directives", "instruction_stacks", "subsystems",
	"entity_members", "decisions", "decision_options", "ideas", "knowledge_visibility", "change_reports", "cochange_stats"}

func TestDumpM5EveryL1TableAppearsAndL2TablesDoNot(t *testing.T) {
	t.Parallel()
	_, out, _ := m5All(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	for _, tb := range m5L1Tables {
		if !strings.Contains(out, `"table":"`+tb+`"`) {
			t.Errorf("dump lacks M5 L1 table %s", tb)
		}
	}
	for _, tb := range []string{"claim_states", "claim_refutations", "decision_effective", "capsules", "briefings", "health_reports"} {
		if strings.Contains(out, `"table":"`+tb+`"`) {
			t.Errorf("dump contains M5 L2 table %s", tb)
		}
		if _, ok := recindex.SummarisedTables()[tb]; !ok {
			if _, ok := recindex.ExcludedTables()[tb]; !ok {
				t.Errorf("%s is neither summarised nor excluded", tb)
			}
		}
	}
}

func TestDumpM5IndependentOfInsertionOrderAndProvisionalUID(t *testing.T) {
	t.Parallel()
	_, o1, s1 := m5All(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	_, o2, s2 := m5All(t, dumpVariant{reverse: true, root: "/other", puid: "p_zzzzzzzzzzzzzzzzzzzz", noise: 9})
	if s1 != s2 || o1 != o2 {
		t.Fatal("M5 L1 dump depends on insertion order, root, provisional uid or excluded columns")
	}
}

func TestDumpM5DumpIsRepeatable(t *testing.T) {
	t.Parallel()
	db, o1, s1 := m5All(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	o2, s2 := dumpOf(t, db)
	if o1 != o2 || s1 != s2 {
		t.Fatal("two dumps of the same index differ")
	}
}

func TestDumpM5L2TablesAndExcludedColumnsChangeNothing(t *testing.T) {
	t.Parallel()
	db, _, want := m5All(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		for _, q := range []string{
			`UPDATE claim_states SET state = 'drifted'`,
			`UPDATE decision_effective SET effective_status = 'superseded'`,
			`UPDATE subsystems SET coverage = 'documented', canonical_doc_id = 'd_x'`,
		} {
			dumpExec(t, tx, q)
		}
		return nil
	}), "update")
	if _, got := dumpOf(t, db); got != want {
		t.Fatal("changing an L2 table or an L2 column changed the L1 dump")
	}
}

func TestDumpM5DumpedColumnChangesTheHash(t *testing.T) {
	t.Parallel()
	for _, q := range []string{
		`UPDATE claims SET text = 'changed' WHERE claim_key = 'k1'`,
		`UPDATE claims SET start_byte = 100, end_byte = 101 WHERE claim_key = 'k1'`,
		`UPDATE epistemic_vocab SET adopted = 0`,
		`UPDATE claim_evidence SET stance = 'contradicts'`,
		`UPDATE claim_evidence SET confidence = 0.1`,
		`UPDATE directives SET modality = 'should'`,
		`UPDATE instruction_stacks SET tokens_est = 11`,
		`UPDATE subsystems SET title = 'Other' WHERE key = 'sysA'`,
		`UPDATE entity_members SET weight = 0.5`,
		`UPDATE decisions SET status = 'rejected' WHERE key = 'decA'`,
		`UPDATE decision_options SET outcome = 'rejected' WHERE decision_id = (SELECT id FROM decisions WHERE key = 'decA')`,
		`UPDATE ideas SET status = 'deferred'`,
		`DELETE FROM knowledge_visibility WHERE entity_kind = 'idea'`,
		`UPDATE change_reports SET rewrite_ratio = 0.5`,
		`UPDATE cochange_stats SET lift = 3.0`,
	} {
		db, _, base := m5All(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
		storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error { dumpExec(t, tx, q); return nil }), q)
		if _, got := dumpOf(t, db); got == base {
			t.Errorf("%s did not change the dump", q)
		}
	}
}

func TestDumpM5KnowledgeVisibilityAndMembersUseKeysNotRowids(t *testing.T) {
	t.Parallel()
	_, out, _ := m5All(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	for _, want := range []string{`"entity_key":"decB@oa"`, `"entity_key":"idea1@oa"`, `"owner_key":"sysB"`} {
		if !strings.Contains(out, want) {
			t.Errorf("dump lacks %s", want)
		}
	}
	if strings.Contains(out, "p_aaaaaaaaaaaaaaaaaaab") {
		t.Error("provisional uid leaked into the dump (instruction stack or member)")
	}
}

func TestDumpM5ClaimOrdinalFollowsPositionNotInsertion(t *testing.T) {
	t.Parallel()
	db := openDumpDB(t)
	seedDump(t, db, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		for _, p := range [][]int{{50, 60}, {0, 9}, {20, 30}} {
			dumpExec(t, tx, `INSERT INTO claims (content_id, doc_id, claim_key, value_signature, text, checkable_tokens, assertion,
				start_byte, end_byte, extractor, basis) VALUES ((SELECT id FROM contents WHERE content_oid = 'oa'), ?, 'same', 'v',
				?, '[]', 'asserted', ?, ?, 'rule:x@1', 'observed')`, docD, fmt.Sprint("at", p[0]), p[0], p[1])
		}
		return nil
	}), "seed")
	out, _ := dumpOf(t, db)
	for text, ord := range map[string]string{"at0": `"ordinal":1`, "at20": `"ordinal":2`, "at50": `"ordinal":3`} {
		found := false
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, `"text":"`+text+`"`) {
				found = true
				if !strings.Contains(l, ord) {
					t.Errorf("claim %s lacks %s: %s", text, ord, l)
				}
			}
		}
		if !found {
			t.Errorf("claim %s missing from the dump", text)
		}
	}
}

func TestDumpM5LeavesOutKnowledgeOfUnreachableContent(t *testing.T) {
	t.Parallel()
	db, out, want := m5All(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		dumpExec(t, tx, `INSERT INTO contents (content_oid, adapter_id, adapter_version, byte_size, line_count, word_count,
			normalized_sha256, minhash, structure_features, parse_ms, parsed_at) VALUES ('ocache', 'markdown', 1, 10, 2, 3, 'sha', x'0102', '[]', 1, 1)`)
		c := `(SELECT id FROM contents WHERE content_oid = 'ocache')`
		dumpExec(t, tx, `INSERT INTO claims (content_id, doc_id, claim_key, value_signature, text, checkable_tokens, assertion, start_byte, end_byte, extractor, basis)
			VALUES (`+c+`, ?, 'kc', 'v', 't', '[]', 'asserted', 0, 1, 'rule:x@1', 'observed')`, docD)
		dumpExec(t, tx, `INSERT INTO directives (content_id, doc_id, directive_key, text, line, modality, subject_tokens, agents, is_absolute, rule_id)
			VALUES (`+c+`, ?, 'dkc', 'x', 1, 'must', '[]', '["*"]', 0, 'r@1')`, docD)
		dumpExec(t, tx, `INSERT INTO decisions (repo_id, key, title, status, source_kind, source_content_id, basis)
			VALUES ('repo1', 'deccache', 'T', 'accepted', 'adr', `+c+`, 'observed')`)
		dumpExec(t, tx, `INSERT INTO decision_options (decision_id, ordinal, title, outcome)
			VALUES ((SELECT id FROM decisions WHERE key = 'deccache'), 0, 'O', 'chosen')`)
		dumpExec(t, tx, `INSERT INTO ideas (repo_id, key, title, status, source_content_id, extractor, basis)
			VALUES ('repo1', 'ideacache', 'I', 'proposed', `+c+`, 'rule:x@1', 'observed')`)
		return nil
	}), "seed cache")
	got, sum := dumpOf(t, db)
	if sum != want || got != out {
		t.Fatal("knowledge of content no dumped snapshot refers to changed the dump")
	}
}

func TestDumpM5EmptyM5TablesDumpCleanly(t *testing.T) {
	t.Parallel()
	_, out, _ := seeded(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	for _, tb := range m5L1Tables {
		if strings.Contains(out, `"table":"`+tb+`"`) {
			t.Errorf("empty table %s produced rows", tb)
		}
	}
}
