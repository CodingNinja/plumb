// Package ledger holds the schema of ledger.sqlite (APP_DESIGN section 9.4 with the AM1 additions): judgments and
// receipts, migrated forever and never destructively (section 9.1).
//
// ledger.sql is migration v1. It is never edited: its SHA-256 is pinned by a test and recorded in every ledger's
// schema_migrations, so a later change is a new, additive migration appended to Migrations. ledger.classes tags every
// column with its data class (AM1 section 12 S42).
package ledger

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"strconv"

	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/classify"
)

// SchemaVersion is the logical schema version (AM1 section 12 S13) that the newest migration in Migrations leaves in
// ledger_meta.schema_version.
const SchemaVersion = 4

// V1Name is the recorded name of migration v1. It never changes.
const V1Name = "0001_ledger_v1"

// V2Name is the recorded name of migration 0002: tombstones of removed repositories (an-05).
const V2Name = "0002_removed_repositories"

// V3Name is the recorded name of migration 0003: when an applied proposal was undone (fp-43a).
const V3Name = "0003_proposal_undone_at"

// V4Name is the recorded name of migration 0004: doc_aliases.reason gains history_deepened (t-7).
const V4Name = "0004_history_deepened_reason"

// Keys of ledger_meta written by the migrations.
const (
	MetaSchemaVersion = "schema_version"
	MetaCreatedAt     = "created_at"
)

// ClassesFile is the name of the classification sidecar inside Files.
const ClassesFile = "ledger.classes"

//go:embed ledger.sql
var v1SQL string

//go:embed 0002_removed_repositories.sql
var v2SQL string

//go:embed 0003_proposal_undone_at.sql
var v3SQL string

//go:embed 0004_history_deepened_reason.sql
var v4SQL string

// Files holds the migrations' SQL and ledger.classes.
//
//go:embed ledger.sql 0002_removed_repositories.sql 0003_proposal_undone_at.sql 0004_history_deepened_reason.sql ledger.classes
var Files embed.FS

// ErrNoClock is returned by Migrate when opts.Clock is nil: created_at must come from the injected clock (S14).
var ErrNoClock = errors.New("ledger: migrate needs an injected clock")

// Migrations returns the ledger's migrations in order. The slice is fresh on every call.
func Migrations() []migrate.Migration {
	return []migrate.Migration{{Name: V1Name, SQL: v1SQL}, {Name: V2Name, SQL: v2SQL}, {Name: V3Name, SQL: v3SQL}, {Name: V4Name, SQL: v4SQL}}
}

// Classes parses ledger.classes.
func Classes() (classify.Tags, error) {
	return classify.Parse(Files, ClassesFile)
}

// Migrate brings a ledger up to date and returns the migrations it applied. It always sets NeverDestructive and keeps
// the caller's BeforePending (the backup hook) and Clock, which is required.
//
// The first time v1 is applied it records ledger_meta.created_at as the clock's Unix milliseconds. The SQL of v1 cannot
// hold a time (its checksum is pinned), so the stamp is a separate, idempotent insert; if a crash came between the two,
// the next Migrate fills it from v1's recorded applied_at.
func Migrate(ctx context.Context, db *sql.DB, opts migrate.Options) ([]string, error) {
	if opts.Clock == nil {
		return nil, ErrNoClock
	}
	opts.NeverDestructive = true
	applied, err := migrate.Apply(ctx, db, Migrations(), opts)
	if err != nil {
		return applied, err
	}
	createdAt := `SELECT applied_at * 1000 FROM schema_migrations WHERE name = ?`
	args := []any{V1Name}
	if len(applied) > 0 && applied[0] == V1Name {
		createdAt, args = `SELECT ?`, []any{opts.Clock.Now().UnixMilli()}
	}
	var ms int64
	if err := db.QueryRowContext(ctx, createdAt, args...).Scan(&ms); err != nil {
		return applied, fmt.Errorf("ledger: created_at: %w", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO ledger_meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING`,
		MetaCreatedAt, strconv.FormatInt(ms, 10)); err != nil {
		return applied, fmt.Errorf("ledger: created_at: %w", err)
	}
	return applied, nil
}
