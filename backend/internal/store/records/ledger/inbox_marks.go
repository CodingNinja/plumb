package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// EntityInboxMark is the change-feed entity kind of an inbox_marks row.
const EntityInboxMark = "inbox_mark"

// MarkSeen records that who has read doc at content: the inbox_marks row (repository, person, document) takes the
// content and the time, so Today stops calling the document new until its content changes again. It reports whether
// it wrote: reading the same content a second time writes nothing (the first time stays the mark's time), so
// reopening a document is free.
//
// Only a person marks: a read by an agent or a companion fails with store.ErrActorNotAllowed. The mark is personal
// state, not a judgment: it has no undo and no judgment record, only its own feed row.
func (j *Judgments) MarkSeen(ctx context.Context, who actor.Actor, id repo.RepoID, doc core.DocUID, content core.ContentOID) (written bool, err error) {
	if who.Kind != actor.Human {
		return false, fmt.Errorf("%w: only a person marks a document seen, not a %s", store.ErrActorNotAllowed, who.Kind)
	}
	if doc.IsZero() || content.IsZero() {
		return false, invalid("a seen mark needs a document and its content")
	}
	at := j.clock.Now().UTC().Truncate(time.Millisecond)
	err = j.Ledger.Update(ctx, who, func(tx store.LedgerTx) error {
		u, ok := tx.(*unit)
		if !ok {
			return errors.New("ledger: seen mark outside the ledger's own unit")
		}
		org, err := repoOrg(u.tx, id)
		if err != nil {
			return err
		}
		if org != who.Org {
			return fmt.Errorf("%w: repository %s belongs to another organisation", store.ErrActorNotAllowed, id)
		}
		var seen string
		err = u.tx.QueryRow(`SELECT seen_content_oid FROM inbox_marks WHERE repo_id = ? AND actor_id = ? AND doc_id = ?`,
			id.String(), string(who.Subject), doc.String()).Scan(&seen)
		if err == nil && seen == content.String() {
			return nil
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := u.tx.Exec(`INSERT OR REPLACE INTO inbox_marks(repo_id, doc_id, seen_content_oid, at, actor_id) VALUES (?,?,?,?,?)`,
			id.String(), doc.String(), content.String(), ms(at), string(who.Subject)); err != nil {
			return err
		}
		written = true
		return u.tx.Emit(store.Change{
			OrgID: string(org), RepoID: id.String(), EntityKind: EntityInboxMark, EntityID: doc.String(),
			Op: store.OpUpsert, ActorID: string(who.Subject),
		})
	})
	return written, err
}
