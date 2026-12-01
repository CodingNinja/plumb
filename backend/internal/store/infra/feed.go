package infra

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store"
)

// cursorPrefix versions the cursor encoding "<prefix>.<epoch>.<seq>".
const cursorPrefix = "cf1"

// compactedKey is the meta key holding the highest seq compaction has dropped; a cursor before it is expired.
const compactedKey = "change_feed_compacted_through"

// feedSpec says where a kind keeps its feed metadata and how its rows are read.
type feedSpec struct {
	meta     string // the key/value meta table
	epochKey string // the key of the feed epoch in it
	since    string // the page query: seq, then the kind's columns
}

const (
	indexSince = `SELECT seq, repo_id, view_id, entity_kind, entity_id, op, content_hash, at
		FROM change_feed WHERE seq > ? ORDER BY seq LIMIT ?`
	ledgerSince = `SELECT seq, org_id, repo_id, entity_kind, entity_id, op, actor_id, at
		FROM change_feed WHERE seq > ? ORDER BY seq LIMIT ?`
)

func specFor(k Kind) (feedSpec, error) {
	switch k {
	case KindIndex:
		// meta.index_epoch is regenerated on every rebuild (APP_DESIGN §7.3.4).
		return feedSpec{meta: "meta", epochKey: "index_epoch", since: indexSince}, nil
	case KindLedger:
		return feedSpec{meta: "ledger_meta", epochKey: "feed_epoch", since: ledgerSince}, nil
	case KindCache, KindActivity:
		return feedSpec{}, ErrNoFeed
	default:
		return feedSpec{}, fmt.Errorf("%w: %d", ErrBadKind, int(k))
	}
}

// ChangeFeed is the SQLite store.ChangeFeed of one index or ledger file. Reads go through the reader pool;
// compaction goes through the lane; Wait wakes on the lane's commits.
type ChangeFeed struct {
	db    *DB
	spec  feedSpec
	epoch string
}

var _ store.ChangeFeed = (*ChangeFeed)(nil)

// NewChangeFeed returns the feed of db, which must be a writable index or ledger DB whose schema is migrated. If the
// file has no feed epoch yet, one is made from newID and stored (a fresh file is a new epoch).
func NewChangeFeed(ctx context.Context, db *DB, newID ids.Source) (*ChangeFeed, error) {
	spec, err := specFor(db.kind)
	if err != nil {
		return nil, err
	}
	if db.lane == nil {
		return nil, fmt.Errorf("%w: a change feed needs the writer lane", ErrReadOnly)
	}
	var epoch string
	err = db.Update(ctx, func(tx *Tx) error {
		q := "INSERT INTO " + spec.meta + "(key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING"
		if _, err := tx.Exec(q, spec.epochKey, newID.New().String()); err != nil {
			return err
		}
		return tx.QueryRow("SELECT value FROM "+spec.meta+" WHERE key = ?", spec.epochKey).Scan(&epoch)
	})
	if err != nil {
		return nil, fmt.Errorf("infra: change feed epoch: %w", err)
	}
	return &ChangeFeed{db: db, spec: spec, epoch: epoch}, nil
}

// Epoch returns the feed's epoch.
func (f *ChangeFeed) Epoch() string { return f.epoch }

func (f *ChangeFeed) encode(seq int64) store.Cursor {
	return store.Cursor(cursorPrefix + "." + f.epoch + "." + strconv.FormatInt(seq, 10))
}

// decode returns the seq in c. The empty cursor is reported as ok=false.
func (f *ChangeFeed) decode(c store.Cursor) (seq int64, ok bool, err error) {
	if c == "" {
		return 0, false, nil
	}
	parts := strings.Split(string(c), ".")
	if len(parts) != 3 || parts[0] != cursorPrefix || parts[1] == "" {
		return 0, false, store.ErrInvalidCursor
	}
	seq, err = strconv.ParseInt(parts[2], 10, 64)
	if err != nil || seq < 0 {
		return 0, false, store.ErrInvalidCursor
	}
	if parts[1] != f.epoch {
		return 0, false, fmt.Errorf("%w: from another epoch of the feed", store.ErrCursorExpired)
	}
	return seq, true, nil
}

