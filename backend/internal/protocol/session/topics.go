package session

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/protocol/gen"
)

// TopicSource serves one catalogue topic (AM1 §5.5). The session calls Subscribe for every subscribe request to
// the topic; the stream it returns carries the snapshot, its cursor and the producer of the deltas. A mode chooses
// its sources through Config.Topics, so a topic is served by the store in standalone mode and by the demo host in
// demo mode without the session knowing the difference.
type TopicSource interface {
	Subscribe(ctx context.Context, req *TopicRequest) (*TopicStream, error)
}

// TopicSourceFunc adapts a function to TopicSource.
type TopicSourceFunc func(ctx context.Context, req *TopicRequest) (*TopicStream, error)

// Subscribe implements TopicSource.
func (f TopicSourceFunc) Subscribe(ctx context.Context, req *TopicRequest) (*TopicStream, error) {
	return f(ctx, req)
}

// TopicRequest is one subscribe request after the dispatcher checked it.
type TopicRequest struct {
	Principal *gen.Principal
	Topic     gen.Topic
	// Params matches Topic (the catalogue's sealed union is already checked).
	Params gen.TopicParams
	// Cursor is the client's last cursor, or "" for a fresh snapshot. A source that retains history may replay
	// from it (its Run emits the missed events first); one that does not ignores it and returns the current state.
	Cursor string
	Meta   *gen.RequestMeta
}

// TopicStream is what a source returns for one subscription.
type TopicStream struct {
	Snapshot gen.TopicSnapshot
	// Cursor is the durable position of the snapshot.
	Cursor string
	// Run produces the deltas until ctx is done; nil means the topic sends no events. The session calls Run at most
	// once, in its own goroutine, and only after the subscribe result is queued, so no event precedes the snapshot.
	// It cancels ctx when the subscription ends (unsubscribe, sub.reset, the session closing).
	Run func(ctx context.Context, sink *Sink)
	// Release, when set, is called exactly once when the subscription ends, whether or not Run was called (for
	// example when the session closes before the result was sent). Sources free what Subscribe took here.
	Release func()
}

// Sink is where a producer sends its subscription's events. Its methods are for the producer's goroutine only.
type Sink struct {
	s   *session
	sub *subscription
	seq int64
}

// Emit queues one sub.event; the session numbers it (seq from 1, one more each event). It reports false when the
// subscription has ended, which includes the sub.reset overflow that a full send queue causes (AM1 §5.5): the
// producer then returns.
func (k *Sink) Emit(ctx context.Context, kind gen.EventKind, cursor string, data gen.EventData) bool {
	k.seq++
	raw, err := encodeNotification(gen.MethodSubEvent, &gen.SubEventParams{
		Sub: k.sub.id, Seq: k.seq, Cursor: cursor, Kind: kind, Data: data,
	})
	if err != nil {
		k.s.cfg.Logger.ErrorContext(ctx, "encode sub.event", slog.String("topic", string(k.sub.topic)), slog.Any("error", err))
		k.s.resetSub(ctx, k.sub, gen.SubResetReasonInvalidated)
		return false
	}
	return k.s.publish(ctx, k.sub, raw)
}

// Reset ends the subscription with sub.reset (for example invalidated, when the source can no longer follow it).
func (k *Sink) Reset(ctx context.Context, reason gen.SubResetReason) {
	k.s.resetSub(ctx, k.sub, reason)
}

// Sub is the subscription id, for logs.
func (k *Sink) Sub() string { return k.sub.id }

// builtinTopics are the sources every mode has: system.ticks and account.changes (m0b-06). Config.Topics may
// replace them.
func builtinTopics(cfg *Config, account func() gen.Account) map[gen.Topic]TopicSource {
	return map[gen.Topic]TopicSource{
		gen.TopicSystemTicks:    ticksSource{clock: cfg.Clock},
		gen.TopicAccountChanges: accountSource{account: account},
	}
}

// ticksSource serves system.ticks: a counter per subscription from 1 (seq = cursor = tick), at from the clock.
// It retains no history, so a cursor replays nothing and the snapshot is tick 0.
type ticksSource struct{ clock clock.Clock }

func (t ticksSource) Subscribe(_ context.Context, req *TopicRequest) (*TopicStream, error) {
	interval := defaultTickInterval
	if tp, ok := req.Params.(*gen.SystemTicksParams); ok && tp.IntervalMS > 0 {
		interval = time.Duration(tp.IntervalMS) * time.Millisecond
	}
	return &TopicStream{
		Snapshot: &gen.SystemTicksSnapshot{Tick: 0},
		Cursor:   "0",
		Run:      func(ctx context.Context, sink *Sink) { t.run(ctx, sink, interval) },
	}, nil
}

func (t ticksSource) run(ctx context.Context, sink *Sink, interval time.Duration) {
	tk := time.NewTicker(interval)
	defer tk.Stop()
	for n := int64(1); ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
		if !sink.Emit(ctx, gen.EventKindSystemTickV1, strconv.FormatInt(n, 10), &gen.SystemTick{Tick: n, At: t.clock.Now()}) {
			return
		}
	}
}

// accountSource serves account.changes: the snapshot and no events (the v1 Account never changes).
type accountSource struct{ account func() gen.Account }

func (a accountSource) Subscribe(context.Context, *TopicRequest) (*TopicStream, error) {
	acc := a.account()
	return &TopicStream{Snapshot: &acc, Cursor: "0"}, nil
}

// releaseOnce wraps a stream's Release so every path that ends a subscription may call it.
func releaseOnce(f func()) func() {
	if f == nil {
		return func() {}
	}
	return sync.OnceFunc(f)
}
