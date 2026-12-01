// Package infra opens Plumb's SQLite files with the APP_DESIGN section 9.1 connection pragmas. It is the only place
// that names the SQLite driver, so the rest of the store depends on database/sql alone (AM1 section 4.5).
package infra

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"

	_ "modernc.org/sqlite" // the driver chosen by verify V52
)

// Kind selects the durability level of a store file.
type Kind int

const (
	// KindIndex is index.sqlite: derivable, rebuilt by epoch, synchronous=NORMAL.
	KindIndex Kind = iota
	// KindCache is cache.sqlite, synchronous=NORMAL.
	KindCache
	// KindActivity is activity.sqlite, synchronous=NORMAL.
	KindActivity
	// KindLedger is ledger.sqlite: judgments must survive power loss, so synchronous=FULL.
	KindLedger
)

const (
	busyTimeoutMillis = 5000
	mmapSizeBytes     = 268_435_456
	// cacheSizeKiB is negative on purpose: SQLite reads a negative cache_size as KiB (64 MiB per connection).
	cacheSizeKiB = -65536
)

// ErrBadKind is returned for a Kind outside the constants above.
var ErrBadKind = errors.New("infra: unknown store kind")

// Synchronous returns the PRAGMA synchronous value for k.
func (k Kind) Synchronous() (string, error) {
	switch k {
	case KindIndex, KindCache, KindActivity:
		return "NORMAL", nil
	case KindLedger:
		return "FULL", nil
	default:
		return "", fmt.Errorf("%w: %d", ErrBadKind, int(k))
	}
}

// Pragmas lists the pragmas applied to every connection of a pool of kind k, in the form the driver's _pragma
// parameter takes. journal_mode=WAL is persistent in the file but is repeated so a fresh file starts in WAL; busy_timeout leads.
func Pragmas(k Kind, readOnly bool) ([]string, error) {
	sync, err := k.Synchronous()
	if err != nil {
		return nil, err
	}
	// busy_timeout must come first: switching a fresh file to WAL takes a lock, and without the timeout a second
	// opener gets SQLITE_BUSY at once.
	p := []string{fmt.Sprintf("busy_timeout(%d)", busyTimeoutMillis)}
	if !readOnly {
		p = append(p, "journal_mode(WAL)")
	}
	p = append(p,
		"synchronous("+sync+")",
		"foreign_keys(ON)",
		"temp_store(MEMORY)",
		fmt.Sprintf("mmap_size(%d)", mmapSizeBytes),
		fmt.Sprintf("cache_size(%d)", cacheSizeKiB),
	)
	if fullFsync(k) {
		// On macOS fsync(2) does not flush the drive's cache; only F_FULLFSYNC survives power loss
		// (decisions/m2-go-06-fullfsync.md).
		p = append(p, "fullfsync(ON)")
	}
	return p, nil
}

// fullFsync reports whether connections of kind k use F_FULLFSYNC: the ledger on darwin only.
func fullFsync(k Kind) bool { return k == KindLedger && runtime.GOOS == "darwin" }

// DSN builds the driver DSN for path. The path is percent-encoded, so directories such as "Application Support" work.
func DSN(path string, k Kind, readOnly bool) (string, error) {
	pragmas, err := Pragmas(k, readOnly)
	if err != nil {
		return "", err
	}
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	if readOnly {
		q.Set("mode", "ro")
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}
	return u.String(), nil
}

// Open opens (creating the file and its parent directory if needed) a read-write pool on path.
func Open(ctx context.Context, path string, k Kind) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("infra: create directory: %w", err)
	}
	return open(ctx, path, k, false)
}

// OpenReadOnly opens an existing file read-only; it never creates one.
func OpenReadOnly(ctx context.Context, path string, k Kind) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("infra: %w", err)
	}
	return open(ctx, path, k, true)
}

func open(ctx context.Context, path string, k Kind, readOnly bool) (*sql.DB, error) {
	dsn, err := DSN(path, k, readOnly)
	if err != nil {
		return nil, err
	}
	return openDSN(ctx, dsn, filepath.Base(path))
}

// openDSN is the single sql.Open of the backend (S41); a test fails on sql.Open anywhere else.
func openDSN(ctx context.Context, dsn, name string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("infra: open %s: %w", name, err)
	}
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("infra: connect %s: %w", name, err), db.Close())
	}
	return db, nil
}
