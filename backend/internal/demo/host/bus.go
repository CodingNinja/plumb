package host

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// listenerBuffer is how many events a subscription may lag behind the bus before it is reset with overflow. The
// session's own send queue (1,000 events, 8 MiB) bounds it again on the way out.
const listenerBuffer = 1024

// Bus fans demo events out to subscriptions. Every topic has its own sequence: each Publish takes the next number,
// which is the event's cursor, so cursors are ordered per topic. An event reaches the subscriptions whose key (the
// area's reading of their params, for example a repository id) equals the event's key.
type Bus struct {
	mu     sync.Mutex
	topics map[gen.Topic]*busTopic
}

type busTopic struct {
	seq       int64
	listeners []*listener // in join order, so delivery order is deterministic
}

type listener struct {
	key    string
	events chan busEvent
	lost   chan struct{} // closed when events overflowed
	once   sync.Once
}

type busEvent struct {
	kind   gen.EventKind
	cursor string
	data   gen.EventData
}

func newBus() *Bus { return &Bus{topics: map[gen.Topic]*busTopic{}} }

func (b *Bus) topic(t gen.Topic) *busTopic {
	bt := b.topics[t]
	if bt == nil {
		bt = &busTopic{}
		b.topics[t] = bt
	}
	return bt
}

// Publish sends one event of kind with data to every subscription of topic whose key equals key, and returns how
// many it reached. It never blocks: a subscription that lags more than its buffer is reset with overflow. data is
// shared by every receiver and must not change afterwards.
func (b *Bus) Publish(topic gen.Topic, key string, kind gen.EventKind, data gen.EventData) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	bt := b.topic(topic)
	bt.seq++
	ev := busEvent{kind: kind, cursor: strconv.FormatInt(bt.seq, 10), data: data}
	n := 0
	for _, l := range bt.listeners {
		if l.key != key {
			continue
		}
		select {
		case l.events <- ev:
			n++
		default:
			l.once.Do(func() { close(l.lost) })
		}
	}
	return n
}

// Cursor is topic's current position: the cursor of its last event, "0" before the first.
func (b *Bus) Cursor(topic gen.Topic) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strconv.FormatInt(b.topic(topic).seq, 10)
}

// BusTopic is a topic whose deltas come from the bus.
type BusTopic struct {
	// Key reads the subscription's params into the bus key its events are published under.
	Key func(req *session.TopicRequest) (string, error)
	// Snapshot is the subscription's current state.
	Snapshot func(ctx context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error)
}

// Source returns the TopicSource of topic. The subscription joins the bus before the snapshot is taken, so no event
// published after the snapshot is missed; an event published while the snapshot is being taken may already be in
// it, which is why demo deltas carry whole objects (applying one twice changes nothing). The snapshot's cursor is
// the bus position when the subscription joined. The bus keeps no history: a cursor replays nothing.
func (b *Bus) Source(topic gen.Topic, t BusTopic) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		key, err := t.Key(req)
		if err != nil {
			return nil, err
		}
		l := &listener{key: key, events: make(chan busEvent, listenerBuffer), lost: make(chan struct{})}
		b.mu.Lock()
		bt := b.topic(topic)
		bt.listeners = append(bt.listeners, l)
		cursor := strconv.FormatInt(bt.seq, 10)
		b.mu.Unlock()
		leave := func() {
			b.mu.Lock()
			bt.listeners = slices.DeleteFunc(bt.listeners, func(x *listener) bool { return x == l })
			b.mu.Unlock()
		}
		snap, err := t.Snapshot(ctx, req)
		if err != nil {
			leave()
			return nil, err
		}
		return &session.TopicStream{
			Snapshot: snap,
			Cursor:   cursor,
			Run:      func(ctx context.Context, sink *session.Sink) { l.run(ctx, sink) },
			Release:  leave,
		}, nil
	})
}

// next waits for the listener's next step: an event to emit, an overflow (lost) to reset on, or the end of ctx.
// Overflow wins over buffered events: once an event was dropped, nothing after it may reach the client, and the
// events buffered before it are stale too.
func (l *listener) next(ctx context.Context) (ev busEvent, lost, ok bool) {
	select {
	case <-l.lost:
		return busEvent{}, true, true
	default:
	}
	select {
	case <-ctx.Done():
		return busEvent{}, false, false
	case <-l.lost:
		return busEvent{}, true, true
	case ev = <-l.events:
	}
	select {
	case <-l.lost: // dropped while we woke up
		return busEvent{}, true, true
	default:
	}
	return ev, false, true
}

func (l *listener) run(ctx context.Context, sink *session.Sink) {
	for {
		ev, lost, ok := l.next(ctx)
		switch {
		case !ok:
			return
		case lost:
			// The buffered events are dropped: after sub.reset the client refetches the snapshot.
			sink.Reset(ctx, gen.SubResetReasonOverflow)
			return
		case !sink.Emit(ctx, ev.kind, ev.cursor, ev.data):
			return
		}
	}
}
