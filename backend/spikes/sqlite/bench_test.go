package sqlite_test

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// BenchmarkOpenMigrate: open a fresh file with the section 9.1 pragmas and apply the real index schema.
func BenchmarkOpenMigrate(b *testing.B) {
	eachCandidate(b, func(b *testing.B, c candidate) {
		for b.Loop() {
			db := openDB(b, c, "index.sqlite", "NORMAL")
			migrateFile(b, db, "index.sql")
			if err := db.Close(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

const ftsRows = 20000

func seedFTS(tb testing.TB, db *sql.DB) {
	tb.Helper()
	tx, err := db.Begin()
	if err != nil {
		tb.Fatal(err)
	}
	for i := range ftsRows {
		body := strings.Repeat(word(i)+" "+word(i*7)+" running cases ", 12)
		if _, err := tx.Exec(`INSERT INTO fts_knowledge(kind, key, title, text) VALUES('decision', ?, ?, ?)`,
			strconv.Itoa(i), "Decision "+word(i), body); err != nil {
			tb.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO fts_paths(path, title) VALUES(?, ?)`,
			fmt.Sprintf("docs/area%d/file_%d.md", i%40, i), word(i)); err != nil {
			tb.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO fts_symbols(name, name_tokens, qualified_name, path, kind) VALUES(?,?,?,?,?)`,
			fmt.Sprintf("do_thing_%d", i), "do thing", fmt.Sprintf("pkg.do_thing_%d", i), "a.go", "func"); err != nil {
			tb.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		tb.Fatal(err)
	}
}

// BenchmarkFTSSeed: bulk insert into three of the real FTS5 tables (porter, trigram, tokenchars).
func BenchmarkFTSSeed(b *testing.B) {
	eachCandidate(b, func(b *testing.B, c candidate) {
		for b.Loop() {
			b.StopTimer()
			db := openDB(b, c, "index.sqlite", "NORMAL")
			migrateFile(b, db, "index.sql")
			b.StartTimer()
			seedFTS(b, db)
		}
	})
}

// BenchmarkFTSQuery: ranked MATCH over porter+unicode61, trigram substring, and a tokenchars symbol prefix.
func BenchmarkFTSQuery(b *testing.B) {
	eachCandidate(b, func(b *testing.B, c candidate) {
		db := openDB(b, c, "index.sqlite", "NORMAL")
		migrateFile(b, db, "index.sql")
		seedFTS(b, db)
		queries := []string{
			`SELECT key, bm25(fts_knowledge) FROM fts_knowledge WHERE fts_knowledge MATCH 'run term42' ORDER BY rank LIMIT 20`,
			`SELECT path FROM fts_paths WHERE fts_paths MATCH '"ea12/fil"' LIMIT 20`,
			`SELECT qualified_name FROM fts_symbols WHERE fts_symbols MATCH 'do_thing_1*' LIMIT 20`,
		}
		for b.Loop() {
			for _, q := range queries {
				rows, err := db.Query(q)
				if err != nil {
					b.Fatal(err)
				}
				n := 0
				for rows.Next() {
					n++
				}
				if err := rows.Close(); err != nil {
					b.Fatal(err)
				}
				if n == 0 {
					b.Fatalf("no rows for %s", q)
				}
			}
		}
	})
}

// BenchmarkWALReadersWriter: per iteration one writer transaction of 100 inserts runs while 4 readers each do 100
// indexed reads, all concurrently, on the real activity schema.
func BenchmarkWALReadersWriter(b *testing.B) {
	eachCandidate(b, func(b *testing.B, c candidate) {
		db := openDB(b, c, "activity.sqlite", "NORMAL")
		migrateFile(b, db, "activity.sql")
		db.SetMaxOpenConns(8)
		tx, err := db.Begin()
		if err != nil {
			b.Fatal(err)
		}
		for i := range 5000 {
			if _, err := tx.Exec(`INSERT INTO agent_events(id, session_id, at, kind) VALUES(?,?,?,'tool_read')`,
				fmt.Sprint("seed", i), fmt.Sprint("s", i%50), i); err != nil {
				b.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			b.Fatal(err)
		}
		seq := 0
		for b.Loop() {
			var wg sync.WaitGroup
			errs := make(chan error, 5)
			base := seq
			seq += 100
			wg.Go(func() {
				tx, err := db.Begin()
				if err != nil {
					errs <- err
					return
				}
				for i := range 100 {
					if _, err := tx.Exec(`INSERT INTO agent_events(id, session_id, at, kind) VALUES(?,?,?,'tool_write')`,
						fmt.Sprint("w", base+i), "sw", base+i); err != nil {
						errs <- err
						_ = tx.Rollback()
						return
					}
				}
				errs <- tx.Commit()
			})
			for r := range 4 {
				wg.Go(func() {
					for i := range 100 {
						var n int
						if err := db.QueryRow(`SELECT count(*) FROM agent_events WHERE session_id = ?`,
							fmt.Sprint("s", (i+r)%50)).Scan(&n); err != nil {
							errs <- err
							return
						}
					}
					errs <- nil
				})
			}
			wg.Wait()
			close(errs)
			for err := range errs {
				if err != nil {
					b.Fatal(err)
				}
			}
		}
	})
}

// BenchmarkLedgerFullInsert: one committed row per iteration with synchronous=FULL on the real ledger schema.
func BenchmarkLedgerFullInsert(b *testing.B) {
	eachCandidate(b, func(b *testing.B, c candidate) {
		db := openDB(b, c, "ledger.sqlite", "FULL")
		migrateFile(b, db, "ledger.sql")
		var sync int
		if err := db.QueryRow(`PRAGMA synchronous`).Scan(&sync); err != nil || sync != 2 {
			b.Fatalf("synchronous = %d (err %v), want 2 (FULL)", sync, err)
		}
		i := 0
		for b.Loop() {
			i++
			mustExec(b, db, `INSERT INTO ledger_meta(key, value) VALUES(?, 'v')`, fmt.Sprint("k", i))
		}
	})
}

// TestPragmasAndFeatures proves both drivers honour the pragmas and carry FTS5 with WAL.
func TestPragmasAndFeatures(t *testing.T) {
	for _, c := range candidates {
		t.Run(c.name, func(t *testing.T) {
			db := openDB(t, c, "ledger.sqlite", "FULL")
			migrateFile(t, db, "ledger.sql")
			db.SetMaxOpenConns(3)
			want := map[string]string{
				"journal_mode": "wal", "synchronous": "2", "foreign_keys": "1", "temp_store": "2",
				"busy_timeout": "5000", "cache_size": "-65536",
			}
			// Hold two connections at once so the pool opens a second one, which must also carry the pragmas.
			c1, err := db.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = c1.Close() }()
			c2, err := db.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = c2.Close() }()
			for _, conn := range []*sql.Conn{c1, c2} {
				for k, v := range want {
					var got string
					if err := conn.QueryRowContext(t.Context(), "PRAGMA "+k).Scan(&got); err != nil {
						t.Fatal(err)
					}
					if got != v {
						t.Errorf("PRAGMA %s = %q, want %q", k, got, v)
					}
				}
			}
			var ver string
			if err := db.QueryRow(`SELECT sqlite_version()`).Scan(&ver); err != nil {
				t.Fatal(err)
			}
			t.Logf("sqlite %s", ver)
		})
	}
}
