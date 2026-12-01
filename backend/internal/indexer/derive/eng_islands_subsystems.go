package derive

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"plumb.app/backend/internal/engines/subsystems"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

// subsystemFeed is what the islands, topics and families adapters read of the subsystems (m5-31,
// decisions/m5-31-subsystem-feed.md): the subsystems with their coverage and the member documents of each. The
// remainder subsystem "other" is not a system and is left out. It is empty when the Env has no index database
// (M4 tests) or the snapshot has no subsystems.
type subsystemFeed struct {
	// Subsystems are sorted by key.
	Subsystems []feedSubsystem
	// Members are the (subsystem, document) pairs, sorted by subsystem then document.
	Members []feedMember
}

type feedSubsystem struct {
	Key        string
	Documented bool
}

type feedMember struct {
	Subsystem, Doc string
	Weight         float64
}

// readSubsystemFeed reads the stored subsystems and their document members, one page per subsystem.
func readSubsystemFeed(ctx context.Context, env *Env) (subsystemFeed, error) {
	var feed subsystemFeed
	if env.IndexDB == nil {
		return feed, nil
	}
	r, err := recindex.NewSubsystems(env.IndexDB, env.RepoID.String())
	if err != nil {
		return feed, fmt.Errorf("subsystem feed: store: %w", err)
	}
	recs, err := pageAll(func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return r.Subsystems(ctx, env.Key, p)
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return feed, nil
	case err != nil:
		return feed, fmt.Errorf("subsystem feed: subsystems: %w", err)
	}
	for i := range recs {
		s := &recs[i]
		if s.Key == subsystems.OtherKey || s.Status == store.SubsystemRemoved {
			continue
		}
		feed.Subsystems = append(feed.Subsystems, feedSubsystem{Key: s.Key, Documented: s.Coverage == store.CoverageDocumented})
		owner := store.OwnerRef{Kind: store.OwnerSubsystem, Key: s.Key}
		ms, err := pageAll(func(p store.Page) ([]store.MemberRecord, store.Cursor, error) {
			return r.Members(ctx, env.Key, owner, p)
		})
		if err != nil {
			return feed, fmt.Errorf("subsystem feed: members of %s: %w", s.Key, err)
		}
		for j := range ms {
			if ms[j].MemberKind == store.MemberDoc {
				feed.Members = append(feed.Members, feedMember{Subsystem: s.Key, Doc: ms[j].MemberID, Weight: ms[j].Weight})
			}
		}
	}
	slices.SortFunc(feed.Subsystems, func(a, b feedSubsystem) int { return cmp.Compare(a.Key, b.Key) })
	slices.SortFunc(feed.Members, func(a, b feedMember) int {
		return cmp.Or(cmp.Compare(a.Subsystem, b.Subsystem), cmp.Compare(a.Doc, b.Doc))
	})
	return feed, nil
}

// primary maps each member document to the one subsystem it belongs to most: the highest weight, ties to the
// smaller key. A document in several subsystems would otherwise join their clusters and families into one.
func (f *subsystemFeed) primary() map[string]string {
	best := map[string]feedMember{}
	for _, m := range f.Members {
		if b, ok := best[m.Doc]; !ok || m.Weight > b.Weight || (m.Weight == b.Weight && m.Subsystem < b.Subsystem) {
			best[m.Doc] = m
		}
	}
	out := make(map[string]string, len(best))
	for d, m := range best {
		out[d] = m.Subsystem
	}
	return out
}
