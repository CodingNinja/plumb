package index_test

import (
	"testing"

	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

func TestContractSubsystemStore(t *testing.T) {
	t.Parallel()
	storetest.RunSubsystemStore(t, func(t *testing.T) storetest.SubsystemFixture {
		db, idx, docs, contents, id := openM5DB(t)
		s, err := recindex.NewSubsystems(db, id)
		storetest.NoErr(t, err, "NewSubsystems")
		sc, err := recindex.NewScores(db, id)
		storetest.NoErr(t, err, "NewScores")
		return storetest.SubsystemFixture{Writer: s, Reader: s, Scores: sc, Documents: docs, Contents: contents, Index: idx}
	})
}
