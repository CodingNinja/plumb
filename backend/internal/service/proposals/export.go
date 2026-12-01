package proposals

import (
	"context"
	"encoding/json/v2"

	"plumb.app/backend/internal/service/kit"
)

// PendingItem is one proposal waiting for a person, as Today shows it.
type PendingItem struct {
	ID         string
	Title      string
	TargetDoc  string
	TargetPath string
	CreatedAt  int64 // Unix milliseconds
}

// PendingItems lists the proposals of a repository that wait for a person, newest first (at most 200). A runtime
// with no open ledger has none.
func PendingItems(ctx context.Context, rt kit.Runtime, repoID string) ([]PendingItem, error) {
	f, ok := kit.As[filer](rt)
	if !ok || f.Files() == nil || f.Files().Ledger() == nil {
		return nil, nil
	}
	l := ledgerDB{f.Files().Ledger()}
	rows, err := l.db.Readers().QueryContext(ctx, `SELECT id, COALESCE(target_doc_id, ''), COALESCE(target_path, ''), payload, created_at
		FROM proposals WHERE repo_id = ? AND status = 'pending' AND undone_at IS NULL ORDER BY created_at DESC, id DESC LIMIT 200`, repoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingItem
	for rows.Next() {
		var it PendingItem
		var raw string
		if err := rows.Scan(&it.ID, &it.TargetDoc, &it.TargetPath, &raw, &it.CreatedAt); err != nil {
			return nil, err
		}
		var p payload
		if err := json.Unmarshal([]byte(raw), &p); err == nil {
			it.Title = p.Title
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
