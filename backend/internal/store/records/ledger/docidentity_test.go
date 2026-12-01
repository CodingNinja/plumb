package ledger_test

import (
	"testing"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func TestContractDocIdentity(t *testing.T) {
	t.Parallel()
	storetest.RunDocIdentity(t, func(t *testing.T) storetest.DocIdentityFixture {
		f := open(t)
		id, ok := f.Store.(store.DocIdentityLedger)
		if !ok {
			t.Fatal("the ledger store does not implement DocIdentityLedger")
		}
		return storetest.DocIdentityFixture{Ledger: f.Store, Identity: id, Feed: f.Feed, IDs: f.IDs}
	})
}
