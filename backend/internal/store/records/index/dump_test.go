package index_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

// dumpVariant is one way to build the same logical index: the order rows are inserted in (so rowids differ), the
// repository root, the provisional uid (it hashes the first-seen instant) and the values of excluded columns.
type dumpVariant struct {
	reverse bool
	root    string
	puid    string
	noise   int
}

func openDumpDB(t *testing.T) *infra.DB {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	return db
}

func dumpExec(t *testing.T, tx *infra.Tx, q string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", strings.Join(strings.Fields(q)[:3], " "), err)
	}
}

// ordered returns items in insertion order for the variant.
func ordered[T any](v dumpVariant, items ...T) []T {
	out := slices.Clone(items)
	if v.reverse {
		slices.Reverse(out)
	}
	return out
}

const (
	docD = "d_aaaaaaaaaaaaaaaaaaaa"
	docB = "b_bbbbbbbbbbbbbbbbbbbb"
)

// seedDump fills db with one logical index. Only the insertion order, the root and the excluded values differ
// between variants.
func seedDump(t *testing.T, db *infra.DB, v dumpVariant) {
	t.Helper()
	n := v.noise
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		dumpExec(t, tx, `INSERT INTO repositories (id, root_path, git_common_dir, object_format, default_ref, generation,
			fsevents_last_id, fsevents_device_uuid, last_reconciled_at, volume_kind, watch_mode)
			VALUES ('repo1', ?, ?, 'sha1', 'refs/heads/main', ?, ?, ?, ?, 'local', 'fsevents')`,
			v.root, v.root+"/.git", n, n, fmt.Sprint("dev", n), n)
		for _, p := range ordered(v, v.root, v.root+"/wt") {
			dumpExec(t, tx, `INSERT INTO worktrees (repo_id, path, is_main) VALUES ('repo1', ?, ?)`, p, p == v.root)
		}
		for _, r := range ordered(v, "refs/heads/main", "refs/heads/feature") {
			dumpExec(t, tx, `INSERT INTO refs (repo_id, name, oid, kind) VALUES ('repo1', ?, ?, 'branch')`, r, "oid-"+r)
		}
		for i, c := range ordered(v, "c1", "c2", "c3", "c4") {
			reach := c != "c4"
			dumpExec(t, tx, `INSERT INTO commits (repo_id, oid, parent_oids, tree_oid, committer_time, subject, is_reachable)
				VALUES ('repo1', ?, '[]', 't', 100, ?, ?)`, c, "subject "+c, reach)
			_ = i
		}
		for _, c := range ordered(v, "c1", "c2", "c4") {
			dumpExec(t, tx, `INSERT INTO commit_files (commit_id, path, status, file_kind)
				VALUES ((SELECT id FROM commits WHERE oid = ?), 'docs/a.md', 'A', 'knowledge')`, c)
		}
		snaps := []struct{ kind, ref, wt string }{
			{"branch", "refs/heads/main", ""}, {"branch", "refs/heads/feature", ""}, {"worktree", "", v.root + "/wt"}, {"commit", "", ""},
		}
		for _, s := range ordered(v, snaps...) {
			var tip any
			if s.kind == "commit" {
				tip = "c3"
			}
			dumpExec(t, tx, `INSERT INTO snapshots (repo_id, kind, ref_name, worktree_id, tip_commit_id, is_default, state,
				generation, last_used_at, indexed_at) VALUES ('repo1', ?, NULLIF(?, ''),
				(SELECT id FROM worktrees WHERE path = NULLIF(?, '')), (SELECT id FROM commits WHERE oid = ?), ?, 'ready', ?, ?, ?)`,
				s.kind, s.ref, s.wt, tip, s.ref == "refs/heads/main", n, n, n)
		}
		dumpExec(t, tx, `UPDATE snapshots SET base_snapshot_id = (SELECT id FROM snapshots WHERE ref_name = 'refs/heads/main')
			WHERE ref_name = 'refs/heads/feature'`)
		for _, s := range ordered(v, "ref:refs/heads/main", "ref:refs/heads/feature", "wt", "commit") {
			where := "ref_name = ?"
			arg := strings.TrimPrefix(s, "ref:")
			switch s {
			case "wt":
				where, arg = "kind = 'worktree' AND ? = ?", "wt"
			case "commit":
				where, arg = "kind = 'commit' AND ? = ?", "commit"
			}
			if strings.HasPrefix(where, "ref_name") {
				dumpExec(t, tx, `INSERT INTO snapshot_files (snapshot_id, path, content_oid, status, file_kind)
					VALUES ((SELECT id FROM snapshots WHERE `+where+`), 'docs/a.md', 'oa', 'clean', 'knowledge')`, arg)
			} else {
				dumpExec(t, tx, `INSERT INTO snapshot_files (snapshot_id, path, content_oid, status, file_kind)
					VALUES ((SELECT id FROM snapshots WHERE `+where+`), 'docs/a.md', 'oa', 'clean', 'knowledge')`, arg, arg)
			}
		}
		for _, o := range ordered(v, "oa", "ob") {
			dumpExec(t, tx, `INSERT INTO contents (content_oid, adapter_id, adapter_version, byte_size, line_count, word_count,
				normalized_sha256, minhash, structure_features, parse_ms, parsed_at) VALUES (?, 'markdown', 1, 10, 2, 3, 'sha', x'0102', '[]', ?, ?)`,
				o, float64(n), n)
			for i, h := range []string{"Intro", "Deep"} {
				dumpExec(t, tx, `INSERT INTO sections (content_id, ordinal, level, heading, section_path, start_line, end_line, start_byte,
					end_byte, word_count, body_sha256) VALUES ((SELECT id FROM contents WHERE content_oid = ?), ?, 1, ?, ?, 1, 2, 0, 9, 3, 'b')`, o, i, h, h)
				dumpExec(t, tx, `INSERT INTO simhash_bands (band, value, section_id) VALUES (?, 7, (SELECT s.id FROM sections s
					JOIN contents c ON c.id = s.content_id WHERE c.content_oid = ? AND s.ordinal = ?))`, i, o, i)
			}
			dumpExec(t, tx, `INSERT INTO minhash_bands (band, bucket, content_id) VALUES (1, 5, (SELECT id FROM contents WHERE content_oid = ?))`, o)
			for _, raw := range []string{"[x](a.md)", "[y](b.md)"} {
				dumpExec(t, tx, `INSERT INTO links (content_id, kind, raw, target_path, is_external, line, col, start_byte, end_byte)
					VALUES ((SELECT id FROM contents WHERE content_oid = ?), 'inline', ?, 'a.md', 0, 1, 1, 0, 5)`, o, raw)
			}
		}
		dumpExec(t, tx, `INSERT INTO link_resolutions (snapshot_id, link_id, status, target_doc_id)
			VALUES ((SELECT id FROM snapshots WHERE ref_name = 'refs/heads/main'),
			(SELECT l.id FROM links l JOIN contents c ON c.id = l.content_id WHERE c.content_oid = 'oa' AND l.raw = '[y](b.md)'), 'ok', ?)`, v.puid)
		for _, o := range ordered(v, "oa", "ob") {
			dumpExec(t, tx, `INSERT INTO source_parses (content_oid, language, extractor, symbol_count, parse_ms, parsed_at) VALUES (?, 'go', 'x@1', 1, ?, ?)`, o, float64(n), n)
			dumpExec(t, tx, `INSERT INTO code_symbols (content_oid, name, qualified_name, kind, start_line, end_line) VALUES (?, 'Run', 'p.Run', 'function', 1, 2)`, o)
		}
		dumpExec(t, tx, `INSERT INTO facts (snapshot_id, key, value, source_path, rule_id)
			VALUES ((SELECT id FROM snapshots WHERE ref_name = 'refs/heads/main'), 'k', 'v', 'Makefile', 'r@1')`)
		for _, d := range ordered(v, docD, docB, v.puid) {
			origin := "NULL"
			if strings.HasPrefix(d, "d_") {
				origin = "(SELECT id FROM commits WHERE oid = 'c1')"
			}
			dumpExec(t, tx, `INSERT INTO documents (id, repo_id, origin_commit_id, origin_path, adapter_id)
				VALUES (?, 'repo1', `+origin+`, ?, 'markdown')`, d, "docs/"+d[:1]+".md")
			dumpExec(t, tx, `INSERT INTO document_paths (doc_id, path, from_commit_id, via) VALUES (?, ?, (SELECT id FROM commits WHERE oid = 'c1'), 'add')`, d, "docs/"+d[:1]+".md")
			dumpExec(t, tx, `INSERT INTO snapshot_documents (snapshot_id, doc_id, path, content_id, status, intent, intent_confidence,
				intent_basis, lifecycle_base, lifecycle_base_basis, lifecycle_final)
				VALUES ((SELECT id FROM snapshots WHERE ref_name = 'refs/heads/main'), ?, ?, (SELECT id FROM contents WHERE content_oid = 'oa'),
				'clean', 'other', 0.5, 'path', 'active', 'default', ?)`, d, "docs/"+d[:1]+".md", []string{"active", "completed"}[n%2])
		}
		for _, b := range ordered(v, "mainburst", "otherburst") {
			dumpExec(t, tx, `INSERT INTO doc_bursts (repo_id, started_time, ended_time, agent_kind, branch, doc_count, ledger_session_id)
				VALUES ('repo1', ?, 9, 'claude', ?, 1, ?)`, len(b), b, fmt.Sprint("sess", n))
		}
		for _, d := range ordered(v, docD, docB) {
			dumpExec(t, tx, `INSERT INTO revisions (doc_id, commit_id, path, change, burst_id)
				VALUES (?, (SELECT id FROM commits WHERE oid = 'c1'), 'docs/a.md', 'added', (SELECT id FROM doc_bursts WHERE branch = 'mainburst'))`, d)
		}
		dumpExec(t, tx, `INSERT INTO relationships (snapshot_id, src_kind, src_id, type, dst_kind, dst_id, tier, confidence, rule_id)
			VALUES ((SELECT id FROM snapshots WHERE ref_name = 'refs/heads/main'), 'doc', ?, 'REFERENCES', 'doc', ?, 'direct', 1, 'r@1')`, v.puid, docD)
		dumpExec(t, tx, `INSERT INTO change_feed (repo_id, view_id, entity_kind, entity_id, op, at)
			VALUES ('repo1', 'primary', 'commit', 'c1', 'upsert', ?)`, n)
		dumpExec(t, tx, `INSERT INTO meta (key, value) VALUES ('noise', ?)`, strconv.Itoa(n))
		return nil
	}), "seed")
}

