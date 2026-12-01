package index

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/classify"
)

const specPath = "../../../../../design/APP_DESIGN.md"

// specHeading is the heading above the SQL block this package copies.
const specHeading = "## 9.2 "

func openMigrated(t *testing.T) *sql.DB {
	t.Helper()
	db, err := infra.Open(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := migrate.Apply(t.Context(), db, Migrations(), migrate.Options{}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	return db
}

func exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func count(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(t.Context(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// specNames parses the table and index names out of the spec's SQL block under specHeading.
func specNames(t *testing.T) (tables, indexes []string) {
	t.Helper()
	b, err := os.ReadFile(specPath)
	if err != nil {
		t.Skipf("design/ not reachable: %v", err)
	}
	_, after, ok := strings.Cut(string(b), "\n"+specHeading)
	if !ok {
		t.Fatalf("heading %q not found in the spec", specHeading)
	}
	_, block, ok := strings.Cut(after, "```sql\n")
	if !ok {
		t.Fatalf("no sql block under %q", specHeading)
	}
	block, _, ok = strings.Cut(block, "\n```")
	if !ok {
		t.Fatalf("unterminated sql block under %q", specHeading)
	}
	block = regexp.MustCompile(`--[^\n]*`).ReplaceAllString(block, "")
	for _, m := range regexp.MustCompile(`CREATE (?:VIRTUAL )?TABLE (\w+)`).FindAllStringSubmatch(block, -1) {
		tables = append(tables, m[1])
	}
	for _, m := range regexp.MustCompile(`CREATE (?:UNIQUE )?INDEX (\w+)`).FindAllStringSubmatch(block, -1) {
		indexes = append(indexes, m[1])
	}
	if len(tables) == 0 {
		t.Fatal("no tables parsed from the spec block")
	}
	return tables, indexes
}

func TestSpecObjectsExist(t *testing.T) {
	tables, indexes := specNames(t)
	db := openMigrated(t)
	have := map[string]bool{}
	rows, err := db.QueryContext(t.Context(), `SELECT name FROM sqlite_master WHERE type IN ('table','index')`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		have[n] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, n := range slices.Concat(tables, indexes) {
		if !have[n] {
			t.Errorf("%s from the spec is missing from the migrated schema", n)
		}
	}
}

func TestEveryTableIsStrict(t *testing.T) {
	db := openMigrated(t)
	rows, err := db.QueryContext(t.Context(), `SELECT name, strict FROM pragma_table_list WHERE schema='main' AND type='table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	n := 0
	for rows.Next() {
		var name string
		var strict int
		if err := rows.Scan(&name, &strict); err != nil {
			t.Fatal(err)
		}
		n++
		if strict != 1 {
			t.Errorf("table %s is not STRICT", name)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no tables")
	}
}

func TestForeignKeysOn(t *testing.T) {
	if got := count(t, openMigrated(t), `PRAGMA foreign_keys`); got != 1 {
		t.Fatalf("foreign_keys = %d", got)
	}
}

func TestMigrationsTwiceIsNoOp(t *testing.T) {
	db := openMigrated(t)
	done, err := migrate.Apply(t.Context(), db, Migrations(), migrate.Options{})
	if err != nil || len(done) != 0 {
		t.Fatalf("second apply = %v, %v", done, err)
	}
	if got := len(Migrations()); got != SchemaVersion {
		t.Fatalf("SchemaVersion = %d, migrations = %d", SchemaVersion, got)
	}
}

func TestColumnsClassified(t *testing.T) {
	tags, err := Classes()
	if err != nil {
		t.Fatal(err)
	}
	if err := classify.Check(t.Context(), openMigrated(t), tags); err != nil {
		t.Fatal(err)
	}
}

func TestEpochRecorded(t *testing.T) {
	var v string
	if err := openMigrated(t).QueryRowContext(t.Context(), `SELECT value FROM meta WHERE key='schema_epoch'`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v != "3" || Epoch != 3 {
		t.Fatalf("schema_epoch = %q, Epoch = %d", v, Epoch)
	}
}

// TestAM1EnumsMatchCore proves the volume_kind and watch_mode CHECKs accept exactly the core/repo values.
func TestAM1EnumsMatchCore(t *testing.T) {
	db := openMigrated(t)
	volumes := []repo.VolumeKind{repo.VolumeLocal, repo.VolumeNetwork, repo.VolumeExternal, repo.VolumeICloudDrive, repo.VolumeCloudFiles}
	modes := []repo.WatchMode{repo.WatchFSEvents, repo.WatchInotify, repo.WatchRDCW, repo.WatchPolling}
	n := 0
	for _, v := range volumes {
		for _, w := range modes {
			n++
			exec(t, db, `INSERT INTO repositories(id, root_path, volume_kind, watch_mode) VALUES (?, '/r', ?, ?)`, "r"+string(rune('a'+n)), string(v), string(w))
		}
	}
	for _, bad := range [][2]string{{"floppy", "polling"}, {"local", "kqueue"}} {
		if _, err := db.ExecContext(t.Context(), `INSERT INTO repositories(id, root_path, volume_kind, watch_mode) VALUES ('bad', '/r', ?, ?)`, bad[0], bad[1]); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestRepositoryDeleteCascades(t *testing.T) {
	db := openMigrated(t)
	exec(t, db, `INSERT INTO repositories(id, root_path) VALUES ('r1', '/r1'), ('r2', '/r2')`)
	for _, r := range []string{"r1", "r2"} {
		exec(t, db, `INSERT INTO worktrees(repo_id, path, is_main) VALUES (?, '/w', 1)`, r)
		exec(t, db, `INSERT INTO refs(repo_id, name, oid, kind) VALUES (?, 'main', 'aa', 'branch')`, r)
		exec(t, db, `INSERT INTO commits(repo_id, oid, parent_oids, tree_oid, committer_time, subject) VALUES (?, 'c1', '[]', 't', 1, 's')`, r)
		exec(t, db, `INSERT INTO commit_files(commit_id, path, status, file_kind) VALUES ((SELECT id FROM commits WHERE repo_id = ?), 'a.md', 'A', 'knowledge')`, r)
	}
	exec(t, db, `DELETE FROM repositories WHERE id = 'r1'`)
	for _, table := range []string{"worktrees", "refs", "commits"} {
		if got := count(t, db, `SELECT count(*) FROM `+table+` WHERE repo_id = 'r1'`); got != 0 {
			t.Errorf("%s kept %d rows of the deleted repository", table, got)
		}
		if got := count(t, db, `SELECT count(*) FROM `+table+` WHERE repo_id = 'r2'`); got != 1 {
			t.Errorf("%s has %d rows of the other repository, want 1", table, got)
		}
	}
	if got := count(t, db, `SELECT count(*) FROM commit_files`); got != 1 {
		t.Errorf("commit_files = %d, want 1", got)
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO refs(repo_id, name, oid, kind) VALUES ('nope', 'x', 'a', 'tag')`); err == nil {
		t.Error("a ref for a missing repository was accepted")
	}
}

func TestFTSTablesAcceptInsertAndMatch(t *testing.T) {
	db := openMigrated(t)
	exec(t, db, `INSERT INTO fts_sections(title, heading, body, path) VALUES ('Caching', 'Overview', 'the quick brown foxes', 'docs/a.md')`)
	exec(t, db, `INSERT INTO fts_paths(path, title) VALUES ('docs/architecture/overview.md', 'Overview')`)
	exec(t, db, `INSERT INTO fts_knowledge(kind, key, title, text) VALUES ('decision', 'd1', 'Use SQLite', 'we chose sqlite')`)
	exec(t, db, `INSERT INTO fts_history(doc_id, commit_oid, heading, body) VALUES ('d', 'c', 'Old heading', 'ancient prose')`)
	exec(t, db, `INSERT INTO fts_symbols(name, name_tokens, qualified_name, path, kind) VALUES ('ParseDoc', 'parse doc', 'pkg.ParseDoc', 'a.go', 'func')`)
	exec(t, db, `INSERT INTO repositories(id, root_path) VALUES ('r', '/r')`)
	exec(t, db, `INSERT INTO commits(repo_id, oid, parent_oids, tree_oid, committer_time, subject, body) VALUES ('r', 'c1', '[]', 't', 1, 'Fix the flaky watcher', 'details here')`)
	exec(t, db, `INSERT INTO fts_commits(rowid, subject, body) SELECT id, subject, body FROM commits`)
	for _, tc := range []struct{ table, query string }{
		{"fts_sections", "fox"},     // porter stems foxes
		{"fts_paths", "chitecture"}, // trigram: substring match
		{"fts_knowledge", "sqlite"},
		{"fts_history", "ancient"},
		{"fts_symbols", "parse"},
		{"fts_commits", "flaky"},
	} {
		if got := count(t, db, `SELECT count(*) FROM `+tc.table+` WHERE `+tc.table+` MATCH ?`, tc.query); got != 1 {
			t.Errorf("%s MATCH %q = %d rows, want 1", tc.table, tc.query, got)
		}
	}
	// External content: the row is found through the commits table.
	if got := count(t, db, `SELECT count(*) FROM commits WHERE id IN (SELECT rowid FROM fts_commits WHERE fts_commits MATCH 'watcher')`); got != 1 {
		t.Errorf("external-content join = %d", got)
	}
}

func TestChangeFeedAppends(t *testing.T) {
	db := openMigrated(t)
	for range 2 {
		exec(t, db, `INSERT INTO change_feed(repo_id, view_id, entity_kind, entity_id, op, at) VALUES ('r', 'primary', 'doc', 'd', 'upsert', 1)`)
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO change_feed(repo_id, view_id, entity_kind, entity_id, op, at) VALUES ('r', 'primary', 'doc', 'd', 'merge', 1)`); err == nil {
		t.Error("op merge accepted")
	}
	if got := count(t, db, `SELECT max(seq) FROM change_feed`); got != 2 {
		t.Errorf("max seq = %d", got)
	}
}

// A decision or idea found in a source file (a DECISION: or TODO comment) is visible in the snapshots whose files hold
// that content, an overlay reads the base's files it does not name, and a tombstone hides one (b2-07, epoch 3).
func TestVisibleViewsCoverSourceFilesAndOverlays(t *testing.T) {
	t.Parallel()
	db := openMigrated(t)
	exec(t, db, `PRAGMA foreign_keys = OFF`)
	exec(t, db, `INSERT INTO snapshots(id, repo_id, kind, state, base_snapshot_id) VALUES (1,'r','branch','ready',NULL), (2,'r','worktree','ready',1), (3,'r','worktree','ready',1)`)
	for i, oid := range []string{"a", "b", "c"} {
		exec(t, db, `INSERT INTO contents(id, content_oid, adapter_id, adapter_version, byte_size, line_count, word_count, normalized_sha256, structure_features, parsed_at, parse_ms)
			VALUES (?, ?, 'code', 1, 1, 1, 1, 'x', '{}', 0, 0)`, i+1, oid)
		exec(t, db, `INSERT INTO decisions(id, repo_id, key, title, status, source_kind, source_content_id, basis)
			VALUES (?, 'r', ?, 't', 'accepted', 'code_comment', ?, 'observed')`, i+1, "d"+oid, i+1)
		exec(t, db, `INSERT INTO ideas(id, repo_id, key, title, status, source_content_id, extractor, basis)
			VALUES (?, 'r', ?, 't', 'proposed', ?, 'rule:todo-comment@1', 'observed')`, i+1, "i"+oid, i+1)
	}
	// Default: src/a.go (content a), src/b.go (content b). Overlay 2 changes src/b.go to content c; overlay 3 deletes src/a.go.
	exec(t, db, `INSERT INTO snapshot_files(snapshot_id, path, content_oid, status, file_kind) VALUES
		(1,'src/a.go','a','clean','source'), (1,'src/b.go','b','clean','source'),
		(2,'src/b.go','c','modified','source'), (3,'src/a.go',NULL,'tombstone','source')`)
	for _, c := range []struct {
		snap int
		want string
	}{{1, "da,db"}, {2, "da,dc"}, {3, "db"}} {
		for _, view := range []struct{ name, col string }{{"decisions_visible", "d"}, {"ideas_visible", "i"}} {
			rows, err := db.QueryContext(t.Context(), `SELECT DISTINCT key FROM `+view.name+` WHERE snapshot_id = ? ORDER BY key`, c.snap)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for rows.Next() {
				var k string
				if err := rows.Scan(&k); err != nil {
					t.Fatal(err)
				}
				got = append(got, k)
			}
			_ = rows.Close()
			want := strings.ReplaceAll(c.want, "d", view.col)
			if strings.Join(got, ",") != want {
				t.Errorf("%s in snapshot %d = %v, want %s", view.name, c.snap, got, want)
			}
		}
	}
}
