package findings

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"sync"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/live"
	"plumb.app/backend/internal/store"
)

// The index feed's entity kinds an L2 publish writes (store.FindingWriter): a change of either can change the queue.
const (
	entityFindings  = "findings"
	entityAttention = "attention"
	// entityScores and entityL2 are the feed row an L2 pass writes when it starts (BeginL2): the checks of a
	// snapshot are running, which the summary reports as settling.
	entityScores = "scores"
	entityL2     = "l2"
)

// todayTopic serves topic today of one repository from its index change feed: the snapshot is today.get's result,
// and when the findings or the attention items change the queue is read again and the difference is sent as
// today.item.added, .updated and .removed events, then the summary. An event is one whole item (or the whole
// summary), so a replay is safe. The feed gives one event per change: the events of a change beyond the first wait
// for the next change of the repository (an L2 publish writes several), so the last one can lag by a change.
func todayTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		p, ok := req.Params.(*gen.TodayTopicParams)
		if !ok {
			return nil, fmt.Errorf("%w: params of topic today", gen.ErrInvalidParams)
		}
		if p.RepoID == "" {
			return nil, fmt.Errorf("%w: repo_id: the all-repositories Today stream is not served yet", gen.ErrInvalidParams)
		}
		r, err := rt.Repo(ctx, p.RepoID)
		if err != nil {
			return nil, err
		}
		w := &watch{rt: rt, r: r}
		return (&live.FeedTopic{
			Feed:     func(context.Context, *session.TopicRequest) (store.ChangeFeed, error) { return r.Readers().Feed, nil },
			Key:      func(gen.TopicParams) (live.Filter, error) { return live.Filter{RepoID: r.ID().String()}, nil },
			Snapshot: w.snapshot,
			Map:      w.mapChange,
		}).Source().Subscribe(ctx, req)
	})
}

// watch is one subscription's state: the items last sent (or in the snapshot) and the events not sent yet.
type watch struct {
	rt kit.Runtime
	r  kit.Repo

	mu      sync.Mutex
	sent    map[string][]byte // item id -> its JSON as last sent
	section map[string]gen.TodaySection
	pending []live.Event
	summary []byte
}

func (w *watch) snapshot(ctx context.Context, _ *session.TopicRequest) (gen.TopicSnapshot, error) {
	s, err := summaryOf(ctx, w.rt, w.r.ID().String())
	if err != nil {
		return nil, err
	}
	q, err := queueOf(ctx, w.rt, w.r)
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent, w.section, w.pending = map[string][]byte{}, map[string]gen.TodaySection{}, nil
	for i := range q {
		if q[i].section == gen.TodaySectionNeedsYou {
			w.remember(&q[i])
		}
	}
	w.summary, _ = json.Marshal(s)
	return s, nil
}

func (w *watch) remember(e *entry) {
	b, _ := json.Marshal(&e.item)
	w.sent[e.item.ItemID], w.section[e.item.ItemID] = b, e.section
}

// mapChange sends the oldest waiting event; a change of findings or attention first reads the queue again.
func (w *watch) mapChange(ctx context.Context, c *store.Change) (live.Event, bool, error) {
	// An L2 pass starts with a feed row of its own (scores/l2): the summary then says it is settling.
	if c.EntityKind == entityFindings || c.EntityKind == entityAttention || (c.EntityKind == entityScores && c.EntityID == entityL2) {
		if err := w.diff(ctx); err != nil {
			return live.Event{}, false, err
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.pending) == 0 {
		return live.Event{}, false, nil
	}
	ev := w.pending[0]
	w.pending = w.pending[1:]
	return ev, true, nil
}

// diff queues the events that bring a client from what was sent to the queue as it is now.
func (w *watch) diff(ctx context.Context) error {
	q, err := queueOf(ctx, w.rt, w.r)
	if err != nil {
		return err
	}
	s, err := summaryOf(ctx, w.rt, w.r.ID().String())
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := map[string]bool{}
	var added, updated []live.Event
	for i := range q {
		e := &q[i]
		if e.section != gen.TodaySectionNeedsYou {
			continue
		}
		id := e.item.ItemID
		now[id] = true
		b, _ := json.Marshal(&e.item)
		old, had := w.sent[id]
		switch {
		case !had:
			added = append(added, live.Event{Kind: gen.EventKindTodayItemAddedV1, Data: &e.item})
		case !slices.Equal(old, b):
			updated = append(updated, live.Event{Kind: gen.EventKindTodayItemUpdatedV1, Data: &e.item})
		}
		w.remember(e)
	}
	var removed []live.Event
	for _, id := range slices.Sorted(maps.Keys(w.sent)) {
		if now[id] {
			continue
		}
		reason := gen.TodayRemovalReasonResolvedAuto
		for i := range q {
			if q[i].item.ItemID == id && q[i].section != gen.TodaySectionNeedsYou {
				reason = gen.TodayRemovalReasonAcknowledged
			}
		}
		removed = append(removed, live.Event{Kind: gen.EventKindTodayItemRemovedV1, Data: &gen.TodayItemRemoved{ItemID: id, Reason: reason}})
		delete(w.sent, id)
		delete(w.section, id)
	}
	w.pending = append(w.pending, removed...)
	w.pending = append(w.pending, added...)
	w.pending = append(w.pending, updated...)
	if b, _ := json.Marshal(s); !slices.Equal(b, w.summary) {
		w.summary = b
		w.pending = append(w.pending, live.Event{Kind: gen.EventKindTodaySummaryUpdatedV1, Data: s})
	}
	return nil
}