func dumpOf(t *testing.T, db *infra.DB) (string, string) {
	t.Helper()
	d, err := recindex.NewDumper(db)
	storetest.NoErr(t, err, "NewDumper")
	var buf bytes.Buffer
	sum, err := d.DumpDerived(t.Context(), &buf, store.DumpOptions{})
	storetest.NoErr(t, err, "DumpDerived")
	return buf.String(), sum
}

func seeded(t *testing.T, v dumpVariant) (*infra.DB, string, string) {
	t.Helper()
	db := openDumpDB(t)
	seedDump(t, db, v)
	out, sum := dumpOf(t, db)
	return db, out, sum
}

func TestDumpIsIndependentOfInsertionOrderAndEnvironment(t *testing.T) {
	t.Parallel()
	a := dumpVariant{root: "/home/a/repo", puid: "p_aaaaaaaaaaaaaaaaaaab", noise: 1}
	b := dumpVariant{reverse: true, root: "/srv/other/repo", puid: "p_zzzzzzzzzzzzzzzzzzzz", noise: 99}
	dbA, outA, sumA := seeded(t, a)
	dbB, outB, sumB := seeded(t, b)
	var idsA, idsB string
	storetest.NoErr(t, dbA.Readers().QueryRow(`SELECT group_concat(oid) FROM (SELECT oid FROM commits ORDER BY id)`).Scan(&idsA), "ids")
	storetest.NoErr(t, dbB.Readers().QueryRow(`SELECT group_concat(oid) FROM (SELECT oid FROM commits ORDER BY id)`).Scan(&idsB), "ids")
	if idsA == idsB {
		t.Fatalf("the two databases must have different rowids; commits %q both", idsA)
	}
	if outA != outB || sumA != sumB {
		t.Fatalf("dumps differ:\nA:\n%s\nB:\n%s", outA, outB)
	}
	if len(sumA) != 64 {
		t.Fatalf("sha256 = %q", sumA)
	}
	for _, want := range []string{`"table":"commits"`, `"view":"worktree:wt"`, `"view":"branch:refs/heads/main"`, `"table":"links"`, `"ordinal":2`} {
		if !strings.Contains(outA, want) {
			t.Errorf("dump lacks %s", want)
		}
	}
	for _, bad := range []string{"/home/a", "/srv/other", `"c4"`, `"commit"`, "parsed_at", "generation", "ledger_session_id", "noise"} {
		if strings.Contains(outA, bad) {
			t.Errorf("dump contains %s", bad)
		}
	}
	if strings.Contains(outA, "p_aaaaaaaaaaaaaaaaaaab") || strings.Contains(outB, "p_zzzzzzzzzzzzzzzzzzzz") {
		t.Error("a provisional uid leaked into the dump")
	}
}

