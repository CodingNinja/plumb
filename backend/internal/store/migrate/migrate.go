// Package migrate applies named, ordered, recorded schema migrations to a SQLite database (APP_DESIGN section 9.1).
//
// A migration is a name plus SQL. Names are applied in slice order, each inside its own transaction together with its
// record in schema_migrations, so a crash leaves either both or neither. The SQL of an applied migration is pinned by
// SHA-256: editing it later is an error, because the ledger is migrated forever and history must not change. The
// package uses database/sql only, so it works with whatever driver internal/store/infra opens.
package migrate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"plumb.app/backend/internal/core/clock"
)

// Migration is one schema step.
type Migration struct {
	// Name is unique and never changes once released, for example "0001_init".
	Name string
	// SQL may hold several statements.
	SQL string
}

// Errors returned by Apply; test with errors.Is.
var (
	// ErrInvalid means the migration list is malformed: empty or duplicate names, or empty SQL.
	ErrInvalid = errors.New("migrate: invalid migration list")
	// ErrChecksum means an applied migration's SQL differs from what was recorded.
	ErrChecksum = errors.New("migrate: applied migration was edited")
	// ErrNewerDatabase means the database records a migration this build does not know, or a gap in the order.
	ErrNewerDatabase = errors.New("migrate: database is newer than this build or out of order")
	// ErrDestructive means a migration of a never-destructive database contains DROP or DELETE.
	ErrDestructive = errors.New("migrate: destructive statement in a never-destructive migration")
)

// Options tune Apply.
type Options struct {
	// NeverDestructive rejects migrations containing DROP or DELETE statements. The ledger sets it.
	NeverDestructive bool
	// BeforePending runs once, outside any transaction, when at least one migration is pending on a database that
	// already has applied migrations (a first-time creation needs no backup). Use it for VACUUM INTO backups.
	BeforePending func(ctx context.Context, db *sql.DB, pending []Migration) error
	// Clock stamps applied_at; defaults to clock.System{}.
	Clock clock.Clock
}

const createRecordTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
  name TEXT PRIMARY KEY, sha256 TEXT NOT NULL, applied_at INTEGER NOT NULL, seq INTEGER NOT NULL UNIQUE
) STRICT`

// Apply brings db up to date and returns the names it applied, in order. Calling it again is a no-op.
// Concurrent callers on the same file serialise on BEGIN IMMEDIATE.
func Apply(ctx context.Context, db *sql.DB, migrations []Migration, opts Options) ([]string, error) {
	if err := validate(migrations, opts); err != nil {
		return nil, err
	}
	if opts.Clock == nil {
		opts.Clock = clock.System{}
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, createRecordTable); err != nil {
		return nil, fmt.Errorf("migrate: create record table: %w", err)
	}
	applied, err := recorded(ctx, conn)
	if err != nil {
		return nil, err
	}
	pending, err := plan(migrations, applied)
	if err != nil {
		return nil, err
	}
	if len(pending) == 0 {
		return nil, nil
	}
	if opts.BeforePending != nil && len(applied) > 0 {
		if err := opts.BeforePending(ctx, db, pending); err != nil {
			return nil, fmt.Errorf("migrate: before pending: %w", err)
		}
	}
	var done []string
	for _, m := range pending {
		if err := applyOne(ctx, conn, m, len(applied)+len(done)+1, opts.Clock.Now()); err != nil {
			return done, err
		}
		done = append(done, m.Name)
	}
	return done, nil
}

type record struct{ name, sum string }

func recorded(ctx context.Context, conn *sql.Conn) ([]record, error) {
	rows, err := conn.QueryContext(ctx, `SELECT name, sha256 FROM schema_migrations ORDER BY seq`)
	if err != nil {
		return nil, fmt.Errorf("migrate: read records: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []record
	for rows.Next() {
		var r record
		if err := rows.Scan(&r.name, &r.sum); err != nil {
			return nil, fmt.Errorf("migrate: read records: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// plan checks the applied prefix against the list and returns what is pending.
func plan(migrations []Migration, applied []record) ([]Migration, error) {
	for i, r := range applied {
		if i >= len(migrations) || migrations[i].Name != r.name {
			return nil, fmt.Errorf("%w: recorded %q at position %d", ErrNewerDatabase, r.name, i+1)
		}
		if checksum(migrations[i]) != r.sum {
			return nil, fmt.Errorf("%w: %q", ErrChecksum, r.name)
		}
	}
	return migrations[len(applied):], nil
}

func applyOne(ctx context.Context, conn *sql.Conn, m Migration, seq int, now time.Time) (err error) {
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("migrate %s: begin: %w", m.Name, err)
	}
	defer func() {
		if err != nil {
			// A fresh context: the caller's may be the reason we are failing, and the rollback must still run.
			_, rbErr := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK")
			err = errors.Join(err, rbErr)
		}
	}()
	// Another process may have applied it between our read and our lock.
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE name = ?`, m.Name).Scan(&n); err != nil {
		return fmt.Errorf("migrate %s: %w", m.Name, err)
	}
	if n == 0 {
		if _, err := conn.ExecContext(ctx, m.SQL); err != nil {
			return fmt.Errorf("migrate %s: %w", m.Name, err)
		}
		if _, err := conn.ExecContext(ctx,
			`INSERT INTO schema_migrations(name, sha256, applied_at, seq) VALUES(?,?,?,?)`,
			m.Name, checksum(m), now.Unix(), seq); err != nil {
			return fmt.Errorf("migrate %s: record: %w", m.Name, err)
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("migrate %s: commit: %w", m.Name, err)
	}
	return nil
}

