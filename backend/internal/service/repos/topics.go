package repos

import (
	"context"
	"log/slog"
	"reflect"
	"strconv"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// snapshotRepos is how many rows the repos topic's snapshot holds: the first page of repos.list.
const snapshotRepos = 50

// signal wakes a topic's run loop: a runtime event, a change of the index feed, or the loss of a source.
type signal struct {
	ev   kit.Event
	feed bool
	lost bool
}

// sources are what drives one subscription: runtime event listeners and, optionally, a change feed.
type sources struct {
	listeners []kit.Listener
	feed      store.ChangeFeed
	from      store.Cursor // the feed's head when the subscription started
}

func (s *sources) release() {
	for _, l := range s.listeners {
		l.Close()
	}
}

// merge forwards every source into one channel until ctx ends.
func (s *sources) merge(ctx context.Context) <-chan signal {
	out := make(chan signal)
	send := func(sig signal) bool {
		select {
		case out <- sig:
			return true
		case <-ctx.Done():
			return false
		}
	}
	for _, l := range s.listeners {
		go func() {
			for {
				select {
				case ev, ok := <-l.C():
					if !ok {
						if l.Lost() {
							send(signal{lost: true})
						}
						return
					}
					if !send(signal{ev: ev}) {
						return
					}
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	if s.feed != nil {
		go func() {
			cur := s.from
			for {
				if err := s.feed.Wait(ctx, cur); err != nil {
					if ctx.Err() == nil {
						send(signal{lost: true})
					}
					return
				}
				_, next, err := s.feed.Since(ctx, store.Page{Cursor: cur, Limit: store.MaxLimit})
				if err != nil {
					if ctx.Err() == nil {
						send(signal{lost: true})
					}
					return
				}
				cur = next
				if !send(signal{feed: true}) {
					return
				}
			}
		}()
	}
	return out
}

// handler turns a signal into the event to send; ok false sends nothing.
type handler func(ctx context.Context, sig *signal) (kind gen.EventKind, data gen.EventData, ok bool, err error)

// stream is the TopicStream of a snapshot whose deltas handle makes from src's signals. The cursor is a counter:
// these topics keep no history, so a resubscribe always gets the current snapshot.
func stream(log *slog.Logger, snap gen.TopicSnapshot, src *sources, handle handler) *session.TopicStream {
	return &session.TopicStream{
		Snapshot: snap, Cursor: "e0", Release: src.release,
		Run: func(ctx context.Context, sink *session.Sink) {
			n := 0
			signals := src.merge(ctx)
			for {
				var sig signal
				select {
				case sig = <-signals:
				case <-ctx.Done():
					return
				}
				if sig.lost {
					sink.Reset(ctx, gen.SubResetReasonOverflow)
					return
				}
				kind, data, ok, err := handle(ctx, &sig)
				if err != nil {
					if ctx.Err() == nil {
						log.WarnContext(ctx, "repos: topic invalidated", slog.String("sub", sink.Sub()), slog.Any("error", err))
						sink.Reset(ctx, gen.SubResetReasonInvalidated)
					}
					return
				}
				if !ok {
					continue
				}
				n++
				if !sink.Emit(ctx, kind, "e"+strconv.Itoa(n), data) {
					return
				}
			}
		},
	}
}

// listenAll listens to topic for each repository id.
func listenAll(rt kit.Runtime, topic gen.Topic, ids []string) []kit.Listener {
	ls := make([]kit.Listener, 0, len(ids))
	for _, id := range ids {
		ls = append(ls, rt.Events().Listen(topic, id))
	}
	return ls
}

func ids(rs []kit.Repo) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.ID().String()
	}
	return out
}

// reposTopic: rows of repositories. The snapshot is the first page of repos.list; a row is sent whole whenever
// the runtime reports a change of that repository (index progress, idle, watching paused or resumed).
func reposTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, _ *session.TopicRequest) (*session.TopicStream, error) {
		all, err := allRepos(ctx, rt)
		if err != nil {
			return nil, kit.MapError(ctx, rt.Logger(), err)
		}
		src := &sources{listeners: append(listenAll(rt, gen.TopicRepos, ids(all)), listenAll(rt, gen.TopicIndexProgress, ids(all))...)}
		res, err := firstPage(ctx, rt)
		if err != nil {
			src.release()
			return nil, kit.MapError(ctx, rt.Logger(), err)
		}
		return stream(rt.Logger(), res, src, func(ctx context.Context, sig *signal) (gen.EventKind, gen.EventData, bool, error) {
			r, err := rt.Repo(ctx, sig.ev.Key)
			if err != nil {
				return "", nil, false, nil // gone or never registered: no row to send
			}
			row, _, err := rowOf(ctx, r, counters(rt))
			if err != nil {
				return "", nil, false, err
			}
			return gen.EventKindRepoUpdatedV1, &row, true, nil
		}), nil
	})
}