func TestDumpExcludedColumnsChangeNothing(t *testing.T) {
	t.Parallel()
	db, _, want := seeded(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab", noise: 1})
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		for _, q := range []string{
			`UPDATE repositories SET generation = 77, fsevents_last_id = 5, fsevents_device_uuid = 'x', last_reconciled_at = 9`,
			`UPDATE snapshots SET generation = 77, last_used_at = 5, indexed_at = 6`,
			`UPDATE contents SET parsed_at = 12345, parse_ms = 99.5`,
			`UPDATE source_parses SET parsed_at = 12345, parse_ms = 99.5`,
			`UPDATE commits SET subject = subject WHERE 0`,
			`UPDATE doc_bursts SET ledger_session_id = 'other'`,
			`UPDATE snapshot_documents SET lifecycle_final = 'completed', authority_label = 'current', is_session_artifact = 1`,
			`UPDATE commits SET subject = 'edited' WHERE oid = 'c4'`,
			`INSERT INTO change_feed (repo_id, view_id, entity_kind, entity_id, op, at) VALUES ('repo1', 'primary', 'x', 'y', 'upsert', 1)`,
			`UPDATE meta SET value = 'changed'`,
		} {
			dumpExec(t, tx, q)
		}
		return nil
	}), "update")
	if _, got := dumpOf(t, db); got != want {
		t.Fatal("changing an excluded column changed the dump")
	}
}

