package cache

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/classify"
)

const specPath = "../../../../../design/APP_DESIGN.md"

// specHeading is the heading above the SQL block this package copies.
const specHeading = "## 9.3 "

func openMigrated(t *testing.T) *sql.DB {
	t.Helper()
	db, err := infra.Open(t.Context(), filepath.Join(t.TempDir(), "cache.sqlite"), infra.KindCache)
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

func TestEmbeddingsKeyedByEmbedder(t *testing.T) {
	db := openMigrated(t)
	ins := `INSERT INTO embeddings(owner_kind, owner_key, embedder_id, dim, vector, input_sha256, created_at) VALUES ('doc', 'oid#0', ?, 2, x'0102', 'h', 1)`
	exec(t, db, ins, "nl.sentence.en@1")
	exec(t, db, ins, "nl.sentence.en@2") // a new embedder adds a row beside the old one (S5)
	if _, err := db.ExecContext(t.Context(), ins, "nl.sentence.en@2"); err == nil {
		t.Error("duplicate (owner, embedder) accepted")
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO embeddings(owner_kind, owner_key, embedder_id, dim, vector, input_sha256, created_at) VALUES ('bogus', 'k', 'e', 1, x'00', 'h', 1)`); err == nil {
		t.Error("unknown owner_kind accepted")
	}
}

func TestAnalysisChecksAndJobUniqueness(t *testing.T) {
	db := openMigrated(t)
	ins := `INSERT INTO ai_analyses(cache_key, task_id, prompt_version, output_schema_version, provider, model_id, model_generation,
		input_hash, input_manifest, basis, status, created_at, last_hit_at) VALUES (?, 't', 1, 1, 'replay', 'm', 'g', 'h', '{}', ?, ?, 1, 1)`
	exec(t, db, ins, "k1", "hypothesis", "ok")
	if _, err := db.ExecContext(t.Context(), ins, "k2", "fact", "ok"); err == nil {
		t.Error("basis fact accepted")
	}
	if _, err := db.ExecContext(t.Context(), ins, "k3", "hypothesis", "weird"); err == nil {
		t.Error("status weird accepted")
	}
	job := `INSERT INTO ai_jobs(id, repo_id, task_id, input_hash, subject_kind, subject_id, priority, enqueued_at) VALUES (?, 'r', 't', 'h', 'doc', 'd', 0, 1)`
	exec(t, db, job, "j1")
	if _, err := db.ExecContext(t.Context(), job, "j2"); err == nil {
		t.Error("duplicate (task_id, input_hash) job accepted")
	}
}
