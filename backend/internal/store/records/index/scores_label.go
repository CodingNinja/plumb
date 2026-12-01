package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// DocLabels are the L2 labels of one document of a snapshot (test support reads them; the product reads them
// through the score lists).
type DocLabels struct {
	// Authority is snapshot_documents.authority_label ("" when none) and Contested authority_contested.
	Authority string
	Contested bool
	// LifecycleFinal is snapshot_documents.lifecycle_final ("" when none).
	LifecycleFinal string
}

// DocLabels returns the authority label and final lifecycle of the document at path in the snapshot, or
// store.ErrNotFound.
func (s *Scores) DocLabels(ctx context.Context, key store.SnapshotKey, path core.RepoPath) (DocLabels, error) {
	id, err := s.readSnapshotID(ctx, key)
	if err != nil {
		return DocLabels{}, err
	}
	var auth, life sql.NullString
	var contested int
	err = s.x.row(ctx)(`SELECT authority_label, authority_contested, lifecycle_final
		FROM snapshot_documents WHERE snapshot_id = ? AND path = ?`, id, path.String()).Scan(&auth, &contested, &life)
	if errors.Is(err, sql.ErrNoRows) {
		return DocLabels{}, fmt.Errorf("doc labels of %s: %w", path, store.ErrNotFound)
	}
	if err != nil {
		return DocLabels{}, fmt.Errorf("doc labels of %s: %w", path, err)
	}
	return DocLabels{Authority: auth.String, Contested: contested != 0, LifecycleFinal: life.String}, nil
}