func TestDumpedColumnChangesTheHash(t *testing.T) {
	t.Parallel()
	for _, q := range []string{
		`UPDATE commits SET subject = 'edited' WHERE oid = 'c1'`,
		`UPDATE refs SET oid = 'moved' WHERE name = 'refs/heads/main'`,
		`UPDATE snapshot_files SET status = 'modified' WHERE path = 'docs/a.md' AND snapshot_id = (SELECT id FROM snapshots WHERE kind = 'worktree')`,
		`UPDATE contents SET title = 'T' WHERE content_oid = 'oa'`,
		`UPDATE sections SET heading = 'Other' WHERE ordinal = 1`,
		`UPDATE links SET raw = '[z](c.md)' WHERE raw = '[x](a.md)'`,
		`UPDATE link_resolutions SET status = 'missing_file'`,
		`UPDATE facts SET value = 'w'`,
		`UPDATE documents SET origin_path = 'docs/moved.md' WHERE id LIKE 'd_%'`,
		`UPDATE revisions SET change = 'modified' WHERE doc_id LIKE 'b_%'`,
		`UPDATE doc_bursts SET doc_count = 5 WHERE branch = 'mainburst'`,
		`UPDATE relationships SET confidence = 0.5`,
		`UPDATE simhash_bands SET value = 8`,
		`UPDATE worktrees SET is_locked = 1 WHERE is_main = 0`,
		`UPDATE code_symbols SET name = 'Other'`,
	} {
		db, _, base := seeded(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
		storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error { dumpExec(t, tx, q); return nil }), q)
		if _, got := dumpOf(t, db); got == base {
			t.Errorf("%s did not change the dump", q)
		}
	}
}

