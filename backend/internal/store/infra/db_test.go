package infra

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"runtime"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store/migrate"
)

var testMigrations = []migrate.Migration{{Name: "0001_t", SQL: "CREATE TABLE t (v INTEGER NOT NULL) STRICT;"}}

func TestOpenDBPragmasPerKind(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		kind      Kind
		sync      string
		fullfsync string
	}{
		{"index", KindIndex, "1", "0"},
		{"cache", KindCache, "1", "0"},
		{"activity", KindActivity, "1", "0"},
		{"ledger", KindLedger, "2", map[bool]string{true: "1", false: "0"}[runtime.GOOS == "darwin"]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "Application Support", tc.name+".sqlite")
			db, err := OpenDB(t.Context(), path, tc.kind, OpenOptions{Clock: clock.System{}, Migrations: testMigrations})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = db.Close() }()
			want := map[string]string{
				"journal_mode": "wal", "synchronous": tc.sync, "foreign_keys": "1", "temp_store": "2",
				"busy_timeout": "5000", "cache_size": "-65536", "mmap_size": "268435456", "fullfsync": tc.fullfsync,
			}
			err = db.Update(t.Context(), func(tx *Tx) error {
				for k, v := range want {
					var got string
					if err := tx.QueryRow("PRAGMA " + k).Scan(&got); err != nil {
						return err
					}
					if got != v {
						t.Errorf("writer: PRAGMA %s = %q, want %q", k, got, v)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range want {
				var got string
				if err := db.Readers().QueryRowContext(t.Context(), "PRAGMA "+k).Scan(&got); err != nil {
					t.Fatal(err)
				}
				if got != v {
					t.Errorf("reader: PRAGMA %s = %q, want %q", k, got, v)
				}
			}
			if got := db.writer.Stats().MaxOpenConnections; got != 1 {
				t.Errorf("writer MaxOpenConnections = %d, want 1", got)
			}
			if got := db.readers.Stats().MaxOpenConnections; got != defaultReaders {
				t.Errorf("reader MaxOpenConnections = %d, want %d", got, defaultReaders)
			}
			if _, err := db.Readers().ExecContext(t.Context(), "INSERT INTO t(v) VALUES (1)"); err == nil {
				t.Error("a reader connection wrote to the file")
			}
		})
	}
}

func TestOpenDBOptions(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "x.sqlite")
	if _, err := OpenDB(ctx, path, KindIndex, OpenOptions{Clock: clock.System{}, Key: []byte("k")}); !errors.Is(err, ErrKeyReserved) {
		t.Errorf("Key set: error = %v, want ErrKeyReserved", err)
	}
	if _, err := OpenDB(ctx, path, KindIndex, OpenOptions{}); !errors.Is(err, ErrNoClock) {
		t.Errorf("no clock: error = %v, want ErrNoClock", err)
	}
	if _, err := OpenDB(ctx, path, Kind(99), OpenOptions{Clock: clock.System{}}); !errors.Is(err, ErrBadKind) {
		t.Errorf("bad kind: error = %v, want ErrBadKind", err)
	}
	if _, err := OpenDB(ctx, path, KindIndex, OpenOptions{ReadOnly: true}); err == nil {
		t.Error("read-only open of a missing file succeeded")
	}

	db, err := OpenDB(ctx, path, KindIndex, OpenOptions{Clock: clock.System{}, Migrations: testMigrations})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDB(ctx, path, KindIndex, OpenOptions{ReadOnly: true, Migrations: testMigrations}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("read-only with migrations: error = %v, want ErrReadOnly", err)
	}
	ro, err := OpenDB(ctx, path, KindIndex, OpenOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ro.Close() }()
	if ro.Lane() != nil {
		t.Error("a read-only DB has a lane")
	}
	if err := ro.Update(ctx, func(*Tx) error { return nil }); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Update on a read-only DB: error = %v, want ErrReadOnly", err)
	}
	var n int
	if err := ro.Readers().QueryRowContext(ctx, "SELECT COUNT(*) FROM t").Scan(&n); err != nil {
		t.Errorf("read-only DB cannot read the migrated table: %v", err)
	}
}

func TestOpenDBMigratorHookCanUseThePool(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "x.sqlite")
	db, err := OpenDB(ctx, path, KindLedger, OpenOptions{Clock: clock.System{}, Migrations: testMigrations})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// A second migration with a BeforePending hook that queries the pool while migrate.Apply holds a connection:
	// with the writer already limited to one connection this would deadlock.
	more := append(append([]migrate.Migration{}, testMigrations...), migrate.Migration{Name: "0002_u", SQL: "CREATE TABLE u (v INTEGER) STRICT;"})
	hooked := false
	db, err = OpenDB(ctx, path, KindLedger, OpenOptions{Clock: clock.System{}, Migrations: more, Migrate: migrate.Options{
		BeforePending: func(_ context.Context, pool *sql.DB, _ []migrate.Migration) error {
			hooked = true
			_, err := pool.ExecContext(ctx, "SELECT 1")
			return err
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if !hooked {
		t.Error("BeforePending did not run")
	}
}
