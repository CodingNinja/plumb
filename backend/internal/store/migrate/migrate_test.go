package migrate_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
)

const schemaDir = "../schema/sql"

func open(t *testing.T, kind infra.Kind) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := infra.Open(t.Context(), path, kind)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, path
}

func names(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `SELECT name FROM schema_migrations ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

var two = []migrate.Migration{
	{Name: "0001_init", SQL: "CREATE TABLE a (id INTEGER PRIMARY KEY, v TEXT) STRICT;"},
	{Name: "0002_add", SQL: "ALTER TABLE a ADD COLUMN w TEXT; CREATE INDEX a_w ON a(w);"},
}

func TestAppliesInOrderRecordsAndIsIdempotent(t *testing.T) {
	db, _ := open(t, infra.KindActivity)
	got, err := migrate.Apply(t.Context(), db, two, migrate.Options{Clock: clock.Fixed(time.Unix(1000, 0))})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"0001_init", "0002_add"}) {
		t.Fatalf("applied %v", got)
	}
	var at int64
	if err := db.QueryRowContext(t.Context(), `SELECT applied_at FROM schema_migrations WHERE name='0001_init'`).Scan(&at); err != nil || at != 1000 {
		t.Fatalf("applied_at = %d, %v", at, err)
	}
	again, err := migrate.Apply(t.Context(), db, two, migrate.Options{})
	if err != nil || len(again) != 0 {
		t.Fatalf("second apply = %v, %v", again, err)
	}
	// A later release adds one more.
	three := append(slices.Clone(two), migrate.Migration{Name: "0003_more", SQL: "CREATE TABLE b (x INTEGER) STRICT;"})
	got, err = migrate.Apply(t.Context(), db, three, migrate.Options{})
	if err != nil || !slices.Equal(got, []string{"0003_more"}) {
		t.Fatalf("third apply = %v, %v", got, err)
	}
	if !slices.Equal(names(t, db), []string{"0001_init", "0002_add", "0003_more"}) {
		t.Fatalf("records %v", names(t, db))
	}
}

func TestFailedMigrationRollsBackAndLeavesNoRecord(t *testing.T) {
	db, _ := open(t, infra.KindActivity)
	bad := []migrate.Migration{
		two[0],
		{Name: "0002_bad", SQL: "CREATE TABLE ok (x INTEGER) STRICT; CREATE TABLE ok (x INTEGER) STRICT;"},
	}
	done, err := migrate.Apply(t.Context(), db, bad, migrate.Options{})
	if err == nil {
		t.Fatal("bad migration succeeded")
	}
	if !slices.Equal(done, []string{"0001_init"}) {
		t.Fatalf("done = %v", done)
	}
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM sqlite_master WHERE name='ok'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("partial DDL survived: %d, %v", n, err)
	}
	if !slices.Equal(names(t, db), []string{"0001_init"}) {
		t.Fatalf("records %v", names(t, db))
	}
}

func TestEditedAppliedMigrationIsRefused(t *testing.T) {
	db, _ := open(t, infra.KindActivity)
	if _, err := migrate.Apply(t.Context(), db, two, migrate.Options{}); err != nil {
		t.Fatal(err)
	}
	edited := slices.Clone(two)
	edited[0].SQL += " -- reformatted"
	if _, err := migrate.Apply(t.Context(), db, edited, migrate.Options{}); !errors.Is(err, migrate.ErrChecksum) {
		t.Fatalf("err = %v, want ErrChecksum", err)
	}
}

func TestDatabaseNewerThanBuildIsRefused(t *testing.T) {
	db, _ := open(t, infra.KindActivity)
	if _, err := migrate.Apply(t.Context(), db, two, migrate.Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := migrate.Apply(t.Context(), db, two[:1], migrate.Options{}); !errors.Is(err, migrate.ErrNewerDatabase) {
		t.Fatalf("err = %v, want ErrNewerDatabase", err)
	}
	reordered := []migrate.Migration{two[1], two[0]}
	if _, err := migrate.Apply(t.Context(), db, reordered, migrate.Options{}); !errors.Is(err, migrate.ErrNewerDatabase) {
		t.Fatalf("reordered err = %v, want ErrNewerDatabase", err)
	}
}

func TestInvalidLists(t *testing.T) {
	db, _ := open(t, infra.KindActivity)
	for name, list := range map[string][]migrate.Migration{
		"empty name": {{Name: " ", SQL: "SELECT 1"}},
		"duplicate":  {{Name: "a", SQL: "SELECT 1"}, {Name: "a", SQL: "SELECT 2"}},
		"empty sql":  {{Name: "a", SQL: " \n"}},
	} {
		if _, err := migrate.Apply(t.Context(), db, list, migrate.Options{}); !errors.Is(err, migrate.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestNeverDestructive(t *testing.T) {
	db, _ := open(t, infra.KindLedger)
	opts := migrate.Options{NeverDestructive: true}
	for _, sql := range []string{
		"DROP TABLE a;", "drop index x;", "DELETE FROM a;", "ALTER TABLE a DROP COLUMN v;",
		"/* x */ Delete\nFROM a",
	} {
		_, err := migrate.Apply(t.Context(), db, []migrate.Migration{{Name: "x", SQL: sql}}, opts)
		if !errors.Is(err, migrate.ErrDestructive) {
			t.Errorf("%q: err = %v, want ErrDestructive", sql, err)
		}
	}
	// Words inside comments, string literals and identifiers are not statements.
	ok := []migrate.Migration{{Name: "0001", SQL: `-- never drop anything
CREATE TABLE a (id INTEGER PRIMARY KEY, note TEXT DEFAULT 'delete me', dropped_at INTEGER, deleted INTEGER,
  b INTEGER REFERENCES a(id) ON DELETE CASCADE) STRICT;`}}
	if _, err := migrate.Apply(t.Context(), db, ok, opts); err != nil {
		t.Fatalf("false positive: %v", err)
	}
	// The same SQL is allowed when the option is off.
	db2, _ := open(t, infra.KindActivity)
	if _, err := migrate.Apply(t.Context(), db2, []migrate.Migration{{Name: "x", SQL: "CREATE TABLE a (x INTEGER); DROP TABLE a;"}}, migrate.Options{}); err != nil {
		t.Fatal(err)
	}
}

func TestBackupBeforePendingKeepsThree(t *testing.T) {
	db, path := open(t, infra.KindLedger)
	opts := migrate.Options{NeverDestructive: true, BeforePending: migrate.BackupBeforePending(path, 3)}
	list := []migrate.Migration{{Name: "0001", SQL: "CREATE TABLE j (id INTEGER PRIMARY KEY, v TEXT) STRICT; INSERT INTO j(v) VALUES ('judgment');"}}
	if _, err := migrate.Apply(t.Context(), db, list, opts); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(strings.TrimSuffix(path, ".sqlite") + ".backup-*.sqlite"); len(m) != 0 {
		t.Fatalf("first creation made backups: %v", m)
	}
	for i := 2; i <= 6; i++ {
		list = append(list, migrate.Migration{Name: "000" + string(rune('0'+i)), SQL: "ALTER TABLE j ADD COLUMN c" + string(rune('0'+i)) + " TEXT;"})
		if _, err := migrate.Apply(t.Context(), db, list, opts); err != nil {
			t.Fatal(err)
		}
	}
	m, err := filepath.Glob(strings.TrimSuffix(path, ".sqlite") + ".backup-*.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(m)
	if len(m) != 3 {
		t.Fatalf("backups = %v, want 3", m)
	}
	// The newest backup is the state before migration 6: it holds the judgment row and lacks column c6.
	newest := m[len(m)-1]
	if !strings.HasSuffix(newest, ".backup-5.sqlite") {
		t.Fatalf("newest = %s", newest)
	}
	bk, err := infra.OpenReadOnly(t.Context(), newest, infra.KindLedger)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bk.Close() }()
	var v string
	if err := bk.QueryRowContext(t.Context(), `SELECT v FROM j`).Scan(&v); err != nil || v != "judgment" {
		t.Fatalf("backup row = %q, %v", v, err)
	}
	var cols int
	if err := bk.QueryRowContext(t.Context(), `SELECT count(*) FROM pragma_table_info('j') WHERE name='c6'`).Scan(&cols); err != nil || cols != 0 {
		t.Fatalf("backup has post-migration column: %d, %v", cols, err)
	}
}

func TestConcurrentOpenersApplyOnce(t *testing.T) {
	_, path := open(t, infra.KindActivity)
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Go(func() {
			db, err := infra.Open(t.Context(), path, infra.KindActivity)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = db.Close() }()
			_, err = migrate.Apply(t.Context(), db, two, migrate.Options{})
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}

// TestRealSchemasMigrate runs the shipped schema SQL as one migration per file, with the ledger never-destructive.
func TestRealSchemasMigrate(t *testing.T) {
	kinds := map[string]infra.Kind{
		"index.sql": infra.KindIndex, "cache.sql": infra.KindCache,
		"activity.sql": infra.KindActivity, "ledger.sql": infra.KindLedger,
	}
	for file, kind := range kinds {
		t.Run(file, func(t *testing.T) {
			b, err := readSchema(file)
			if err != nil {
				t.Fatal(err)
			}
			db, _ := open(t, kind)
			opts := migrate.Options{NeverDestructive: kind == infra.KindLedger}
			done, err := migrate.Apply(t.Context(), db, []migrate.Migration{{Name: "0001_" + file, SQL: string(b)}}, opts)
			if err != nil || len(done) != 1 {
				t.Fatalf("apply = %v, %v", done, err)
			}
			var n int
			if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM sqlite_master WHERE type='table'`).Scan(&n); err != nil || n < 3 {
				t.Fatalf("tables = %d, %v", n, err)
			}
		})
	}
}

func readSchema(file string) ([]byte, error) {
	root, err := os.OpenRoot(schemaDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(file)
}
