package index_test

import (
	"testing"

	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

func openOverlay(t *testing.T) storetest.OverlayFixture {
	t.Helper()
	cf, db := openContentDB(t)
	repoID := cf.Index.RepoID.String()
	o, err := recindex.NewOverlays(db, repoID)
	storetest.NoErr(t, err, "NewOverlays")
	l, err := recindex.NewLinkResolutions(db, repoID)
	storetest.NoErr(t, err, "NewLinkResolutions")
	return storetest.OverlayFixture{Writer: o, Reader: o, Links: l, LinkReader: l, Content: cf}
}

func TestContractOverlayStore(t *testing.T) {
	t.Parallel()
	storetest.RunOverlayStore(t, openOverlay)
}