// querier is what the position reads need: a *sql.Tx or a pool.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// positions returns the head (the last seq ever issued) and the highest seq compaction dropped.
func (f *ChangeFeed) positions(ctx context.Context, q querier) (head, through int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'change_feed'), 0),
		COALESCE((SELECT CAST(value AS INTEGER) FROM `+f.spec.meta+` WHERE key = ?), 0)`, compactedKey).
		Scan(&head, &through)
	if err != nil {
		return 0, 0, fmt.Errorf("infra: change feed position: %w", err)
	}
	return head, through, nil
}

// after returns the seq to read after for cursor c, or ErrCursorExpired.
func (f *ChangeFeed) after(c store.Cursor, head, through int64) (int64, error) {
	seq, ok, err := f.decode(c)
	if err != nil {
		return 0, err
	}
	if !ok {
		return through, nil
	}
	if seq > head {
		return 0, fmt.Errorf("%w: past the head of the feed", store.ErrCursorExpired)
	}
	if seq < through {
		return 0, fmt.Errorf("%w: compacted", store.ErrCursorExpired)
	}
	return seq, nil
}

// Since implements store.ChangeFeed.
func (f *ChangeFeed) Since(ctx context.Context, page store.Page) (changes []store.Change, next store.Cursor, err error) {
	p := page.Normalize()
	tx, err := f.db.readers.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, "", fmt.Errorf("infra: change feed read: %w", err)
	}
	defer func() { err = errors.Join(err, tx.Rollback()) }()
	head, through, err := f.positions(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	seq, err := f.after(p.Cursor, head, through)
	if err != nil {
		return nil, "", err
	}
	rows, err := tx.QueryContext(ctx, f.spec.since, seq, p.Limit)
	if err != nil {
		return nil, "", fmt.Errorf("infra: change feed read: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		c, err := f.scan(rows)
		if err != nil {
			return nil, "", err
		}
		changes = append(changes, c)
		seq = c.Seq
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("infra: change feed read: %w", err)
	}
	return changes, f.encode(seq), nil
}

func (f *ChangeFeed) scan(rows *sql.Rows) (store.Change, error) {
	var (
		c        store.Change
		op       string
		at       int64
		optional sql.NullString // content_hash (index) or actor_id (ledger)
		repo     sql.NullString
	)
	var err error
	if f.db.kind == KindIndex {
		err = rows.Scan(&c.Seq, &repo, &c.ViewID, &c.EntityKind, &c.EntityID, &op, &optional, &at)
		c.ContentHash = optional.String
	} else {
		err = rows.Scan(&c.Seq, &c.OrgID, &repo, &c.EntityKind, &c.EntityID, &op, &optional, &at)
		c.ActorID = optional.String
	}
	if err != nil {
		return store.Change{}, fmt.Errorf("infra: change feed row: %w", err)
	}
	c.RepoID = repo.String
	c.Op = store.ChangeOp(op)
	c.At = time.UnixMilli(at).UTC()
	return c, nil
}

// Head implements store.ChangeFeed.
func (f *ChangeFeed) Head(ctx context.Context) (store.Cursor, error) {
	head, _, err := f.positions(ctx, f.db.readers)
	if err != nil {
		return "", err
	}
	return f.encode(head), nil
}

// Wait implements store.ChangeFeed. It returns ErrClosed if the DB closes while waiting.
func (f *ChangeFeed) Wait(ctx context.Context, cursor store.Cursor) error {
	for {
		// Take the channel before reading the head, so a commit in between still wakes us.
		changed := f.db.lane.changedSince()
		head, through, err := f.positions(ctx, f.db.readers)
		if err != nil {
			return err
		}
		seq, err := f.after(cursor, head, through)
		if err != nil {
			return err
		}
		if head > seq {
			return nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		case <-f.db.lane.exited:
			return ErrClosed
		}
	}
}

// compactChunk bounds the rows one compaction unit deletes.
const compactChunk = 5000

// Compact implements store.ChangeFeed. It runs as one unit on the lane and records the highest dropped seq, so
// cursors before it expire even where rows of other repositories are kept.
func (f *ChangeFeed) Compact(ctx context.Context, olderThan time.Time, maxRows int) error {
	if maxRows <= 0 {
		maxRows = store.FeedMaxRowsPerRepo
	}
	const dropped = `SELECT seq FROM (SELECT seq FROM change_feed WHERE at < ?1
		UNION SELECT seq FROM (SELECT seq, ROW_NUMBER() OVER (PARTITION BY repo_id ORDER BY seq DESC) AS n
			FROM change_feed) WHERE n > ?2) ORDER BY seq LIMIT ?3`
	cutoff := olderThan.UTC().UnixMilli()
	// Each chunk is its own unit so one large compaction never holds the writer lane for long. Chunks take the
	// lowest qualifying seqs first, so the watermark stays correct after every chunk.
	for {
		var n int
		err := f.db.Update(ctx, func(tx *Tx) error {
			var last sql.NullInt64
			if err := tx.QueryRow("SELECT MAX(seq), COUNT(*) FROM ("+dropped+")", cutoff, maxRows, compactChunk).Scan(&last, &n); err != nil {
				return fmt.Errorf("infra: compact: %w", err)
			}
			if !last.Valid {
				return nil
			}
			if _, err := tx.Exec("DELETE FROM change_feed WHERE seq IN ("+dropped+")", cutoff, maxRows, compactChunk); err != nil {
				return fmt.Errorf("infra: compact: %w", err)
			}
			_, err := tx.Exec(`INSERT INTO `+f.spec.meta+`(key, value) VALUES (?1, ?2)
				ON CONFLICT(key) DO UPDATE SET value = CAST(MAX(CAST(value AS INTEGER), CAST(?2 AS INTEGER)) AS TEXT)`,
				compactedKey, strconv.FormatInt(last.Int64, 10))
			if err != nil {
				return fmt.Errorf("infra: compact: %w", err)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if n < compactChunk {
			return nil
		}
	}
}