func checksum(m Migration) string {
	sum := sha256.Sum256([]byte(m.SQL))
	return hex.EncodeToString(sum[:])
}

func validate(migrations []Migration, opts Options) error {
	seen := make(map[string]bool, len(migrations))
	for _, m := range migrations {
		switch {
		case strings.TrimSpace(m.Name) == "":
			return fmt.Errorf("%w: empty name", ErrInvalid)
		case seen[m.Name]:
			return fmt.Errorf("%w: duplicate name %q", ErrInvalid, m.Name)
		case strings.TrimSpace(m.SQL) == "":
			return fmt.Errorf("%w: %q has no SQL", ErrInvalid, m.Name)
		}
		seen[m.Name] = true
		if opts.NeverDestructive && destructive(m.SQL) {
			return fmt.Errorf("%w: %q", ErrDestructive, m.Name)
		}
	}
	return nil
}

var (
	sqlComments = regexp.MustCompile(`(?s)--[^\n]*|/\*.*?\*/`)
	sqlStrings  = regexp.MustCompile(`'(?:[^']|'')*'`)
	onDelete    = regexp.MustCompile(`(?i)\bon\s+delete\b`)
	dropOrDel   = regexp.MustCompile(`(?i)\b(drop|delete)\b`)
)

// destructive reports whether sql contains a DROP or DELETE keyword outside comments and string literals. The foreign
// key action "ON DELETE" is a column constraint, not a statement, so it does not count.
func destructive(sql string) bool {
	s := sqlStrings.ReplaceAllString(sqlComments.ReplaceAllString(sql, " "), "''")
	return dropOrDel.MatchString(onDelete.ReplaceAllString(s, " "))
}

// Pending reads, without writing anything, how many of migrations db still has to apply. It fails with
// ErrNewerDatabase when db recorded a migration this list does not know (a newer build wrote it) and with
// ErrChecksum when an applied migration was edited. A database that never recorded any reports every migration
// pending. Index opening uses it to tell "migrate quietly" from "needs an upgrade" (decisions/ix-01-index-version.md).
func Pending(ctx context.Context, db *sql.DB, migrations []Migration) (int, error) {
	if err := validate(migrations, Options{}); err != nil {
		return 0, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, fmt.Errorf("migrate: %w", err)
	}
	defer func() { _ = conn.Close() }()
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&n); err != nil {
		return 0, fmt.Errorf("migrate: %w", err)
	}
	if n == 0 {
		return len(migrations), nil
	}
	applied, err := recorded(ctx, conn)
	if err != nil {
		return 0, err
	}
	pending, err := plan(migrations, applied)
	if err != nil {
		return 0, err
	}
	return len(pending), nil
}