func firstPage(ctx context.Context, rt kit.Runtime) (*gen.ReposListResult, error) {
	rs, next, err := rt.Repos(ctx, store.Page{Limit: snapshotRepos})
	if err != nil {
		return nil, err
	}
	res, err := listResult(ctx, rs, counters(rt))
	if err != nil {
		return nil, err
	}
	res.NextCursor = kit.EncodeCursor(gen.MethodReposList, next)
	return res, nil
}

// summaryTopic: the repos.summary of a scope, sent whole whenever it changes. It wakes on the runtime's events for
// the repository and on its index change feed; a wake that changes nothing sends nothing.
func summaryTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		p, ok := req.Params.(*gen.ReposSummaryTopicParams)
		if !ok {
			return nil, kit.MapError(ctx, rt.Logger(), gen.ErrInvalidParams)
		}
		r, err := rt.Repo(ctx, p.Scope.RepoID)
		if err != nil {
			return nil, kit.MapError(ctx, rt.Logger(), err)
		}
		id := r.ID().String()
		src := &sources{listeners: append(listenAll(rt, gen.TopicRepos, []string{id}), listenAll(rt, gen.TopicIndexProgress, []string{id})...)}
		fail := func(err error) (*session.TopicStream, error) {
			src.release()
			return nil, kit.MapError(ctx, rt.Logger(), err)
		}
		src.feed = r.Readers().Feed
		if src.from, err = src.feed.Head(ctx); err != nil {
			return fail(err)
		}
		last, err := summarize(ctx, r, p.Scope, counters(rt))
		if err != nil {
			return fail(err)
		}
		return stream(rt.Logger(), last, src, func(ctx context.Context, _ *signal) (gen.EventKind, gen.EventData, bool, error) {
			s, err := summarize(ctx, r, p.Scope, counters(rt))
			if err != nil {
				return "", nil, false, err
			}
			if reflect.DeepEqual(s, last) {
				return "", nil, false, nil
			}
			last = s
			return gen.EventKindRepoSummaryUpdatedV1, s, true, nil
		}), nil
	})
}

// progressTopic: index runs. The snapshot lists the repositories indexing now; the deltas are the runtime's own
// index.progress and index.idle events.
func progressTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		p, ok := req.Params.(*gen.IndexProgressTopicParams)
		if !ok {
			return nil, kit.MapError(ctx, rt.Logger(), gen.ErrInvalidParams)
		}
		var rs []kit.Repo
		var err error
		if p.RepoID != "" {
			var r kit.Repo
			if r, err = rt.Repo(ctx, p.RepoID); err == nil {
				rs = []kit.Repo{r}
			}
		} else {
			rs, err = allRepos(ctx, rt)
		}
		if err != nil {
			return nil, kit.MapError(ctx, rt.Logger(), err)
		}
		src := &sources{listeners: listenAll(rt, gen.TopicIndexProgress, ids(rs))}
		snap := &gen.IndexProgressSnapshot{Running: []gen.IndexProgress{}}
		for _, r := range rs {
			if st := r.Status(); st.State == kit.StateIndexing {
				phase := gen.IndexPhase(st.Phase)
				if !phase.Known() {
					phase = gen.IndexPhaseIdentify
				}
				snap.Running = append(snap.Running, gen.IndexProgress{RepoID: r.ID().String(), Phase: phase, Done: st.Done, Total: st.Total})
			}
		}
		return stream(rt.Logger(), snap, src, func(_ context.Context, sig *signal) (gen.EventKind, gen.EventData, bool, error) {
			return sig.ev.Kind, sig.ev.Data, sig.ev.Data != nil, nil
		}), nil
	})
}
