package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"plumb.app/backend/internal/store/infra"
)

// MetaPipelineVersions is the meta key holding the indexing pipeline's versions of the last completed cold index
// (decisions/mp-03-cold-versions.md). It is absent until the first cold index finishes.
const MetaPipelineVersions = "pipeline_versions"

// MetaBackgroundDerive is the meta key holding the snapshots still waiting for their background derive (ix-02), so a
// restart goes on with them instead of indexing again. Absent or "[]" when none wait.
const MetaBackgroundDerive = "background_derive"

// metaKeys is the allowlist of keys Meta reads and writes; the other meta rows (epoch and the like) belong to the
// store itself.
var metaKeys = map[string]bool{MetaPipelineVersions: true, MetaBackgroundDerive: true}

// Meta reads and writes allowlisted operational values in the index's meta table. The table is not derived data
// (it is excluded from the L1 dump), so a write emits no change-feed row.
type Meta struct {
	db *infra.DB
}

// NewMeta returns the meta accessor of an opened index database.
func NewMeta(db *infra.DB) (*Meta, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	return &Meta{db: db}, nil
}

func checkMetaKey(key string) error {
	if !metaKeys[key] {
		return fmt.Errorf("index: meta key %q is not writable here", key)
	}
	return nil
}

// Get returns the value of key; ok is false when the key has never been set.
func (m *Meta) Get(ctx context.Context, key string) (value string, ok bool, err error) {
	if err := checkMetaKey(key); err != nil {
		return "", false, err
	}
	err = m.db.Readers().QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&value)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("index: read meta %s: %w", key, err)
	}
	return value, true, nil
}

// Set writes value under key in one unit on the index's writer lane.
func (m *Meta) Set(ctx context.Context, key, value string) error {
	if err := checkMetaKey(key); err != nil {
		return err
	}
	err := m.db.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec("INSERT INTO meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
			key, value)
		return err
	})
	if err != nil {
		return fmt.Errorf("index: write meta %s: %w", key, err)
	}
	return nil
}
