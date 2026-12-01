package daemon

import (
	"context"
	"encoding/json/v2"
	"fmt"

	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
)

// storedVersions reads the versions of the last completed cold index (decisions/mp-03-cold-versions.md); ok is
// false when there is none.
func storedVersions(ctx context.Context, db *infra.DB) (v pipeline.Versions, ok bool, err error) {
	m, err := recindex.NewMeta(db)
	if err != nil {
		return pipeline.Versions{}, false, err
	}
	raw, ok, err := m.Get(ctx, recindex.MetaPipelineVersions)
	if err != nil || !ok {
		return pipeline.Versions{}, false, err
	}
	if json.Unmarshal([]byte(raw), &v) != nil {
		// An unreadable value counts as none: the next cold index rewrites it.
		return pipeline.Versions{}, false, nil
	}
	return v, true, nil
}

// storeVersions records v as the versions of the cold index that just completed, in one unit on the index's lane.
func storeVersions(ctx context.Context, db *infra.DB, v pipeline.Versions) error {
	raw, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("daemon: encode versions: %w", err)
	}
	m, err := recindex.NewMeta(db)
	if err != nil {
		return err
	}
	return m.Set(ctx, recindex.MetaPipelineVersions, string(raw))
}
