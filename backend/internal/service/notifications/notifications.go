// Package notifications serves the notifications topic (APP_DESIGN 4.12): the notifications the daemon decided to
// post after its policy (caps, quiet start, the hourly limit per rule, the daily summary). The client only delivers
// them. The snapshot is what was posted today; every notification.posted.v1 the host publishes follows.
package notifications

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// TopicKey is the event key the host publishes notification.posted.v1 under: one stream for all repositories.
const TopicKey = ""

// Host is what the runtime implements to serve the topic. The daemon implements it.
type Host interface {
	// NotificationsToday returns the notifications posted on the person's current local day, oldest first.
	NotificationsToday(ctx context.Context) ([]gen.NotificationPosted, error)
}

// NeedsYouHost is optionally implemented by a Host whose daily summary says how many Today items need the person:
// the catalogue hands it a counter built from the summary-counter providers (the findings area's Today queue), so
// the daemon counts NEEDS YOU exactly as the sidebar does without importing a service area.
type NeedsYouHost interface {
	SetNeedsYou(count func(ctx context.Context, repoID string) (int, error))
}

// Contributions are the constructors service.Register takes: the notifications topic.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Topic{Pack: kit.CorePack, Version: version, Topic: gen.TopicNotifications, Source: topic, OnBind: bindNeedsYou}
		},
	}
}

// bindNeedsYou gives the host a NEEDS YOU counter over the catalogue's summary counters.
func bindNeedsYou(c *kit.Catalogue) {
	h, ok := kit.As[NeedsYouHost](c.Runtime())
	if !ok {
		return
	}
	counters := kit.All[kit.SummaryCounter](c)
	if len(counters) == 0 {
		return
	}
	rt := c.Runtime()
	h.SetNeedsYou(func(ctx context.Context, repoID string) (int, error) {
		r, err := rt.Repo(ctx, repoID)
		if err != nil {
			return 0, err
		}
		row := gen.RepoRow{}
		for _, sc := range counters {
			if err := sc.CountRow(ctx, r, &row); err != nil {
				return 0, err
			}
		}
		return int(row.NeedsYouCount), nil
	})
}

// topic: the snapshot is today's list; every notification.posted.v1 the host publishes follows, in order.
func topic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		if _, ok := req.Params.(*gen.NotificationsTopicParams); !ok {
			return nil, kit.MapError(ctx, rt.Logger(), gen.ErrInvalidParams)
		}
		h, ok := kit.As[Host](rt)
		if !ok {
			return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable", "notifications are not served here", false, nil)
		}
		// Listen before reading the snapshot, so nothing posted in between is lost; a notification in both is sent
		// again as an event, which the client de-duplicates by notification_id (it is deterministic).
		l := rt.Events().Listen(gen.TopicNotifications, TopicKey)
		today, err := h.NotificationsToday(ctx)
		if err != nil {
			l.Close()
			return nil, kit.MapError(ctx, rt.Logger(), err)
		}
		snap := Snapshot(today)
		return &session.TopicStream{
			Snapshot: snap, Cursor: "e0", Release: l.Close,
			Run: func(ctx context.Context, sink *session.Sink) {
				n := 0
				for {
					select {
					case <-ctx.Done():
						return
					case ev, ok := <-l.C():
						if !ok {
							if l.Lost() {
								sink.Reset(ctx, gen.SubResetReasonOverflow)
							}
							return
						}
						p, ok := ev.Data.(*gen.NotificationPosted)
						if !ok || ev.Kind != gen.EventKindNotificationPostedV1 {
							continue
						}
						n++
						if !sink.Emit(ctx, ev.Kind, fmt.Sprintf("e%d", n), p) {
							return
						}
					}
				}
			},
		}, nil
	})
}

// MaxToday is how many notifications the snapshot carries (the catalogue's bound on today[]). The policy posts at
// most four real-time notifications and one summary a day, so it is never reached in practice.
const MaxToday = 20

// Snapshot is the topic's snapshot of today's list: the newest MaxToday, oldest first.
func Snapshot(today []gen.NotificationPosted) *gen.NotificationsSnapshot {
	if len(today) > MaxToday {
		today = today[len(today)-MaxToday:]
	}
	out := make([]gen.NotificationPosted, len(today))
	copy(out, today)
	return &gen.NotificationsSnapshot{Today: out}
}
