package index

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"plumb.app/backend/internal/store/infra"
)

// WatchHistory reads what the decision watches need to tell text added after a decision from text that was already
// there (decisions/dg-02-after-decision.md): decision dates and the commits that changed one path. Every read is
// an indexed query; nothing walks the history.
type WatchHistory struct {
	db   *infra.DB
	repo string
}

// NewWatchHistory returns the reader of one repository's index database.
func NewWatchHistory(db *infra.DB, repoID string) (*WatchHistory, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &WatchHistory{db: db, repo: repoID}, nil
}

// PathChange is one commit's change to a path. Blob is empty for a deletion, OldBlob for an addition.
type PathChange struct {
	Commit        string
	At            time.Time
	Status        string
	Blob, OldBlob string
}

// DecisionDates returns, per decision key, when the decision was made: the earliest over its rows of decided_time,
// else the committer time of decided_commit_oid, else the committer time of the commit that added its document.
// Keys with no known date are absent.
func (w *WatchHistory) DecisionDates(ctx context.Context, keys []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	for len(keys) > 0 {
		n := min(len(keys), 400)
		part := keys[:n]
		keys = keys[n:]
		args := []any{w.repo}
		for _, k := range part {
			args = append(args, k)
		}
		rows, err := w.db.Readers().QueryContext(ctx, `SELECT d.key, min(coalesce(d.decided_time,
			(SELECT c.committer_time * 1000 FROM commits c WHERE c.repo_id = d.repo_id AND c.oid = d.decided_commit_oid),
			(SELECT c.committer_time * 1000 FROM documents o JOIN commits c ON c.id = o.origin_commit_id WHERE o.id = d.source_doc_id)))
			FROM decisions d WHERE d.repo_id = ? AND d.key IN (?`+strings.Repeat(",?", n-1)+`) GROUP BY d.key`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var key string
			var ms sql.NullInt64
			if err := rows.Scan(&key, &ms); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if ms.Valid {
				out[key] = time.UnixMilli(ms.Int64).UTC()
			}
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// OldestCommit returns the committer time of the oldest commit the index holds; ok is false when it holds none.
func (w *WatchHistory) OldestCommit(ctx context.Context) (time.Time, bool, error) {
	var s sql.NullInt64
	if err := w.db.Readers().QueryRowContext(ctx, `SELECT min(committer_time) FROM commits WHERE repo_id = ?`, w.repo).Scan(&s); err != nil {
		return time.Time{}, false, err
	}
	if !s.Valid {
		return time.Time{}, false, nil
	}
	return time.Unix(s.Int64, 0).UTC(), true, nil
}

// HasRefs reports whether the index holds the repository's refs: they are written once the history walk finished.
func (w *WatchHistory) HasRefs(ctx context.Context) (bool, error) {
	var n int
	err := w.db.Readers().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM refs WHERE repo_id = ?)`, w.repo).Scan(&n)
	return n == 1, err
}

// PathChanges returns the changes to path committed after t, oldest first (committer time, then oid), at most limit,
// and the newest change at or before t (ok false when there is none).
func (w *WatchHistory) PathChanges(ctx context.Context, path string, t time.Time, limit int) (after []PathChange, before PathChange, ok bool, err error) {
	const cols = `SELECT c.oid, c.committer_time, f.status, coalesce(f.blob_oid, ''), coalesce(f.old_blob_oid, '')
		FROM commit_files f JOIN commits c ON c.id = f.commit_id WHERE f.path = ? AND c.repo_id = ? `
	sec := t.Unix()
	rows, err := w.db.Readers().QueryContext(ctx, cols+`AND c.committer_time > ? ORDER BY c.committer_time, c.oid LIMIT ?`,
		path, w.repo, sec, limit)
	if err != nil {
		return nil, before, false, err
	}
	for rows.Next() {
		var p PathChange
		var at int64
		if err := rows.Scan(&p.Commit, &at, &p.Status, &p.Blob, &p.OldBlob); err != nil {
			_ = rows.Close()
			return nil, before, false, err
		}
		p.At = time.Unix(at, 0).UTC()
		after = append(after, p)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, before, false, err
	}
	var at int64
	err = w.db.Readers().QueryRowContext(ctx, cols+`AND c.committer_time <= ? ORDER BY c.committer_time DESC, c.oid DESC LIMIT 1`,
		path, w.repo, sec).Scan(&before.Commit, &at, &before.Status, &before.Blob, &before.OldBlob)
	if errors.Is(err, sql.ErrNoRows) {
		return after, before, false, nil
	}
	if err != nil {
		return nil, before, false, err
	}
	before.At = time.Unix(at, 0).UTC()
	return after, before, true, nil
}
