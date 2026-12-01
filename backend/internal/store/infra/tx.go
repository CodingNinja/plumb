package infra

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"plumb.app/backend/internal/store"
)

// Errors returned by Tx; test with errors.Is.
var (
	// ErrTxDone means a Tx was used after its unit returned.
	ErrTxDone = errors.New("infra: unit of work already finished")
	// ErrBadChange means a change lacks a field its feed requires or sets one the feed does not keep.
	ErrBadChange = errors.New("infra: change does not fit the feed")
	// ErrNoFeed means the database kind has no change feed (cache, activity).
	ErrNoFeed = errors.New("infra: database kind has no change feed")
)

// Tx is the handle a unit of work gets from Update. It is valid only until the unit's function returns; the
// statements run inside the unit's SAVEPOINT on the lane's writer connection.
type Tx struct {
	ctx  context.Context
	conn *sql.Conn
	db   *DB
	done bool
}

var _ store.Emitter = (*Tx)(nil)

// Context returns the caller's context without its cancellation: a unit that has started runs to the end.
func (tx *Tx) Context() context.Context { return tx.ctx }

// Exec runs a statement in the unit.
func (tx *Tx) Exec(query string, args ...any) (sql.Result, error) {
	if tx.done {
		return nil, ErrTxDone
	}
	return tx.conn.ExecContext(tx.ctx, query, args...)
}

// Query runs a query in the unit; the caller closes the rows before the unit returns.
func (tx *Tx) Query(query string, args ...any) (*sql.Rows, error) {
	if tx.done {
		return nil, ErrTxDone
	}
	return tx.conn.QueryContext(tx.ctx, query, args...)
}

// QueryRow runs a query that returns at most one row. Like every Tx method it must not be used after the unit
// returns; then the row's Scan reports ErrTxDone.
func (tx *Tx) QueryRow(query string, args ...any) *Row {
	if tx.done {
		return &Row{err: ErrTxDone}
	}
	return &Row{row: tx.conn.QueryRowContext(tx.ctx, query, args...)}
}

// Row is the result of Tx.QueryRow.
type Row struct {
	row *sql.Row
	err error
}

// Scan copies the row's columns into dest; it returns sql.ErrNoRows if there was no row.
func (r *Row) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return r.row.Scan(dest...)
}

// Emit appends c to the file's change_feed in the unit's transaction (S4). A zero At is stamped from the DB's clock.
//
//nolint:gocritic // hugeParam: store.Emitter takes a value so Emit cannot change the caller's Change.
func (tx *Tx) Emit(c store.Change) error {
	if tx.done {
		return ErrTxDone
	}
	if c.At.IsZero() {
		c.At = tx.db.clock.Now()
	}
	if c.EntityKind == "" || c.EntityID == "" || !c.Op.Valid() {
		return fmt.Errorf("%w: entity kind, entity id and a valid op are required", ErrBadChange)
	}
	at := c.At.UTC().UnixMilli()
	switch tx.db.kind {
	case KindIndex:
		if c.RepoID == "" || c.ViewID == "" || c.OrgID != "" || c.ActorID != "" {
			return fmt.Errorf("%w: the index feed needs repo and view and keeps no org or actor", ErrBadChange)
		}
		_, err := tx.Exec(`INSERT INTO change_feed(repo_id, view_id, entity_kind, entity_id, op, content_hash, at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c.RepoID, c.ViewID, c.EntityKind, c.EntityID, string(c.Op), nullable(c.ContentHash), at)
		return wrapEmit(err)
	case KindLedger:
		if c.OrgID == "" || c.ViewID != "" || c.ContentHash != "" {
			return fmt.Errorf("%w: the ledger feed needs an org and keeps no view or content hash", ErrBadChange)
		}
		_, err := tx.Exec(`INSERT INTO change_feed(org_id, repo_id, entity_kind, entity_id, op, actor_id, at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c.OrgID, nullable(c.RepoID), c.EntityKind, c.EntityID, string(c.Op), nullable(c.ActorID), at)
		return wrapEmit(err)
	default:
		return ErrNoFeed
	}
}

func wrapEmit(err error) error {
	if err != nil {
		return fmt.Errorf("infra: emit change: %w", err)
	}
	return nil
}

// nullable stores an empty optional string as NULL.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// runUnit runs one unit in its own SAVEPOINT. unitErr is the unit's own result (it was rolled back alone); fatal
// means the savepoint machinery failed and the whole transaction must be abandoned.
func runUnit(ctx context.Context, conn *sql.Conn, db *DB, u *unit) (unitErr, fatal error) {
	if _, err := conn.ExecContext(ctx, "SAVEPOINT unit"); err != nil {
		return nil, fmt.Errorf("infra: savepoint: %w", err)
	}
	tx := &Tx{ctx: context.WithoutCancel(u.ctx), conn: conn, db: db}
	unitErr = call(u.fn, tx)
	tx.done = true
	if unitErr != nil {
		if _, err := conn.ExecContext(ctx, "ROLLBACK TO unit"); err != nil {
			return nil, fmt.Errorf("infra: roll back unit: %w", err)
		}
	}
	if _, err := conn.ExecContext(ctx, "RELEASE unit"); err != nil {
		return nil, fmt.Errorf("infra: release unit: %w", err)
	}
	return unitErr, nil
}

// call runs fn and turns a panic into an error, so one unit's bug cannot take the lane (and every queued caller)
// down with it.
func call(fn func(*Tx) error, tx *Tx) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: %v", ErrUnitPanicked, r)
		}
	}()
	return fn(tx)
}
