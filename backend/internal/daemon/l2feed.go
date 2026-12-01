package daemon

import (
	"context"
	"errors"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store"
)

// entityJudgment is the ledger change-feed entity a judgment write appends (store.EntityJudgment): one row per
// judgment, whatever it wrote.
const entityJudgment = store.EntityJudgment

// startL2Feed listens to the ledger's change feed for judgment rows of this repository and queues an L2 refresh
// for them, so engine output catches up with a judgment however it was written (a service op, which also pokes
// RefreshL2 itself, or a companion device's sync). It runs until the runtime closes.
func (rt *RepoRuntime) startL2Feed() {
	rt.l2Done = make(chan struct{})
	go rt.l2FeedLoop()
}

// stopL2Feed waits for the listener to stop; the caller has cancelled the runtime's context.
func (rt *RepoRuntime) stopL2Feed() {
	if rt.l2Done != nil {
		<-rt.l2Done
	}
}

func (rt *RepoRuntime) l2FeedLoop() {
	defer close(rt.l2Done)
	feed := rt.d.feed
	if feed == nil {
		return
	}
	ctx := rt.ctx
	cur, err := feed.Head(ctx)
	for ctx.Err() == nil {
		if err == nil {
			err = feed.Wait(ctx, cur)
		}
		if err == nil {
			cur, err = rt.l2Changes(ctx, feed, cur)
		}
		if err != nil && ctx.Err() == nil {
			// An expired cursor or a transient read error: start again from the head; a judgment missed in between
			// is picked up by the next refresh, which reads the whole ledger.
			rt.log.WarnContext(ctx, "daemon: ledger feed", "err", err)
			if cur, err = feed.Head(ctx); err != nil {
				if errors.Is(err, context.Canceled) || ctx.Err() != nil {
					return
				}
				rt.log.ErrorContext(ctx, "daemon: ledger feed head; stopping the L2 listener", "err", err)
				return
			}
		}
	}
}

// l2Changes reads the feed after cur and queues one refresh when a judgment row of this repository newer than the
// last refresh's start is among them.
func (rt *RepoRuntime) l2Changes(ctx context.Context, feed store.ChangeFeed, cur store.Cursor) (store.Cursor, error) {
	changes, next, err := feed.Since(ctx, store.Page{Cursor: cur})
	if err != nil {
		return cur, err
	}
	for i := range changes {
		c := &changes[i]
		if c.RepoID != rt.id.String() || c.EntityKind != entityJudgment || rt.coveredByL2(c.At) || rt.noL2Input(ctx, c.EntityID) {
			continue
		}
		if _, err := rt.RefreshL2(ctx); err != nil && ctx.Err() == nil {
			rt.log.WarnContext(ctx, "daemon: L2 refresh not queued", "err", err)
		}
		break
	}
	return next, nil
}

// noL2Input reports whether the judgment is a Today attention mark (ack, snooze, session reviewed). Those are read
// from the ledger when Today is served and no L2 engine reads them, so a refresh would rewrite the engines' tables
// for nothing and leave the Today queue visibly empty while it does (the replace is applied in bounded units, AM1
// S10). A judgment that cannot be read is treated as an L2 input.
func (rt *RepoRuntime) noL2Input(ctx context.Context, id string) bool {
	jid, err := ids.Parse(id)
	if err != nil {
		return false
	}
	j, err := rt.d.judg.Judgment(ctx, jid)
	return err == nil && j.Kind == store.JudgmentAttention
}

// coveredByL2 reports whether a refresh began reading the ledger after at: it has already seen that write.
func (rt *RepoRuntime) coveredByL2(at time.Time) bool {
	rt.l2mu.Lock()
	defer rt.l2mu.Unlock()
	return at.Before(rt.l2Start)
}
