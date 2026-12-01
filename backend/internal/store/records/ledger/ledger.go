// Package ledger implements store.LedgerStore on SQLite for ledger.sqlite (APP_DESIGN §9.4, AM1 §6.2). Writes go
// through the ledger's writer lane (S31) and append their change-feed rows, with the actor's org and subject, in the
// same transaction (S4); reads use the read-only pool and page by cursors that encode the last sort key (S8, S9,
// S10). Nothing outside this package sees SQL.
//
// Stored units: every time is Unix milliseconds, UTC.
package ledger

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// EntityRepository is the change-feed entity kind of a ledger.repositories row.
const EntityRepository = "repository"

// Ledger is the SQLite implementation of store.LedgerStore.
type Ledger struct {
	db *infra.DB
}

var _ store.LedgerStore = (*Ledger)(nil)

// New returns the ledger store on db, which must be an opened ledger database (infra.KindLedger).
func New(db *infra.DB) (*Ledger, error) {
	if db == nil || db.Kind() != infra.KindLedger {
		return nil, errors.New("ledger: need an open ledger database")
	}
	return &Ledger{db: db}, nil
}

// Update implements store.LedgerStore.
func (l *Ledger) Update(ctx context.Context, who actor.Actor, fn func(store.LedgerTx) error) error {
	if who.Org == "" || who.Subject == "" || !who.Kind.Valid() {
		return fmt.Errorf("ledger: update needs an actor with org, subject and a valid kind, got %+v", who)
	}
	return l.db.Update(ctx, func(tx *infra.Tx) error {
		u := &unit{tx: tx, who: who}
		defer func() { u.done = true }()
		return fn(u)
	})
}

// unit is the store.LedgerTx of one lane unit.
type unit struct {
	tx   *infra.Tx
	who  actor.Actor
	done bool
}

var errUnitDone = errors.New("ledger: the transaction is only valid inside Update")

func (u *unit) emit(op store.ChangeOp, id string) error {
	return u.tx.Emit(store.Change{
		OrgID: string(u.who.Org), RepoID: id, EntityKind: EntityRepository, EntityID: id, Op: op,
		ActorID: string(u.who.Subject),
	})
}

func ms(t time.Time) int64 { return t.UTC().UnixMilli() }

func nullMS(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return ms(t)
}

// locatorArgs returns the locator and locator_kind column values; a zero Locator is stored as NULLs.
func locatorArgs(loc repo.Locator) (data, kind any, err error) {
	if loc.Kind == "" {
		if len(loc.Data) > 0 {
			return nil, nil, errors.New("ledger: locator data without a kind")
		}
		return nil, nil, nil
	}
	if !loc.Kind.Valid() {
		return nil, nil, fmt.Errorf("ledger: unknown locator kind %q", loc.Kind)
	}
	if len(loc.Data) > 0 {
		data = loc.Data
	}
	return data, string(loc.Kind), nil
}

