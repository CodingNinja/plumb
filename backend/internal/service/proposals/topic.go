package proposals

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/live"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// topicContribution serves topic proposals: the snapshot is how many proposals wait in each repository, and every
// change of a proposal (it arrives, is accepted, rejected, deferred, applied or undone) is one proposals.changed
// event with its status and the new waiting count, so every window updates without reloading. An event is whole
// state (status and count), so a replay is safe.
func topicContribution() kit.Contribution {
	return kit.Topic{Pack: kit.CorePack, Version: version, Topic: gen.TopicProposals, Source: proposalsTopic}
}

func proposalsTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		p, ok := req.Params.(*gen.ProposalsTopicParams)
		if !ok {
			return nil, fmt.Errorf("%w: params of topic proposals", gen.ErrInvalidParams)
		}
		f, ok := kit.As[filer](rt)
		if !ok || f.Files() == nil || f.Files().Ledger() == nil {
			return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.not_built",
				"This Plumb cannot keep proposals yet: its ledger is not open. Restart Plumb.", true, nil)
		}
		db := f.Files().Ledger()
		// The feed shares the ledger's stored epoch with the daemon's own feed, so cursors agree.
		feed, err := infra.NewChangeFeed(ctx, db, ids.NewV7(rt.Clock(), rand.Reader))
		if err != nil {
			return nil, err
		}
		l := ledgerDB{db}
		return (&live.FeedTopic{
			Feed: func(context.Context, *session.TopicRequest) (store.ChangeFeed, error) { return feed, nil },
			Key:  func(gen.TopicParams) (live.Filter, error) { return live.Filter{RepoID: p.RepoID}, nil },
			Snapshot: func(ctx context.Context, _ *session.TopicRequest) (gen.TopicSnapshot, error) {
				return l.pendingSnapshot(ctx, p.RepoID)
			},
			Map: func(ctx context.Context, c *store.Change) (live.Event, bool, error) {
				if c.EntityKind != EntityProposal {
					return live.Event{}, false, nil
				}
				r, err := l.get(ctx, c.RepoID, c.EntityID)
				if errors.Is(err, errNotFound) || errors.Is(err, store.ErrNotFound) {
					return live.Event{}, false, nil
				}
				if err != nil {
					return live.Event{}, false, err
				}
				n, err := l.pendingCount(ctx, c.RepoID)
				if err != nil {
					return live.Event{}, false, err
				}
				return live.Event{Kind: gen.EventKindProposalsChangedV1, Data: &gen.ProposalsChanged{
					RepoID: c.RepoID, ProposalID: c.EntityID, Status: r.Status, PendingCount: n,
				}}, true, nil
			},
		}).Source().Subscribe(ctx, req)
	})
}

// pendingCount is how many proposals of the repository wait for a person.
func (l ledgerDB) pendingCount(ctx context.Context, repoID string) (int64, error) {
	var n int64
	err := l.db.Readers().QueryRowContext(ctx, `SELECT COUNT(*) FROM proposals WHERE repo_id = ? AND status = 'pending'`, repoID).Scan(&n)
	return n, err
}

// pendingSnapshot is the pending count per repository; the asked repository always has a row, even at 0.
func (l ledgerDB) pendingSnapshot(ctx context.Context, repoID string) (*gen.ProposalsSnapshot, error) {
	q, args := `SELECT repo_id, COUNT(*) FROM proposals WHERE status = 'pending'`, []any{}
	if repoID != "" {
		q, args = q+` AND repo_id = ?`, append(args, repoID)
	}
	rows, err := l.db.Readers().QueryContext(ctx, q+` GROUP BY repo_id ORDER BY repo_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	snap := &gen.ProposalsSnapshot{Repositories: []gen.ProposalsPending{}}
	for rows.Next() {
		var p gen.ProposalsPending
		if err := rows.Scan(&p.RepoID, &p.PendingCount); err != nil {
			return nil, err
		}
		snap.Repositories = append(snap.Repositories, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if repoID != "" && len(snap.Repositories) == 0 {
		snap.Repositories = append(snap.Repositories, gen.ProposalsPending{RepoID: repoID})
	}
	return snap, nil
}
