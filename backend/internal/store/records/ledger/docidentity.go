package ledger

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

var _ store.DocIdentityLedger = (*Ledger)(nil)

// Cursors of the two doc-identity lists hold the last row's (time, doc id) sort key (S8, S9) behind their own prefix,
// so a cursor of one list is refused by the other.
const (
	anchorCursorPrefix = "da1."
	aliasCursorPrefix  = "dl1."
)

// repoOrg reads the organisation of a registered repository inside a unit.
func repoOrg(tx *infra.Tx, id repo.RepoID) (actor.OrgID, error) {
	var org string
	err := tx.QueryRow(`SELECT org_id FROM repositories WHERE id = ?`, id.String()).Scan(&org)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound(id)
	}
	return actor.OrgID(org), err
}

// minHashBlob stores the anchor signature as 16 little-endian uint32 (decisions/m3b-03-content-store.md).
func minHashBlob(v []uint32) []byte {
	b := make([]byte, 0, 4*len(v))
	for _, x := range v {
		b = binary.LittleEndian.AppendUint32(b, x)
	}
	return b
}

func minHashFromBlob(b []byte) ([]uint32, error) {
	if len(b) != 4*store.AnchorMinHashValues {
		return nil, fmt.Errorf("ledger: stored anchor signature has %d bytes, want %d", len(b), 4*store.AnchorMinHashValues)
	}
	v := make([]uint32, store.AnchorMinHashValues)
	for i := range v {
		v[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return v, nil
}

// CaptureAnchor implements store.DocIdentityLedger.
func (l *Ledger) CaptureAnchor(ctx context.Context, id repo.RepoID, a *store.Anchor) error {
	if a.Doc.IsZero() || a.Path.IsZero() || a.ContentOID.IsZero() || a.NormalizedSHA256 == "" || a.CapturedAt.IsZero() ||
		len(a.MinHash) != store.AnchorMinHashValues {
		return fmt.Errorf("%w: need a doc, path, content oid, normalized hash, %d minhash values and a time",
			store.ErrInvalidAnchor, store.AnchorMinHashValues)
	}
	return l.db.Update(ctx, func(tx *infra.Tx) error {
		org, err := repoOrg(tx, id)
		if err != nil {
			return err
		}
		sig := minHashBlob(a.MinHash)
		var path, oid, norm string
		var old []byte
		err = tx.QueryRow(`SELECT path, content_oid, normalized_sha256, minhash_sig FROM doc_anchors
			WHERE repo_id = ? AND doc_id = ? AND captured_at = ?`, id.String(), a.Doc.String(), ms(a.CapturedAt)).
			Scan(&path, &oid, &norm, &old)
		switch {
		case err == nil:
			if path == a.Path.String() && oid == a.ContentOID.String() && norm == a.NormalizedSHA256 && bytes.Equal(old, sig) {
				return nil
			}
			return fmt.Errorf("%w: %s at %d", store.ErrAnchorConflict, a.Doc, ms(a.CapturedAt))
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		if _, err := tx.Exec(`INSERT INTO doc_anchors(repo_id, doc_id, path, content_oid, normalized_sha256, minhash_sig,
			captured_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, id.String(), a.Doc.String(), a.Path.String(),
			a.ContentOID.String(), a.NormalizedSHA256, sig, ms(a.CapturedAt)); err != nil {
			return err
		}
		return tx.Emit(store.Change{
			OrgID: string(org), RepoID: id.String(), EntityKind: store.EntityDocAnchor,
			EntityID: a.Doc.String(), Op: store.OpUpsert,
		})
	})
}

// aliasUnit is the store.AliasTx of one unit; actorID is empty for automatic rows.
type aliasUnit struct {
	tx      *infra.Tx
	repo    repo.RepoID
	org     actor.OrgID
	actorID string
	user    bool
	done    bool
}

// Add implements store.AliasTx.
func (u *aliasUnit) Add(a *store.Alias) error {
	if u.done {
		return errUnitDone
	}
	return u.put(a)
}

func (u *aliasUnit) invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", store.ErrInvalidAlias, fmt.Sprintf(format, args...))
}

func (u *aliasUnit) put(a *store.Alias) error {
	switch {
	case a.Doc.IsZero() || a.Canonical.IsZero() || a.At.IsZero():
		return u.invalid("need an alias, a canonical doc and a time")
	case u.user && (a.Method != store.MethodUser || !a.Reason.User()):
		return u.invalid("a user decision needs method user and a user_* reason, got %s/%s", a.Method, a.Reason)
	case !u.user && (!a.Method.Automatic() || !a.Reason.Valid() || a.Reason.User()):
		return u.invalid("an automatic row needs method exact, path or lineage and a non-user reason, got %s/%s",
			a.Method, a.Reason)
	}
	// Resolve the target to its canonical form (one hop is stored, so one lookup is enough).
	target := a.Canonical.String()
	switch err := u.tx.QueryRow(`SELECT canonical_doc_id FROM doc_aliases WHERE repo_id = ? AND alias_doc_id = ?`,
		u.repo.String(), target).Scan(&target); {
	case err == nil, errors.Is(err, sql.ErrNoRows):
	default:
		return err
	}
	if target == a.Doc.String() {
		return fmt.Errorf("%w: %s -> %s", store.ErrAliasCycle, a.Doc, a.Canonical)
	}
	var oldCanon, oldMethod, oldReason string
	err := u.tx.QueryRow(`SELECT canonical_doc_id, method, reason FROM doc_aliases WHERE repo_id = ? AND alias_doc_id = ?`,
		u.repo.String(), a.Doc.String()).Scan(&oldCanon, &oldMethod, &oldReason)
	switch {
	case err == nil:
		if !u.user && oldMethod == string(store.MethodUser) {
			// A person's decision stands: automatic re-attachment never replaces it.
			return nil
		}
		if oldCanon == target && oldMethod == string(a.Method) && oldReason == string(a.Reason) {
			return nil
		}
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	// Everything that pointed at a.Doc now points at the new canonical doc, in this unit.
	rows, err := u.tx.Query(`SELECT alias_doc_id FROM doc_aliases WHERE repo_id = ? AND canonical_doc_id = ?
		ORDER BY alias_doc_id`, u.repo.String(), a.Doc.String())
	if err != nil {
		return err
	}
	var moved []string
	for rows.Next() {
		var x string
		if err := rows.Scan(&x); err != nil {
			_ = rows.Close()
			return err
		}
		moved = append(moved, x)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	var actorID any
	if u.actorID != "" {
		actorID = u.actorID
	}
	if _, err := u.tx.Exec(`INSERT INTO doc_aliases(repo_id, alias_doc_id, canonical_doc_id, reason, method, at, org_id,
		actor_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(repo_id, alias_doc_id) DO UPDATE SET
		canonical_doc_id = excluded.canonical_doc_id, reason = excluded.reason, method = excluded.method,
		at = excluded.at, org_id = excluded.org_id, actor_id = excluded.actor_id`,
		u.repo.String(), a.Doc.String(), target, string(a.Reason), string(a.Method), ms(a.At), string(u.org), actorID); err != nil {
		return err
	}
	if err := u.emit(a.Doc.String()); err != nil {
		return err
	}
	for _, x := range moved {
		if _, err := u.tx.Exec(`UPDATE doc_aliases SET canonical_doc_id = ? WHERE repo_id = ? AND alias_doc_id = ?`,
			target, u.repo.String(), x); err != nil {
			return err
		}
		if err := u.emit(x); err != nil {
			return err
		}
	}
	return nil
}

func (u *aliasUnit) emit(doc string) error {
	return u.tx.Emit(store.Change{
		OrgID: string(u.org), RepoID: u.repo.String(), EntityKind: store.EntityDocAlias,
		EntityID: doc, Op: store.OpUpsert, ActorID: u.actorID,
	})
}

// UpdateAliases implements store.DocIdentityLedger.
func (l *Ledger) UpdateAliases(ctx context.Context, id repo.RepoID, org actor.OrgID, fn func(store.AliasTx) error) error {
	return l.db.Update(ctx, func(tx *infra.Tx) error {
		have, err := repoOrg(tx, id)
		if err != nil {
			return err
		}
		if have != org {
			return fmt.Errorf("ledger: org %q is not the org %q of repository %s", org, have, id)
		}
		u := &aliasUnit{tx: tx, repo: id, org: org}
		defer func() { u.done = true }()
		return fn(u)
	})
}

// UserAlias implements store.DocIdentityLedger.
func (l *Ledger) UserAlias(ctx context.Context, who actor.Actor, id repo.RepoID, a *store.Alias) error {
	if who.Org == "" || who.Subject == "" || who.Kind != actor.Human {
		return fmt.Errorf("ledger: a user alias needs a human actor with org and subject, got %+v", who)
	}
	return l.db.Update(ctx, func(tx *infra.Tx) error {
		have, err := repoOrg(tx, id)
		if err != nil {
			return err
		}
		if have != who.Org {
			return fmt.Errorf("ledger: actor org %q is not the org %q of repository %s", who.Org, have, id)
		}
		return (&aliasUnit{tx: tx, repo: id, org: have, actorID: string(who.Subject), user: true}).put(a)
	})
}

// Resolve implements store.DocIdentityLedger.
func (l *Ledger) Resolve(ctx context.Context, id repo.RepoID, uid core.DocUID) (core.DocUID, error) {
	var canon string
	err := l.db.Readers().QueryRowContext(ctx, `SELECT canonical_doc_id FROM doc_aliases WHERE repo_id = ? AND alias_doc_id = ?`,
		id.String(), uid.String()).Scan(&canon)
	if errors.Is(err, sql.ErrNoRows) {
		return uid, nil
	}
	if err != nil {
		return core.DocUID{}, err
	}
	return core.ParseDocUID(canon)
}

func encodeTimeCursor(prefix string, at int64, doc string) store.Cursor {
	return store.Cursor(prefix + base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(at, 10)+"\x00"+doc)))
}

func decodeTimeCursor(prefix string, c store.Cursor) (at int64, doc string, err error) {
	bad := fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(c))
	enc, ok := strings.CutPrefix(string(c), prefix)
	if !ok {
		return 0, "", bad
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return 0, "", bad
	}
	a, doc, ok := strings.Cut(string(raw), "\x00")
	if !ok || doc == "" {
		return 0, "", bad
	}
	if at, err = strconv.ParseInt(a, 10, 64); err != nil {
		return 0, "", bad
	}
	return at, doc, nil
}

const anchorColumns = `doc_id, path, content_oid, normalized_sha256, minhash_sig, captured_at`

func scanAnchor(s scanner) (store.Anchor, error) {
	var (
		a              store.Anchor
		doc, path, oid string
		sig            []byte
		captured       int64
		minhash        []uint32
		parsedPath     core.RepoPath
		parsedOID      core.ContentOID
		parsedDoc      core.DocUID
	)
	err := s.Scan(&doc, &path, &oid, &a.NormalizedSHA256, &sig, &captured)
	if err != nil {
		return a, err
	}
	if parsedDoc, err = core.ParseDocUID(doc); err != nil {
		return a, fmt.Errorf("ledger: stored anchor doc id: %w", err)
	}
	if parsedPath, err = core.ParseRepoPath(path); err != nil {
		return a, fmt.Errorf("ledger: stored anchor path: %w", err)
	}
	if parsedOID, err = core.ParseContentOID(oid); err != nil {
		return a, fmt.Errorf("ledger: stored anchor oid: %w", err)
	}
	if minhash, err = minHashFromBlob(sig); err != nil {
		return a, err
	}
	a.Doc, a.Path, a.ContentOID, a.MinHash, a.CapturedAt = parsedDoc, parsedPath, parsedOID, minhash, time.UnixMilli(captured).UTC()
	return a, nil
}

// Anchors implements store.DocIdentityLedger.
func (l *Ledger) Anchors(ctx context.Context, id repo.RepoID, page store.Page) ([]store.Anchor, store.Cursor, error) {
	page = page.Normalize()
	query, args := `SELECT `+anchorColumns+` FROM doc_anchors WHERE repo_id = ?`, []any{id.String()}
	if page.Cursor != "" {
		at, doc, err := decodeTimeCursor(anchorCursorPrefix, page.Cursor)
		if err != nil {
			return nil, "", err
		}
		query += ` AND (captured_at, doc_id) > (?, ?)`
		args = append(args, at, doc)
	}
	query += ` ORDER BY captured_at, doc_id LIMIT ?`
	out, err := queryAll(ctx, l, query, append(args, page.Limit+1), scanAnchor)
	if err != nil {
		return nil, "", err
	}
	if len(out) <= page.Limit {
		return out, "", nil
	}
	out = out[:page.Limit]
	last := out[len(out)-1]
	return out, encodeTimeCursor(anchorCursorPrefix, ms(last.CapturedAt), last.Doc.String()), nil
}

func queryAll[T any](ctx context.Context, l *Ledger, query string, args []any, scan func(scanner) (T, error)) ([]T, error) {
	rows, err := l.db.Readers().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// LatestAnchors implements store.DocIdentityLedger.
func (l *Ledger) LatestAnchors(ctx context.Context, id repo.RepoID) iter.Seq2[store.Anchor, error] {
	return func(yield func(store.Anchor, error) bool) {
		rows, err := l.db.Readers().QueryContext(ctx, `SELECT `+anchorColumns+` FROM doc_anchors a WHERE repo_id = ?
			AND captured_at = (SELECT MAX(captured_at) FROM doc_anchors WHERE repo_id = a.repo_id AND doc_id = a.doc_id)
			ORDER BY doc_id`, id.String())
		if err != nil {
			yield(store.Anchor{}, err)
			return
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			a, err := scanAnchor(rows)
			if !yield(a, err) || err != nil {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(store.Anchor{}, err)
		}
	}
}

// Aliases implements store.DocIdentityLedger.
func (l *Ledger) Aliases(ctx context.Context, id repo.RepoID, page store.Page) ([]store.Alias, store.Cursor, error) {
	page = page.Normalize()
	query := `SELECT alias_doc_id, canonical_doc_id, reason, method, at, org_id, actor_id FROM doc_aliases WHERE repo_id = ?`
	args := []any{id.String()}
	if page.Cursor != "" {
		at, doc, err := decodeTimeCursor(aliasCursorPrefix, page.Cursor)
		if err != nil {
			return nil, "", err
		}
		query += ` AND (at, alias_doc_id) > (?, ?)`
		args = append(args, at, doc)
	}
	query += ` ORDER BY at, alias_doc_id LIMIT ?`
	out, err := queryAll(ctx, l, query, append(args, page.Limit+1), func(s scanner) (store.Alias, error) {
		var (
			a               store.Alias
			doc, canon, org string
			reason, method  string
			at              int64
			actorID         sql.NullString
		)
		if err := s.Scan(&doc, &canon, &reason, &method, &at, &org, &actorID); err != nil {
			return a, err
		}
		var err error
		if a.Doc, err = core.ParseDocUID(doc); err != nil {
			return a, fmt.Errorf("ledger: stored alias: %w", err)
		}
		if a.Canonical, err = core.ParseDocUID(canon); err != nil {
			return a, fmt.Errorf("ledger: stored alias: %w", err)
		}
		a.Reason, a.Method, a.At = store.AliasReason(reason), store.AliasMethod(method), time.UnixMilli(at).UTC()
		a.OrgID, a.ActorID = actor.OrgID(org), actor.SubjectID(actorID.String)
		return a, nil
	})
	if err != nil {
		return nil, "", err
	}
	if len(out) <= page.Limit {
		return out, "", nil
	}
	out = out[:page.Limit]
	last := out[len(out)-1]
	return out, encodeTimeCursor(aliasCursorPrefix, ms(last.At), last.Doc.String()), nil
}

// Referenced implements store.DocIdentityLedger. A document is referenced when it has an anchor (every judgment
// writes one, §9.1.2) or a pinned override.
func (l *Ledger) Referenced(ctx context.Context, id repo.RepoID) iter.Seq2[core.DocUID, error] {
	return func(yield func(core.DocUID, error) bool) {
		rows, err := l.db.Readers().QueryContext(ctx, `SELECT doc_id FROM doc_anchors WHERE repo_id = ?
			UNION SELECT doc_id FROM doc_overrides WHERE repo_id = ? ORDER BY doc_id`, id.String(), id.String())
		if err != nil {
			yield(core.DocUID{}, err)
			return
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				yield(core.DocUID{}, err)
				return
			}
			uid, err := core.ParseDocUID(s)
			if !yield(uid, err) || err != nil {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(core.DocUID{}, err)
		}
	}
}

// Orphans implements store.DocIdentityLedger.
func (l *Ledger) Orphans(ctx context.Context, id repo.RepoID, liveUIDs iter.Seq[core.DocUID]) ([]core.DocUID, error) {
	live := map[core.DocUID]struct{}{}
	for u := range liveUIDs {
		live[u] = struct{}{}
	}
	aliased := map[string]struct{}{}
	rows, err := l.db.Readers().QueryContext(ctx, `SELECT alias_doc_id FROM doc_aliases WHERE repo_id = ?`, id.String())
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			_ = rows.Close()
			return nil, err
		}
		aliased[s] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var out []core.DocUID
	for uid, err := range l.Referenced(ctx, id) {
		if err != nil {
			return nil, err
		}
		if _, ok := live[uid]; ok {
			continue
		}
		if _, ok := aliased[uid.String()]; ok {
			continue
		}
		out = append(out, uid)
	}
	return slices.Clip(out), nil
}