// InsertRepository implements store.LedgerTx.
func (u *unit) InsertRepository(r *store.Repository) error {
	if u.done {
		return errUnitDone
	}
	if r.ID.IsZero() || r.RootPath == "" || r.AddedAt.IsZero() || r.QuietStartUntil.IsZero() {
		return errors.New("ledger: a repository needs an id, a root path, added_at and quiet_start_until")
	}
	org := r.OrgID
	if org == "" {
		org = u.who.Org
	}
	if org != u.who.Org {
		return fmt.Errorf("ledger: repository org %q differs from the actor's org %q", org, u.who.Org)
	}
	data, kind, err := locatorArgs(r.Locator)
	if err != nil {
		return err
	}
	var exists int
	switch err := u.tx.QueryRow(`SELECT 1 FROM repositories WHERE id = ?`, r.ID.String()).Scan(&exists); {
	case err == nil:
		return fmt.Errorf("%w: %s", store.ErrRepositoryExists, r.ID)
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	_, err = u.tx.Exec(`INSERT INTO repositories(id, display_name, root_path, org_id, locator, locator_kind,
		is_confidential, added_at, last_opened_at, quiet_start_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID.String(), r.DisplayName, r.RootPath, string(org), data, kind, r.IsConfidential,
		ms(r.AddedAt), nullMS(r.LastOpenedAt), ms(r.QuietStartUntil))
	if err != nil {
		return err
	}
	// A re-added repository (the registry reused a removed one's id) is live again: its tombstone goes.
	if _, err := u.tx.Exec(`DELETE FROM removed_repositories WHERE id = ?`, r.ID.String()); err != nil {
		return err
	}
	return u.emit(store.OpUpsert, r.ID.String())
}

// UpdateRepositoryLocation implements store.LedgerTx.
func (u *unit) UpdateRepositoryLocation(id repo.RepoID, path string, loc repo.Locator) error {
	if u.done {
		return errUnitDone
	}
	if path == "" {
		return errors.New("ledger: a repository needs a root path")
	}
	data, kind, err := locatorArgs(loc)
	if err != nil {
		return err
	}
	var oldPath string
	var oldData []byte
	var oldKind sql.NullString
	err = u.tx.QueryRow(`SELECT root_path, locator, locator_kind FROM repositories WHERE id = ?`, id.String()).
		Scan(&oldPath, &oldData, &oldKind)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound(id)
	}
	if err != nil {
		return err
	}
	if oldPath == path && oldKind.String == string(loc.Kind) && bytes.Equal(oldData, loc.Data) {
		return nil
	}
	if _, err := u.tx.Exec(`UPDATE repositories SET root_path = ?, locator = ?, locator_kind = ? WHERE id = ?`,
		path, data, kind, id.String()); err != nil {
		return err
	}
	return u.emit(store.OpUpsert, id.String())
}

// SetRepositoryConfidential implements store.LedgerTx.
func (u *unit) SetRepositoryConfidential(id repo.RepoID, confidential bool) error {
	if u.done {
		return errUnitDone
	}
	var old bool
	err := u.tx.QueryRow(`SELECT is_confidential FROM repositories WHERE id = ?`, id.String()).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound(id)
	}
	if err != nil {
		return err
	}
	if old == confidential {
		return nil
	}
	if _, err := u.tx.Exec(`UPDATE repositories SET is_confidential = ? WHERE id = ?`, confidential, id.String()); err != nil {
		return err
	}
	return u.emit(store.OpUpsert, id.String())
}

// TouchOpened implements store.LedgerTx.
func (u *unit) TouchOpened(id repo.RepoID, at time.Time) error {
	if u.done {
		return errUnitDone
	}
	res, err := u.tx.Exec(`UPDATE repositories SET last_opened_at = ? WHERE id = ?`, ms(at), id.String())
	if err != nil {
		return err
	}
	if err := wantRow(res, id); err != nil {
		return err
	}
	return u.emit(store.OpUpsert, id.String())
}

// DeleteRepository implements store.LedgerTx. In the same unit it keeps a tombstone of the row's identity (id, name,
// path, org, locator, added_at; not its settings) in removed_repositories, so that the registry can give the id back
// when the same folder is added again and the judgments kept under it re-attach (an-05).
func (u *unit) DeleteRepository(id repo.RepoID) error {
	if u.done {
		return errUnitDone
	}
	if _, err := u.tx.Exec(`INSERT OR REPLACE INTO removed_repositories(id, display_name, root_path, org_id, locator,
		locator_kind, added_at) SELECT id, display_name, root_path, org_id, locator, locator_kind, added_at
		FROM repositories WHERE id = ?`, id.String()); err != nil {
		return err
	}
	res, err := u.tx.Exec(`DELETE FROM repositories WHERE id = ?`, id.String())
	if err != nil {
		return err
	}
	if err := wantRow(res, id); err != nil {
		return err
	}
	return u.emit(store.OpDelete, id.String())
}

func wantRow(res sql.Result, id repo.RepoID) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound(id)
	}
	return nil
}

func notFound(id repo.RepoID) error { return fmt.Errorf("%w: repository %s", store.ErrNotFound, id) }

const repoColumns = `id, display_name, root_path, org_id, locator, locator_kind, is_confidential, added_at,
	last_opened_at, quiet_start_until`

type scanner interface{ Scan(dest ...any) error }

func scanRepository(s scanner) (store.Repository, error) {
	var (
		r            store.Repository
		id, org      string
		data         []byte
		kind         sql.NullString
		added, quiet int64
		opened       sql.NullInt64
	)
	if err := s.Scan(&id, &r.DisplayName, &r.RootPath, &org, &data, &kind, &r.IsConfidential, &added, &opened, &quiet); err != nil {
		return store.Repository{}, err
	}
	rid, err := ids.Parse(id)
	if err != nil {
		return store.Repository{}, fmt.Errorf("ledger: stored repository id: %w", err)
	}
	r.ID, r.OrgID = rid, actor.OrgID(org)
	r.Locator = repo.Locator{Kind: repo.LocatorKind(kind.String), Data: data}
	r.AddedAt, r.QuietStartUntil = time.UnixMilli(added).UTC(), time.UnixMilli(quiet).UTC()
	if opened.Valid {
		r.LastOpenedAt = time.UnixMilli(opened.Int64).UTC()
	}
	return r, nil
}

// MaxRemoved caps RemovedRepositories: the newest tombstones win, and an older one past the cap only means that
// folder comes back under a new id.
const MaxRemoved = 500

// RemovedRepositories lists the tombstones of the org's removed repositories, most recently removed first (an-05).
// Each carries the id, display name, root path, org, locator and first added_at of the row it replaced; the other
// fields are zero. The registry reads it (as an optional part of its store) to reuse the id of a re-added folder.
func (l *Ledger) RemovedRepositories(ctx context.Context, org actor.OrgID) ([]store.Repository, error) {
	rows, err := l.db.Readers().QueryContext(ctx, `SELECT id, display_name, root_path, org_id, locator, locator_kind,
		added_at FROM removed_repositories WHERE org_id = ? ORDER BY rowid DESC LIMIT ?`, string(org), MaxRemoved)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.Repository
	for rows.Next() {
		var (
			r       store.Repository
			id, o   string
			data    []byte
			kind    sql.NullString
			addedMS int64
		)
		if err := rows.Scan(&id, &r.DisplayName, &r.RootPath, &o, &data, &kind, &addedMS); err != nil {
			return nil, err
		}
		rid, err := ids.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("ledger: removed repository id: %w", err)
		}
		r.ID, r.OrgID, r.AddedAt = rid, actor.OrgID(o), time.UnixMilli(addedMS).UTC()
		r.Locator = repo.Locator{Kind: repo.LocatorKind(kind.String), Data: data}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Repository implements store.LedgerStore.
func (l *Ledger) Repository(ctx context.Context, id repo.RepoID) (store.Repository, error) {
	r, err := scanRepository(l.db.Readers().QueryRowContext(ctx,
		`SELECT `+repoColumns+` FROM repositories WHERE id = ?`, id.String()))
	if errors.Is(err, sql.ErrNoRows) {
		return store.Repository{}, notFound(id)
	}
	return r, err
}

// A cursor is "lg1." and the unpadded URL-safe base64 of the last row's added_at and id, separated by NUL. It holds
// a sort key, never a row id on its own (S8), and is rejected when anything else was passed (S9).
const cursorPrefix = "lg1."

func encodeCursor(added int64, id string) store.Cursor {
	raw := strconv.FormatInt(added, 10) + "\x00" + id
	return store.Cursor(cursorPrefix + base64.RawURLEncoding.EncodeToString([]byte(raw)))
}

func decodeCursor(c store.Cursor) (added int64, id string, err error) {
	bad := fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(c))
	enc, ok := strings.CutPrefix(string(c), cursorPrefix)
	if !ok {
		return 0, "", bad
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return 0, "", bad
	}
	a, id, ok := strings.Cut(string(raw), "\x00")
	if !ok {
		return 0, "", bad
	}
	added, err = strconv.ParseInt(a, 10, 64)
	if err != nil || id == "" {
		return 0, "", bad
	}
	return added, id, nil
}

// Repositories implements store.LedgerStore.
func (l *Ledger) Repositories(ctx context.Context, page store.Page) ([]store.Repository, store.Cursor, error) {
	page = page.Normalize()
	query := `SELECT ` + repoColumns + ` FROM repositories`
	var args []any
	if page.Cursor != "" {
		added, id, err := decodeCursor(page.Cursor)
		if err != nil {
			return nil, "", err
		}
		query += ` WHERE (added_at, id) > (?, ?)`
		args = append(args, added, id)
	}
	query += ` ORDER BY added_at, id LIMIT ?`
	rows, err := l.db.Readers().QueryContext(ctx, query, append(args, page.Limit+1)...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	var out []store.Repository
	for rows.Next() {
		r, err := scanRepository(rows)
		if err != nil {
			return nil, "", err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(out) <= page.Limit {
		return out, "", nil
	}
	out = out[:page.Limit]
	last := out[len(out)-1]
	return out, encodeCursor(ms(last.AddedAt), last.ID.String()), nil
}
