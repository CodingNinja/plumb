package infra_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"plumb.app/backend/internal/store/infra"
)

func pragma(t *testing.T, c *sql.Conn, name string) string {
	t.Helper()
	var got string
	if err := c.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&got); err != nil {
		t.Fatalf("PRAGMA %s: %v", name, err)
	}
	return got
}

func TestEveryPooledConnectionCarriesThePragmas(t *testing.T) {
	cases := []struct {
		name string
		kind infra.Kind
		sync string
	}{
		{"ledger", infra.KindLedger, "2"},
		{"index", infra.KindIndex, "1"},
		{"cache", infra.KindCache, "1"},
		{"activity", infra.KindActivity, "1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// A directory with a space, like ~/Library/Application Support.
			path := filepath.Join(t.TempDir(), "Application Support", tc.name+".sqlite")
			db, err := infra.Open(t.Context(), path, tc.kind)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = db.Close() }()
			db.SetMaxOpenConns(3)
			var conns []*sql.Conn
			for range 3 {
				c, err := db.Conn(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = c.Close() })
				conns = append(conns, c)
			}
			want := map[string]string{
				"journal_mode": "wal", "synchronous": tc.sync, "foreign_keys": "1", "temp_store": "2",
				"busy_timeout": "5000", "cache_size": "-65536", "mmap_size": "268435456",
			}
			for i, c := range conns {
				for k, v := range want {
					if got := pragma(t, c, k); got != v {
						t.Errorf("connection %d: PRAGMA %s = %q, want %q", i, k, got, v)
					}
				}
			}
		})
	}
}

func TestOpenReadOnlyRefusesWritesAndMissingFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.sqlite")
	if _, err := infra.OpenReadOnly(t.Context(), path, infra.KindLedger); err == nil {
		t.Fatal("OpenReadOnly created or opened a missing file")
	}
	rw, err := infra.Open(t.Context(), path, infra.KindLedger)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rw.ExecContext(t.Context(), "CREATE TABLE t (a INTEGER) STRICT"); err != nil {
		t.Fatal(err)
	}
	if err := rw.Close(); err != nil {
		t.Fatal(err)
	}
	ro, err := infra.OpenReadOnly(t.Context(), path, infra.KindLedger)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ro.Close() }()
	if _, err := ro.ExecContext(t.Context(), "INSERT INTO t VALUES (1)"); err == nil {
		t.Fatal("write on a read-only pool succeeded")
	}
}

func TestUnknownKind(t *testing.T) {
	if _, err := infra.Pragmas(infra.Kind(99), false); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestBusyTimeoutPrecedesJournalMode(t *testing.T) {
	p, err := infra.Pragmas(infra.KindLedger, false)
	if err != nil {
		t.Fatal(err)
	}
	if p[0][:12] != "busy_timeout" || slices.Index(p, "journal_mode(WAL)") != 1 {
		t.Fatalf("pragma order = %v, want busy_timeout then journal_mode first", p)
	}
}

func TestConcurrentOpenersOfOneFreshFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh", "ledger.sqlite")
	const openers = 8
	errs := make(chan error, openers)
	var wg sync.WaitGroup
	for range openers {
		wg.Go(func() {
			db, err := infra.Open(t.Context(), path, infra.KindLedger)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = db.Close() }()
			_, err = db.ExecContext(t.Context(), "CREATE TABLE IF NOT EXISTS t (a INTEGER) STRICT")
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent opener failed: %v", err)
		}
	}
}
