package ledger_test

import (
	"errors"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	recledger "plumb.app/backend/internal/store/records/ledger"
	"plumb.app/backend/internal/store/storetest"
)

// A consent is recorded once while it is in force, by a person of the repository's organisation only.
func TestAnnotationConsentIsRecordedOnce(t *testing.T) {
	t.Parallel()
	f := open(t)
	l := f.Store.(*recledger.Ledger)
	ctx := t.Context()
	owner := actor.LocalOwner()
	r := store.Repository{
		ID: f.IDs.New(), DisplayName: "r", RootPath: "/work/r", OrgID: owner.Org,
		Locator: repo.Locator{Kind: repo.LocatorFileID, Data: []byte(`{"v":1}`)}, AddedAt: storetest.Epoch,
		QuietStartUntil: storetest.Epoch.Add(time.Hour),
	}
	storetest.NoErr(t, l.Update(ctx, owner, func(tx store.LedgerTx) error { return tx.InsertRepository(&r) }), "insert")

	ok, _, err := l.ConsentInForce(ctx, r.ID, recledger.ConsentShareAnnotations)
	if err != nil || ok {
		t.Fatalf("in force before any grant: %v %v", ok, err)
	}
	granted, err := l.GrantConsent(ctx, owner, r.ID, recledger.ConsentShareAnnotations, "repository", "c1", storetest.Epoch)
	if err != nil || !granted {
		t.Fatalf("grant: %v %v", granted, err)
	}
	granted, err = l.GrantConsent(ctx, owner, r.ID, recledger.ConsentShareAnnotations, "repository", "c2", storetest.Epoch.Add(time.Hour))
	if err != nil || granted {
		t.Fatalf("second grant wrote a row: %v %v", granted, err)
	}
	ok, since, err := l.ConsentInForce(ctx, r.ID, recledger.ConsentShareAnnotations)
	if err != nil || !ok || !since.Equal(storetest.Epoch) {
		t.Fatalf("in force %v since %v: %v", ok, since, err)
	}
	agent := actor.Actor{Org: owner.Org, Subject: "agent:x", Kind: actor.Agent}
	if _, err := l.GrantConsent(ctx, agent, r.ID, recledger.ConsentShareAnnotations, "repository", "c3", storetest.Epoch); !errors.Is(err, store.ErrActorNotAllowed) {
		t.Fatalf("an agent consented: %v", err)
	}
	other := actor.Actor{Org: "org-other", Subject: "user:bo", Kind: actor.Human}
	if _, err := l.GrantConsent(ctx, other, r.ID, "remote_images", "repository", "c4", storetest.Epoch); !errors.Is(err, store.ErrActorNotAllowed) {
		t.Fatalf("another organisation consented: %v", err)
	}
}
