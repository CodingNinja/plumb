package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// ConsentShareAnnotations is the consent to write this repository's judgments into the repository itself
// (.plumb/annotations.json, APP_DESIGN §9.5).
const ConsentShareAnnotations = "share_annotations"

// EntityConsent is the change-feed entity kind of a ledger.consents row (the id is the consent id).
const EntityConsent = "consent"

// GrantConsent records that who agreed to kind for repository id, scope saying what it covers ("repository").
// While a consent of that kind is in force for the repository nothing is written and granted is false; otherwise
// a row with consentID is added (and its change-feed row) and granted is true. Only a person consents.
func (l *Ledger) GrantConsent(ctx context.Context, who actor.Actor, id repo.RepoID, kind, scope, consentID string, at time.Time) (granted bool, err error) {
	if who.Kind != actor.Human || who.Org == "" || who.Subject == "" {
		return false, fmt.Errorf("%w: only a person consents, got %+v", store.ErrActorNotAllowed, who)
	}
	if consentID == "" || kind == "" || scope == "" {
		return false, errors.New("ledger: a consent needs an id, a kind and a scope")
	}
	err = l.db.Update(ctx, func(tx *infra.Tx) error {
		org, err := repoOrg(tx, id)
		if err != nil {
			return err
		}
		if org != who.Org {
			return fmt.Errorf("%w: repository %s belongs to another organisation", store.ErrActorNotAllowed, id)
		}
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM consents WHERE repo_id = ? AND kind = ? AND revoked_at IS NULL`,
			id.String(), kind).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		if _, err := tx.Exec(`INSERT INTO consents (id, repo_id, kind, scope, granted_at, revoked_at, org_id, actor_id)
			VALUES (?, ?, ?, ?, ?, NULL, ?, ?)`, consentID, id.String(), kind, scope, ms(at), string(org), string(who.Subject)); err != nil {
			return err
		}
		granted = true
		return tx.Emit(store.Change{
			OrgID: string(org), RepoID: id.String(), EntityKind: EntityConsent, EntityID: consentID, Op: store.OpUpsert,
			ActorID: string(who.Subject),
		})
	})
	return granted, err
}

// ConsentInForce reports whether a consent of kind is in force (granted, not revoked) for repository id, and since
// when (the earliest grant in force).
func (l *Ledger) ConsentInForce(ctx context.Context, id repo.RepoID, kind string) (ok bool, since time.Time, err error) {
	var at sql.NullInt64
	err = l.db.Readers().QueryRowContext(ctx, `SELECT min(granted_at) FROM consents
		WHERE repo_id = ? AND kind = ? AND revoked_at IS NULL`, id.String(), kind).Scan(&at)
	if err != nil || !at.Valid {
		return false, time.Time{}, err
	}
	return true, time.UnixMilli(at.Int64).UTC(), nil
}
