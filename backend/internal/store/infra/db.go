package infra

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store/migrate"
)

// defaultReaders is the size of a DB's read-only pool when OpenOptions.Readers is 0.
const defaultReaders = 4

// Errors returned by OpenDB and DB; test with errors.Is.
var (
	// ErrKeyReserved means OpenOptions.Key was set: v1 relies on FileVault, and the key is reserved for a later
	// encrypted backend (S41).
	ErrKeyReserved = errors.New("infra: encryption key is reserved for a later version")
	// ErrNoClock means a writable DB was opened without OpenOptions.Clock (S14).
	ErrNoClock = errors.New("infra: a writable database needs a clock")
	// ErrReadOnly means a write was asked of a read-only DB, or migrations of a read-only open.
	ErrReadOnly = errors.New("infra: database is read-only")
)

// OpenOptions configures OpenDB.
type OpenOptions struct {
	// ReadOnly opens only the reader pool on an existing file; the DB has no lane and Update fails.
	ReadOnly bool
	// Key is reserved for an encryption key (S41). v1 returns ErrKeyReserved if it is set.
	Key []byte
	// Migrations are applied with migrate.Apply before the lane starts, unless Migrator is set.
	Migrations []migrate.Migration
	// Migrator, if set, replaces migrate.Apply; a schema with its own entry point (ledger.Migrate) passes it here.
	Migrator func(ctx context.Context, db *sql.DB, opts migrate.Options) ([]string, error)
	// Migrate is passed to the migrator. A nil Migrate.Clock is set to Clock.
	Migrate migrate.Options
	// Clock stamps change-feed rows and lane wait times (S14). Required unless ReadOnly.
	Clock clock.Clock
	// Lane tunes the writer lane; zero fields take the §8.5 defaults.
	Lane LaneOptions
	// Readers is the size of the read-only pool (0 means 4).
	Readers int
	// Memory opens a shared in-memory database named path instead of a file (tests). The name must be unique in
	// the process; the database lives until the DB is closed.
	Memory bool
}

// DB is one open database file: a single writer connection driven by the file's Lane (S31) and a pool of read-only
// connections. It is the only way the store opens SQLite (S41); every connection carries the Kind's pragmas.
type DB struct {
	kind    Kind
	clock   clock.Clock
	writer  *sql.DB
	readers *sql.DB
	lane    *Lane
}

// OpenDB opens path as a database of kind k. A writable open creates the file and its directory if needed,
// applies the migrations on the writer, limits the writer to one connection and starts the lane.
//
//nolint:gocritic // hugeParam: OpenDB runs once per file open; a value keeps the options immutable for the caller.
func OpenDB(ctx context.Context, path string, k Kind, opts OpenOptions) (*DB, error) {
	if _, err := k.Synchronous(); err != nil {
		return nil, err
	}
	if len(opts.Key) > 0 {
		return nil, ErrKeyReserved
	}
	readers := opts.Readers
	if readers <= 0 {
		readers = defaultReaders
	}
	if opts.ReadOnly {
		return openReadOnlyDB(ctx, path, k, &opts, readers)
	}
	if opts.Clock == nil {
		return nil, ErrNoClock
	}
	if !opts.Memory {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("infra: create directory: %w", err)
		}
	}
	writer, err := openPool(ctx, path, k, false, opts.Memory)
	if err != nil {
		return nil, err
	}
	// The writer keeps its one connection for the DB's lifetime (an in-memory database dies with its last one).
	writer.SetMaxIdleConns(1)
	if err := migrateWriter(ctx, writer, &opts); err != nil {
		return nil, errors.Join(err, writer.Close())
	}
	writer.SetMaxOpenConns(1)
	reader, err := openPool(ctx, path, k, true, opts.Memory)
	if err != nil {
		return nil, errors.Join(err, writer.Close())
	}
	reader.SetMaxOpenConns(readers)
	db := &DB{kind: k, clock: opts.Clock, writer: writer, readers: reader}
	db.lane = newLane(ctx, db, opts.Lane)
	return db, nil
}

func openReadOnlyDB(ctx context.Context, path string, k Kind, opts *OpenOptions, readers int) (*DB, error) {
	if len(opts.Migrations) > 0 || opts.Migrator != nil {
		return nil, fmt.Errorf("%w: cannot migrate", ErrReadOnly)
	}
	if opts.Memory {
		return nil, fmt.Errorf("%w: an in-memory database cannot be opened read-only", ErrReadOnly)
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("infra: %w", err)
	}
	reader, err := openPool(ctx, path, k, true, false)
	if err != nil {
		return nil, err
	}
	reader.SetMaxOpenConns(readers)
	return &DB{kind: k, clock: opts.Clock, readers: reader}, nil
}

// migrateWriter runs the migrations with a second writer connection allowed, because migrate.Apply holds one
// connection while its BeforePending hook (the backup) may use the pool.
func migrateWriter(ctx context.Context, writer *sql.DB, opts *OpenOptions) error {
	if len(opts.Migrations) == 0 && opts.Migrator == nil {
		return nil
	}
	writer.SetMaxOpenConns(2)
	mo := opts.Migrate
	if mo.Clock == nil {
		mo.Clock = opts.Clock
	}
	run := opts.Migrator
	if run == nil {
		run = func(ctx context.Context, db *sql.DB, o migrate.Options) ([]string, error) {
			return migrate.Apply(ctx, db, opts.Migrations, o)
		}
	}
	if _, err := run(ctx, writer, mo); err != nil {
		return fmt.Errorf("infra: migrate: %w", err)
	}
	return nil
}

func openPool(ctx context.Context, path string, k Kind, readOnly, memory bool) (*sql.DB, error) {
	if !memory {
		return open(ctx, path, k, readOnly)
	}
	dsn, err := memoryDSN(path, k, readOnly)
	if err != nil {
		return nil, err
	}
	return openDSN(ctx, dsn, path)
}

// memoryDSN is the DSN of a shared-cache in-memory database. Readers cannot use mode=ro there, so they get
// query_only instead.
func memoryDSN(name string, k Kind, readOnly bool) (string, error) {
	pragmas, err := Pragmas(k, readOnly)
	if err != nil {
		return "", err
	}
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	if readOnly {
		q.Add("_pragma", "query_only(1)")
	}
	q.Set("mode", "memory")
	q.Set("cache", "shared")
	return "file:" + url.PathEscape(name) + "?" + q.Encode(), nil
}

// Kind returns the kind the DB was opened as.
func (d *DB) Kind() Kind { return d.kind }

// Readers returns the read-only pool. Store packages read through it; nothing writes through it.
func (d *DB) Readers() *sql.DB { return d.readers }

// Update runs fn as one unit of work on the DB's lane (see Lane.Update and the contract in package store).
func (d *DB) Update(ctx context.Context, fn func(*Tx) error) error {
	if d.lane == nil {
		return ErrReadOnly
	}
	return d.lane.Update(ctx, fn)
}

// Lane returns the DB's writer lane, or nil for a read-only DB.
func (d *DB) Lane() *Lane { return d.lane }

// Close stops the lane (queued units that have not started fail with ErrClosed) and closes both pools.
func (d *DB) Close() error {
	var errs []error
	if d.lane != nil {
		d.lane.close()
		errs = append(errs, d.writer.Close())
	}
	errs = append(errs, d.readers.Close())
	return errors.Join(errs...)
}
