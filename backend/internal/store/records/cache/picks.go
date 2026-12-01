// Package cache implements the cache.sqlite stores that are not the spec's: the search picks of knowledge.recordPick
// (store.SearchPicks, migration 0002_search_picks, decisions/b2-33-fuzzy-search.md).
package cache

import (
	"context"
	"errors"
	"time"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Picks is the SQLite implementation of store.SearchPicks.
type Picks struct {
	db *infra.DB
}

var _ store.SearchPicks = (*Picks)(nil)

// NewPicks returns the picks store on db, an opened, migrated, writable cache database.
func NewPicks(db *infra.DB) (*Picks, error) {
	if db == nil || db.Kind() != infra.KindCache || db.Lane() == nil {
		return nil, errors.New("cache: need an open, writable cache database")
	}
	return &Picks{db: db}, nil
}

// RecordPick implements store.SearchPicks.
func (p *Picks) RecordPick(ctx context.Context, pick store.SearchPick) error {
	q := []rune(store.PickQuery(pick.Query))
	if len(q) == 0 || pick.RepoID == "" || pick.ItemID == "" {
		return errors.New("cache: a pick needs a repository, a query and an item")
	}
	at := pick.LastAt.UnixMilli()
	return p.db.Update(ctx, func(tx *infra.Tx) error {
		for n := 1; n <= len(q); n++ {
			if q[n-1] == ' ' {
				continue // "a b" and "a b " are one prefix
			}
			prefix := string(q[:n])
			if _, err := tx.Exec(`INSERT INTO search_picks(repo_id, query_prefix, item_id, kind, count, last_at)
				VALUES (?, ?, ?, ?, 1, ?) ON CONFLICT(repo_id, query_prefix, item_id)
				DO UPDATE SET count = count + 1, last_at = max(last_at, excluded.last_at), kind = excluded.kind`,
				pick.RepoID, prefix, pick.ItemID, pick.Kind, at); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM search_picks WHERE repo_id = ? AND query_prefix = ? AND item_id NOT IN (
				SELECT item_id FROM search_picks WHERE repo_id = ? AND query_prefix = ? ORDER BY last_at DESC, item_id LIMIT ?)`,
				pick.RepoID, prefix, pick.RepoID, prefix, store.PicksPerQuery); err != nil {
				return err
			}
		}
		return nil
	})
}

// Picks implements store.SearchPicks.
func (p *Picks) Picks(ctx context.Context, repoID, query string) ([]store.SearchPick, error) {
	q := store.PickQuery(query)
	if q == "" {
		return nil, nil
	}
	rows, err := p.db.Readers().QueryContext(ctx, `SELECT item_id, kind, count, last_at FROM search_picks
		WHERE repo_id = ? AND query_prefix = ? ORDER BY last_at DESC, item_id LIMIT ?`, repoID, q, store.PicksPerQuery)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.SearchPick
	for rows.Next() {
		s := store.SearchPick{RepoID: repoID, Query: q}
		var at int64
		if err := rows.Scan(&s.ItemID, &s.Kind, &s.Count, &at); err != nil {
			return nil, err
		}
		s.LastAt = time.UnixMilli(at).UTC()
		out = append(out, s)
	}
	return out, rows.Err()
}
