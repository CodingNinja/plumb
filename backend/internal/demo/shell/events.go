package shell

import (
	"context"
	"maps"
	"slices"
	"time"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// flushDelay is how long after a write its events go out. A write's events leave the area after its result is on
// the wire, never in a race with it: a client sees the answer to what it asked, then what changed. (Timer steps
// publish at once.)
const flushDelay = time.Millisecond

type outEvent struct {
	topic gen.Topic
	key   string
	kind  gen.EventKind
	data  gen.EventData
}

// emit queues one event for the bus (the caller holds a.mu) and makes sure it is flushed.
func (a *Area) emit(topic gen.Topic, key string, kind gen.EventKind, data gen.EventData) {
	a.outbox = append(a.outbox, outEvent{topic, key, kind, data})
	if !a.inStep && !a.flushPending {
		a.flushPending = true
		time.AfterFunc(flushDelay, func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.flushPending = false
			a.flushLocked()
		})
	}
}

// flushLocked publishes the queued events in order.
func (a *Area) flushLocked() {
	out := a.outbox
	a.outbox = nil
	for _, e := range out {
		a.h.Bus().Publish(e.topic, e.key, e.kind, e.data)
	}
}

// pub emits once under the repository key and once under "" (the all-repositories subscription).
func (a *Area) pub(topic gen.Topic, repoID string, kind gen.EventKind, data gen.EventData) {
	if repoID != "" {
		a.emit(topic, repoID, kind, data)
	}
	a.emit(topic, "", kind, data)
}

func (a *Area) registerTopics(r *host.Registry) {
	bus := a.h.Bus()
	r.Topic(gen.TopicRepos, bus.Source(gen.TopicRepos, host.BusTopic{
		Key: func(*session.TopicRequest) (string, error) { return "", nil },
		Snapshot: func(context.Context, *session.TopicRequest) (gen.TopicSnapshot, error) {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.reposSnapshot(), nil
		},
	}))
	r.Topic(gen.TopicReposSummary, bus.Source(gen.TopicReposSummary, host.BusTopic{
		Key: func(req *session.TopicRequest) (string, error) {
			p, _ := req.Params.(*gen.ReposSummaryTopicParams)
			return p.Scope.RepoID, nil
		},
		Snapshot: func(_ context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error) {
			p, _ := req.Params.(*gen.ReposSummaryTopicParams)
			a.mu.Lock()
			defer a.mu.Unlock()
			if p.Scope.RepoID != "" {
				if _, err := a.repo(p.Scope.RepoID); err != nil {
					return nil, err
				}
			}
			return a.summary(p.Scope), nil
		},
	}))
	r.Topic(gen.TopicIndexProgress, bus.Source(gen.TopicIndexProgress, host.BusTopic{
		Key: func(req *session.TopicRequest) (string, error) {
			p, _ := req.Params.(*gen.IndexProgressTopicParams)
			return p.RepoID, nil
		},
		Snapshot: func(_ context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error) {
			p, _ := req.Params.(*gen.IndexProgressTopicParams)
			a.mu.Lock()
			defer a.mu.Unlock()
			if p.RepoID != "" {
				if _, err := a.repo(p.RepoID); err != nil {
					return nil, err
				}
			}
			return a.progressSnapshot(p.RepoID), nil
		},
	}))
	r.Topic(gen.TopicToday, bus.Source(gen.TopicToday, host.BusTopic{
		Key: func(req *session.TopicRequest) (string, error) {
			p, _ := req.Params.(*gen.TodayTopicParams)
			return p.RepoID, nil
		},
		Snapshot: func(_ context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error) {
			p, _ := req.Params.(*gen.TodayTopicParams)
			a.mu.Lock()
			defer a.mu.Unlock()
			if p.RepoID != "" {
				if _, err := a.repo(p.RepoID); err != nil {
					return nil, err
				}
			}
			return a.todaySummary(p.RepoID), nil
		},
	}))
	// findings.settled: the demo's checks never run, so nothing is ever settling and no event follows the snapshot.
	r.Topic(gen.TopicFindingsSettled, bus.Source(gen.TopicFindingsSettled, host.BusTopic{
		Key: func(req *session.TopicRequest) (string, error) {
			p, _ := req.Params.(*gen.FindingsSettledTopicParams)
			return p.RepoID, nil
		},
		Snapshot: func(_ context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error) {
			p, _ := req.Params.(*gen.FindingsSettledTopicParams)
			a.mu.Lock()
			defer a.mu.Unlock()
			if p.RepoID != "" {
				if _, err := a.repo(p.RepoID); err != nil {
					return nil, err
				}
			}
			return &gen.FindingsSettledSnapshot{Settling: []gen.FindingsSettling{}}, nil
		},
	}))
	r.Topic(gen.TopicAgentsActivity, bus.Source(gen.TopicAgentsActivity, host.BusTopic{
		Key: func(req *session.TopicRequest) (string, error) {
			p, _ := req.Params.(*gen.AgentsActivityTopicParams)
			return p.RepoID, nil
		},
		Snapshot: func(_ context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error) {
			p, _ := req.Params.(*gen.AgentsActivityTopicParams)
			a.mu.Lock()
			defer a.mu.Unlock()
			if p.RepoID != "" {
				if _, err := a.repo(p.RepoID); err != nil {
					return nil, err
				}
			}
			return a.activitySnapshot(p.RepoID), nil
		},
	}))
	r.Topic(gen.TopicNotifications, bus.Source(gen.TopicNotifications, host.BusTopic{
		Key: func(*session.TopicRequest) (string, error) { return "", nil },
		Snapshot: func(context.Context, *session.TopicRequest) (gen.TopicSnapshot, error) {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.notificationsSnapshot(), nil
		},
	}))
}

