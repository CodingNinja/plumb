package findings

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// settledTopic serves topic findings.settled: one findings.settled.v1 event per snapshot whose checks finished and
// published their findings together (decisions/b2-46-settled.md). The daemon emits them already coalesced per
// repository, so this only forwards. The snapshot lists the snapshots being checked now. A client that shows a
// repository applies an event as one change; it never has to follow findings row by row.
func settledTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		p, ok := req.Params.(*gen.FindingsSettledTopicParams)
		if !ok {
			return nil, gen.ErrInvalidParams
		}
		var repos []kit.Repo
		if p.RepoID != "" {
			r, err := rt.Repo(ctx, p.RepoID)
			if err != nil {
				return nil, err
			}
			repos = []kit.Repo{r}
		} else {
			page := store.Page{}.Normalize()
			for {
				rs, next, err := rt.Repos(ctx, page)
				if err != nil {
					return nil, err
				}
				repos = append(repos, rs...)
				if next == "" {
					break
				}
				page.Cursor = next
			}
		}
		// Listen before the snapshot is taken, so no event between the two is missed.
		listeners := make([]kit.Listener, 0, len(repos))
		for _, r := range repos {
			listeners = append(listeners, rt.Events().Listen(gen.TopicFindingsSettled, r.ID().String()))
		}
		snap := &gen.FindingsSettledSnapshot{Settling: []gen.FindingsSettling{}}
		for _, r := range repos {
			for _, view := range r.Status().Settling {
				snap.Settling = append(snap.Settling, gen.FindingsSettling{RepoID: r.ID().String(), Snapshot: view})
			}
		}
		return &session.TopicStream{
			Snapshot: snap, Cursor: "e0",
			Release: func() {
				for _, l := range listeners {
					l.Close()
				}
			},
			Run: func(ctx context.Context, sink *session.Sink) { forward(ctx, sink, listeners) },
		}, nil
	})
}

// forward sends every event of the listeners until ctx ends; a listener that lost events resets the subscription.
func forward(ctx context.Context, sink *session.Sink, listeners []kit.Listener) {
	type item struct {
		ev   kit.Event
		lost bool
	}
	out := make(chan item)
	var wg sync.WaitGroup
	for _, l := range listeners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case ev, ok := <-l.C():
					if !ok {
						if l.Lost() {
							select {
							case out <- item{lost: true}:
							case <-ctx.Done():
							}
						}
						return
					}
					select {
					case out <- item{ev: ev}:
					case <-ctx.Done():
						return
					}
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	defer wg.Wait()
	n := 0
	for {
		select {
		case it := <-out:
			if it.lost {
				sink.Reset(ctx, gen.SubResetReasonOverflow)
				return
			}
			if it.ev.Data == nil {
				continue
			}
			n++
			if !sink.Emit(ctx, it.ev.Kind, "e"+strconv.Itoa(n), it.ev.Data) {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// settling reports whether the checks of the snapshot Today shows (each repository's default) are running now.
func settling(ctx context.Context, repos []kit.Repo) (bool, error) {
	for _, r := range repos {
		views := r.Status().Settling
		if len(views) == 0 {
			continue
		}
		snap, err := defaultSnapshot(ctx, r)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			return false, err
		}
		if slices.Contains(views, snap.Key.ViewID()) {
			return true, nil
		}
	}
	return false, nil
}
