package sqlite_test

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// schemaDir is the real schema the Swift app ships; the spike benchmarks exactly this SQL.
const schemaDir = "../../internal/store/schema/sql"

type candidate struct {
	name string
	// open returns a pool whose every connection has the pragmas applied and FTS5 available.
	open func(dsn string) (*sql.DB, error)
}

func pragmaDSN(path string, pragmas []string) string {
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	return "file:" + path + "?" + q.Encode()
}

// candidates holds the chosen driver only. The comparison against github.com/ncruces/go-sqlite3 v0.38.0 was run from
// commit 027410c, where a second candidate used nc.Open(dsn, fts5.Register); see decisions/verify/V52.md.
var candidates = []candidate{
	{name: "modernc", open: func(dsn string) (*sql.DB, error) { return sql.Open("sqlite", dsn) }},
}

// connPragmas are the APP_DESIGN section 9.1 connection pragmas; sync is NORMAL or FULL.
func connPragmas(sync string) []string {
	return []string{
		"busy_timeout(5000)",
		"journal_mode(WAL)",
		"synchronous(" + sync + ")",
		"foreign_keys(ON)",
		"temp_store(MEMORY)",
		"mmap_size(268435456)",
		"cache_size(-65536)",
	}
}

func openDB(tb testing.TB, c candidate, file, sync string) *sql.DB {
	tb.Helper()
	db, err := c.open(pragmaDSN(filepath.Join(tb.TempDir(), file), connPragmas(sync)))
	if err != nil {
		tb.Fatalf("%s open: %v", c.name, err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	return db
}

func migrateFile(tb testing.TB, db *sql.DB, schema string) {
	tb.Helper()
	root, err := os.OpenRoot(schemaDir)
	if err != nil {
		tb.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	b, err := root.ReadFile(schema)
	if err != nil {
		tb.Fatal(err)
	}
	if _, err := db.Exec(string(b)); err != nil {
		tb.Fatalf("migrate %s: %v", schema, err)
	}
}

func eachCandidate(b *testing.B, f func(b *testing.B, c candidate)) {
	for _, c := range candidates {
		b.Run(c.name, func(b *testing.B) { f(b, c) })
	}
}

func mustExec(tb testing.TB, db *sql.DB, q string, args ...any) {
	tb.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		tb.Fatalf("%s: %v", q, err)
	}
}

func word(i int) string { return fmt.Sprintf("term%d", i%500) }
