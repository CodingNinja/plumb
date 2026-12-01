package agents

import (
	"context"
	"fmt"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
)

// activityPoll is how often a subscription looks for changes: the daemon ingests the hook spool when asked, so this
// is the delay between a hook event and the app seeing it.
var activityPoll = 2 * time.Second

// ActivityContributions are the constructors for the agents.activity topic (nt-03).
func ActivityContributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Topic{Pack: kit.CorePack, Version: version, Topic: gen.TopicAgentsActivity, Source: activityTopic}
		},
	}
}

// activitySource is what a runtime offers when it keeps hooked sessions (the daemon does): the live sessions, and the
// current state of the tracked ones that have ended.
type activitySource interface {
	AgentActivity(ctx context.Context, repoID string, track []string) (live, ended []gen.AgentSession, err error)
}

// activityTopic: the snapshot is the live sessions; then a started, updated or ended event whenever a session
// appears, changes (documents touched, commits, branch) or ends. A runtime with no sessions serves an empty list.
func activityTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		p, ok := req.Params.(*gen.AgentsActivityTopicParams)
		if !ok {
			return nil, kit.MapError(ctx, rt.Logger(), gen.ErrInvalidParams)
		}
		src, hasSrc := kit.As[activitySource](rt)
		var known map[string]gen.AgentSession // live sessions the subscriber has been told about
		snap := &gen.AgentsActivitySnapshot{Live: []gen.AgentSession{}}
		if hasSrc {
			live, _, err := src.AgentActivity(ctx, p.RepoID, nil)
			if err != nil {
				return nil, kit.MapError(ctx, rt.Logger(), err)
			}
			snap.Live = live
		}
		known = make(map[string]gen.AgentSession, len(snap.Live))
		for _, s := range snap.Live {
			known[s.SessionID] = s
		}
		return &session.TopicStream{
			Snapshot: snap, Cursor: "e0",
			Run: func(ctx context.Context, sink *session.Sink) {
				if !hasSrc {
					<-ctx.Done()
					return
				}
				tick := time.NewTicker(activityPoll)
				defer tick.Stop()
				n := 0
				emit := func(kind gen.EventKind, s gen.AgentSession) bool {
					n++
					return sink.Emit(ctx, kind, fmt.Sprintf("e%d", n), &s)
				}
				for {
					select {
					case <-ctx.Done():
						return
					case <-tick.C:
					}
					track := make([]string, 0, len(known))
					for id := range known { //plumblint:ignore maprange the ids are only looked up
						track = append(track, id)
					}
					live, ended, err := src.AgentActivity(ctx, p.RepoID, track)
					if err != nil {
						continue // keep what the app has; the next look tries again
					}
					for _, ev := range diffActivity(known, live, ended) {
						if !emit(ev.kind, ev.s) {
							return
						}
					}
				}
			},
		}, nil
	})
}

type activityEvent struct {
	kind gen.EventKind
	s    gen.AgentSession
}

// diffActivity works out the events one look produces and updates known (the live sessions the subscriber was told
// about): started for a live session not in known, updated for one that changed, ended for each in ended. A tracked
// session that is neither live nor ended has vanished and is forgotten without an event.
func diffActivity(known map[string]gen.AgentSession, live, ended []gen.AgentSession) []activityEvent {
	var out []activityEvent
	inLive := make(map[string]bool, len(live))
	for _, s := range live {
		inLive[s.SessionID] = true
		old, was := known[s.SessionID]
		switch {
		case !was:
			out = append(out, activityEvent{gen.EventKindAgentSessionStartedV1, s})
		case old != s:
			out = append(out, activityEvent{gen.EventKindAgentSessionUpdatedV1, s})
		}
		known[s.SessionID] = s
	}
	for id := range known { //plumblint:ignore maprange only deletes
		if !inLive[id] {
			delete(known, id)
		}
	}
	for _, s := range ended {
		out = append(out, activityEvent{gen.EventKindAgentSessionEndedV1, s})
	}
	return out
}