func (a *Area) activitySnapshot(repoID string) *gen.AgentsActivitySnapshot {
	snap := &gen.AgentsActivitySnapshot{Live: []gen.AgentSession{}}
	for _, id := range slices.Sorted(maps.Keys(a.st.live)) {
		if s := a.st.live[id]; s.Live && (repoID == "" || s.RepoID == repoID) {
			snap.Live = append(snap.Live, *s)
		}
	}
	return snap
}

func (a *Area) progressSnapshot(repoID string) *gen.IndexProgressSnapshot {
	snap := &gen.IndexProgressSnapshot{Running: []gen.IndexProgress{}}
	for _, id := range slices.Sorted(maps.Keys(a.st.runs)) {
		if run := a.st.runs[id]; repoID == "" || id == repoID {
			snap.Running = append(snap.Running, run.progress(id))
		}
	}
	return snap
}

// emitRemoved sends today.item.removed.v1 for each item; it returns the repositories involved.
func (a *Area) emitRemoved(recs []*itemRec, reason gen.TodayRemovalReason) []string {
	repos := map[string]bool{}
	for _, it := range recs {
		a.pub(gen.TopicToday, it.RepoID, gen.EventKindTodayItemRemovedV1, &gen.TodayItemRemoved{ItemID: it.ID, Reason: reason})
		repos[it.RepoID] = true
	}
	return slices.Sorted(maps.Keys(repos))
}

// emitAdded sends today.item.added.v1 for each item; it returns the repositories involved.
func (a *Area) emitAdded(recs []*itemRec) []string {
	repos := map[string]bool{}
	for _, it := range recs {
		item := a.todayItem(it, a.aiOn(it.RepoID))
		a.pub(gen.TopicToday, it.RepoID, gen.EventKindTodayItemAddedV1, &item)
		repos[it.RepoID] = true
	}
	return slices.Sorted(maps.Keys(repos))
}

// publishRemoved says the items left Today (the events first, then the changed counts).
func (a *Area) publishRemoved(recs []*itemRec, reason gen.TodayRemovalReason) {
	a.publishStats(a.emitRemoved(recs, reason)...)
}

// publishAdded says the items are in Today (again).
func (a *Area) publishAdded(recs []*itemRec) {
	a.publishStats(a.emitAdded(recs)...)
}

// publishUpdated says the items changed in place (a finding went back to Suspected).
func (a *Area) publishUpdated(recs []*itemRec) {
	for _, it := range recs {
		item := a.todayItem(it, a.aiOn(it.RepoID))
		a.pub(gen.TopicToday, it.RepoID, gen.EventKindTodayItemUpdatedV1, &item)
	}
}

// publishCounts publishes the counts of the repositories a set of finding changes touched.
func (a *Area) publishCounts(changes []change) {
	repos := map[string]bool{}
	for _, c := range changes {
		repos[a.w.Findings[a.findings[c.id]].RepoID] = true
	}
	a.publishStats(slices.Sorted(maps.Keys(repos))...)
}

// publishStats publishes today.summary.updated.v1, repo.summary.updated.v1 and repo.updated.v1 for each repo.
func (a *Area) publishStats(repoIDs ...string) {
	for _, id := range repoIDs {
		sum := a.todaySummary(id)
		a.pub(gen.TopicToday, id, gen.EventKindTodaySummaryUpdatedV1, sum)
		a.publishRepos(id)
	}
}

// publishRepos publishes the repo row and the sidebar summary of each repo.
func (a *Area) publishRepos(repoIDs ...string) {
	for _, id := range repoIDs {
		i, ok := a.byRepo[id]
		if !ok {
			continue
		}
		scope := gen.Scope{RepoID: id, Kind: gen.ScopeKindDefault, Name: a.w.Repos[i].DefaultBranch}
		a.emit(gen.TopicReposSummary, id, gen.EventKindRepoSummaryUpdatedV1, a.summary(scope))
		row := a.repoRow(&a.w.Repos[i])
		a.emit(gen.TopicRepos, "", gen.EventKindRepoUpdatedV1, &row)
	}
}

// publishOverlays says the findings overlay of each document changed (documents.detail is keyed by doc uid).
func (a *Area) publishOverlays(docIDs []string) {
	for _, id := range docIDs {
		if d, ok := a.w.Doc(id); ok {
			a.emit(gen.TopicDocumentsDetail, id, gen.EventKindDocumentOverlaysChangedV1,
				&gen.DocumentOverlaysChanged{DocUID: id, ContentOid: contentOid(d)})
		}
	}
}
