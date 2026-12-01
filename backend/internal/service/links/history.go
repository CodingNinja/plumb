package links

import (
	"context"
	"errors"
	svchistory "plumb.app/backend/internal/service/history"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

func historyOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsHistoryParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	uid, err := parseDoc(p.DocUID)
	if err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	if at, err := locate(ctx, r, &snap, uid); err != nil {
		return nil, err
	} else {
		uid = at.Doc // a provisional uid the first scan replaced reads the real document's history
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	revs, next, err := r.Readers().Documents.Revisions(ctx, uid, page)
	if err != nil {
		return nil, err
	}
	res := &gen.HistoryResult{Commits: make([]gen.HistoryCommit, 0, len(revs)), NextCursor: call.Next(next)}
	for i := range revs {
		rev := &revs[i]
		hc := gen.HistoryCommit{
			Commit: rev.Commit.String(), Short: short(rev.Commit.String()), At: rev.CommitTime.UTC(),
			Change: commitChange(rev.Change), FromPath: rev.OldPath.String(),
			LinesAdded: count(rev.LinesAdded), LinesRemoved: count(rev.LinesDeleted),
			Actor: gen.ActorInfo{Kind: gen.ActorKindHuman, Name: "unknown"},
		}
		sc, err := r.Index().Commit(ctx, rev.Commit)
		switch {
		case err == nil:
			fillCommit(&hc, &sc.Commit)
		case !errors.Is(err, store.ErrNotFound):
			return nil, err
		}
		res.Commits = append(res.Commits, hc)
	}
	if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	res.Meta.History = svchistory.MetaOf(ctx, r)
	return res, nil
}

// fillCommit sets the subject, time and author of hc from the commit; the agent kind is the commit's L1 attribution.
func fillCommit(hc *gen.HistoryCommit, c *repo.Commit) {
	hc.Summary = c.Subject
	if !c.CommittedAt.IsZero() {
		hc.At = c.CommittedAt.UTC()
	}
	name := c.AuthorName
	if name == "" {
		name = c.AuthorEmail
	}
	if name == "" {
		name = "unknown"
	}
	hc.Actor = gen.ActorInfo{Kind: gen.ActorKindHuman, Name: name}
	if c.AgentKind != "" {
		hc.Actor.Kind, hc.Agent = gen.ActorKindAgent, c.AgentKind
	}
}

func count(n *int) int64 {
	if n == nil {
		return 0
	}
	return int64(*n)
}

// commitChange maps a revision's change to the protocol's: a restored document is shown as added again.
func commitChange(c store.RevisionChange) gen.CommitChange {
	switch c {
	case store.RevisionAdded, store.RevisionRestored:
		return gen.CommitChangeAdded
	case store.RevisionRenamed:
		return gen.CommitChangeRenamed
	case store.RevisionDeleted:
		return gen.CommitChangeDeleted
	default:
		return gen.CommitChangeModified
	}
}