func TestDumpProvisionalUIDsFollowThePath(t *testing.T) {
	t.Parallel()
	_, outA, _ := seeded(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab"})
	_, outB, _ := seeded(t, dumpVariant{root: "/r", puid: "p_cccccccccccccccccccc"})
	if outA != outB {
		t.Fatal("two provisional uids of the same path dump differently")
	}
	if n := strings.Count(outA, `"id":"p_`); n != 1 {
		t.Fatalf("documents rows with a p_ id = %d, want 1", n)
	}
	if !strings.Contains(outA, `"d_aaaaaaaaaaaaaaaaaaaa"`) || !strings.Contains(outA, `"b_bbbbbbbbbbbbbbbbbbbb"`) {
		t.Error("d_ and b_ uids must be kept")
	}
	// Normalised everywhere a document uid appears.
	for _, table := range []string{"document_paths", "snapshot_documents", "link_resolutions", "relationships"} {
		var line string
		for l := range strings.SplitSeq(outA, "\n") {
			if strings.Contains(l, `"table":"`+table+`"`) && strings.Contains(l, `"p_`) {
				line = l
			}
		}
		if line == "" {
			t.Errorf("%s has no normalised p_ uid", table)
		}
	}
}

func TestDumpRejectsUnknownLayer(t *testing.T) {
	t.Parallel()
	db := openDumpDB(t)
	d, err := recindex.NewDumper(db)
	storetest.NoErr(t, err, "NewDumper")
	_, err = d.DumpDerived(t.Context(), &bytes.Buffer{}, store.DumpOptions{Layers: []store.DumpLayer{store.DumpL1, "l3"}})
	if !errors.Is(err, store.ErrDumpLayer) {
		t.Fatalf("err = %v, want ErrDumpLayer", err)
	}
	for _, layers := range [][]store.DumpLayer{{store.DumpL1}, {store.DumpL2}, {store.DumpL1, store.DumpL2}} {
		if _, err := d.DumpDerived(context.Background(), &bytes.Buffer{}, store.DumpOptions{Layers: layers}); err != nil {
			t.Fatalf("empty database, %v: %v", layers, err)
		}
	}
}

// TestDumpCoversSchema fails when a table of the index schema is neither dumped nor excluded with a reason, so a
// later milestone cannot add a table and forget the dump, and when a list names a table the schema no longer has.
func TestDumpCoversSchema(t *testing.T) {
	t.Parallel()
	db := openDumpDB(t)
	rows, err := db.Readers().Query(`SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	storetest.NoErr(t, err, "tables")
	defer func() { _ = rows.Close() }()
	var all []string
	for rows.Next() {
		var n string
		storetest.NoErr(t, rows.Scan(&n), "scan")
		all = append(all, n)
	}
	storetest.NoErr(t, rows.Err(), "rows")
	dumped, excluded, summarised := recindex.DumpedTables(), recindex.ExcludedTables(), recindex.SummarisedTables()
	isShadow := func(n string) bool { // an fts5 table's own storage: fts_x_data, _idx, _content, _docsize, _config
		for virtual := range excluded {
			if strings.HasPrefix(virtual, "fts_") && strings.HasPrefix(n, virtual+"_") {
				return true
			}
		}
		return false
	}
	seen := map[string]bool{}
	for _, n := range all {
		seen[n] = true
		_, isDumped := dumped[n]
		_, isExcluded := excluded[n]
		_, isSummarised := summarised[n]
		lists := 0
		for _, in := range []bool{isDumped, isExcluded, isSummarised} {
			if in {
				lists++
			}
		}
		switch {
		case strings.HasPrefix(n, "sqlite_"), isShadow(n):
		case lists > 1:
			t.Errorf("table %s is in more than one of dumpTables, dumpExcluded and dumpSummarised", n)
		case lists == 0:
			t.Errorf("table %s is in none of dumpTables, dumpExcluded and dumpSummarised: add it to one in dump.go", n)
		}
	}
	for n := range dumped {
		if !seen[n] {
			t.Errorf("dumpTables names %s, which the schema does not have", n)
		}
	}
	for name, list := range map[string]map[string]string{"dumpExcluded": excluded, "dumpSummarised": summarised} {
		for n, why := range list {
			if !seen[n] {
				t.Errorf("%s names %s, which the schema does not have", name, n)
			}
			if strings.TrimSpace(why) == "" {
				t.Errorf("table %s of %s has no reason", n, name)
			}
		}
	}
}

// Content only a commit snapshot (an on-demand cache) or an unreachable commit refers to is not dumped: a cold index
// never holds it, an incremental one may.
func TestDumpLeavesOutContentOnlyACommitSnapshotReferences(t *testing.T) {
	t.Parallel()
	db, out, want := seeded(t, dumpVariant{root: "/r", puid: "p_aaaaaaaaaaaaaaaaaaab", noise: 1})
	storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
		dumpExec(t, tx, `INSERT INTO contents (content_oid, adapter_id, adapter_version, byte_size, line_count, word_count,
			normalized_sha256, minhash, structure_features, parse_ms, parsed_at) VALUES ('ocache', 'markdown', 1, 10, 2, 3, 'sha', x'0102', '[]', 1, 1)`)
		dumpExec(t, tx, `INSERT INTO sections (content_id, ordinal, level, heading, section_path, start_line, end_line, start_byte,
			end_byte, word_count, body_sha256) VALUES ((SELECT id FROM contents WHERE content_oid = 'ocache'), 0, 1, 'H', 'H', 1, 2, 0, 9, 3, 'b')`)
		dumpExec(t, tx, `INSERT INTO minhash_bands (band, bucket, content_id) VALUES (1, 5, (SELECT id FROM contents WHERE content_oid = 'ocache'))`)
		dumpExec(t, tx, `INSERT INTO links (content_id, kind, raw, target_path, is_external, line, col, start_byte, end_byte)
			VALUES ((SELECT id FROM contents WHERE content_oid = 'ocache'), 'inline', '[z](z.md)', 'z.md', 0, 1, 1, 0, 5)`)
		dumpExec(t, tx, `INSERT INTO source_parses (content_oid, language, extractor, symbol_count, parse_ms, parsed_at) VALUES ('ocache', 'go', 'x@1', 1, 1, 1)`)
		dumpExec(t, tx, `INSERT INTO code_symbols (content_oid, name, qualified_name, kind, start_line, end_line) VALUES ('ocache', 'Z', 'p.Z', 'function', 1, 2)`)
		dumpExec(t, tx, `INSERT INTO snapshot_files (snapshot_id, path, content_oid, status, file_kind)
			VALUES ((SELECT id FROM snapshots WHERE kind = 'commit'), 'docs/z.md', 'ocache', 'clean', 'knowledge')`)
		return nil
	}), "seed cache")
	got, sum := dumpOf(t, db)
	if sum != want || got != out || strings.Contains(got, "ocache") {
		t.Fatal("content referenced only by a commit snapshot changed the dump")
	}
}
