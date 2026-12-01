package index_test

import (
	"testing"

	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

func openSearch(t *testing.T) storetest.SearchFixture {
	f, db := openContentDB(t)
	s, err := recindex.NewSearch(db)
	storetest.NoErr(t, err, "NewSearch")
	return storetest.SearchFixture{Search: s, Contents: f, Integrity: func(t *testing.T) {
		t.Helper()
		storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error {
			_, err := tx.Exec(`INSERT INTO fts_sections(fts_sections, rank) VALUES ('integrity-check', 1)`)
			return err
		}), "fts_sections integrity-check")
	}}
}

func TestContractSearchIndex(t *testing.T) {
	t.Parallel()
	storetest.RunSearchIndex(t, openSearch)
}
