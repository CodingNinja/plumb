// Package live serves catalogue topics from a change feed (AM1 §5.5, S4): the first reply is the topic's snapshot
// at the feed's head, then each matching feed change becomes one sub.event, in feed order, woken by
// ChangeFeed.Wait (never by polling). A client that resubscribes with its last cursor gets the changes it missed
// while the feed still holds them, else sub.reset cursor_expired; a client that lags past its connection's send
// queue gets sub.reset overflow from the session.
package live

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/store"
)

// Event is one sub.event a change maps to.
type Event struct {
	Kind gen.EventKind
	Data gen.EventData
}

// Filter selects the feed changes of one subscription; an empty field matches every value.
type Filter struct {
	// RepoID keeps the changes of one repository (store.Change.RepoID).
	RepoID string
	// ViewID keeps the changes of one view ("primary", "branch:<name>", "worktree:<id>"; store.Change.ViewID).
	ViewID string
}

// Match reports whether c passes the filter.
func (f Filter) Match(c *store.Change) bool {
	return (f.RepoID == "" || c.RepoID == f.RepoID) && (f.ViewID == "" || c.ViewID == f.ViewID)
}

// FeedTopic describes a topic whose deltas are the changes of one change feed.
type FeedTopic struct {
	// Feed is the change feed that serves the request (for a repository topic, that repository's index feed).
	// Required.
	Feed func(ctx context.Context, req *session.TopicRequest) (store.ChangeFeed, error)
	// Key reads the subscription's filter from its params. Nil means every change of the feed.
	Key func(params gen.TopicParams) (Filter, error)
	// Snapshot is the subscription's current state. It is read after the feed's head, so a change committed
	// meanwhile is in the snapshot and also sent as a delta: deltas must be safe to apply twice. Required.
	Snapshot func(ctx context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error)
	// Map turns a matching change into its event; ok false skips the change. An error ends the subscription with
	// sub.reset invalidated. Required.
	Map func(ctx context.Context, c *store.Change) (ev Event, ok bool, err error)
	// Page is how many changes one feed read returns, normalised with store.Page.Normalize (0: the default).
	Page int
	// Logger may be nil.
	Logger *slog.Logger
}

// Source returns the topic's session.TopicSource.
func (t *FeedTopic) Source() session.TopicSource {
	return session.TopicSourceFunc(t.subscribe)
}

func (t *FeedTopic) subscribe(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
	if t.Feed == nil || t.Snapshot == nil || t.Map == nil {
		return nil, errors.New("live: a FeedTopic needs Feed, Snapshot and Map")
	}
	var filter Filter
	if t.Key != nil {
		var err error
		if filter, err = t.Key(req.Params); err != nil {
			return nil, err
		}
	}
	feed, err := t.Feed(ctx, req)
	if err != nil {
		return nil, err
	}
	head, err := feed.Head(ctx)
	if err != nil {
		return nil, fmt.Errorf("live: feed head: %w", err)
	}
	r := &reader{t: t, feed: feed, filter: filter, from: head}
	if req.Cursor != "" {
		// Resume: replay from the client's cursor while the feed still holds it.
		_, _, err := feed.Since(ctx, store.Page{Cursor: store.Cursor(req.Cursor), Limit: 1})
		switch {
		case err == nil:
			r.from = store.Cursor(req.Cursor)
		case errors.Is(err, store.ErrCursorExpired), errors.Is(err, store.ErrInvalidCursor):
			r.expired = true
		default:
			return nil, fmt.Errorf("live: resume cursor: %w", err)
		}
	}
	snap, err := t.Snapshot(ctx, req)
	if err != nil {
		return nil, err
	}
	return &session.TopicStream{Snapshot: snap, Cursor: string(r.from), Run: r.run}, nil
}

// reader produces one subscription's deltas.
type reader struct {
	t       *FeedTopic
	feed    store.ChangeFeed
	filter  Filter
	from    store.Cursor
	expired bool // the client's cursor could not be resumed
}

// run sends the changes after r.from, page by page, and waits on the feed when there are none. Each event's cursor
// is a position the client may resume from: the end of the page for the page's last change, else the page's start
// (a resume then replays at most one page, which deltas allow).
func (r *reader) run(ctx context.Context, sink *session.Sink) {
	if r.expired {
		sink.Reset(ctx, gen.SubResetReasonCursorExpired)
		return
	}
	cur := r.from
	for {
		changes, next, err := r.feed.Since(ctx, store.Page{Cursor: cur, Limit: r.t.Page})
		if err != nil {
			r.end(ctx, sink, err)
			return
		}
		if len(changes) == 0 {
			if err := r.feed.Wait(ctx, cur); err != nil {
				r.end(ctx, sink, err)
				return
			}
			continue
		}
		for i := range changes {
			c := &changes[i]
			if !r.filter.Match(c) {
				continue
			}
			ev, ok, err := r.t.Map(ctx, c)
			if err != nil {
				r.end(ctx, sink, err)
				return
			}
			if !ok {
				continue
			}
			at := cur
			if i == len(changes)-1 {
				at = next
			}
			if !sink.Emit(ctx, ev.Kind, string(at), ev.Data) {
				return // ended, including the overflow reset of a full send queue
			}
		}
		cur = next
	}
}

// end finishes the subscription after a feed or mapping error: an expired cursor (compaction, or a rebuild that
// gave the feed a new epoch) is cursor_expired, anything else invalidated. A cancelled ctx ends it quietly.
func (r *reader) end(ctx context.Context, sink *session.Sink, err error) {
	if ctx.Err() != nil {
		return
	}
	if errors.Is(err, store.ErrCursorExpired) {
		sink.Reset(ctx, gen.SubResetReasonCursorExpired)
		return
	}
	if r.t.Logger != nil {
		r.t.Logger.WarnContext(ctx, "live: subscription invalidated", slog.String("sub", sink.Sub()), slog.Any("error", err))
	}
	sink.Reset(ctx, gen.SubResetReasonInvalidated)
}
