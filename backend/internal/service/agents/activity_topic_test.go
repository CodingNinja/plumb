package agents

import (
	"context"
	"testing"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
)

type activityRuntime struct {
	kit.Runtime
	live, ended []gen.AgentSession
}

func (r *activityRuntime) AgentActivity(_ context.Context, repoID string, _ []string) ([]gen.AgentSession, []gen.AgentSession, error) {
	var out []gen.AgentSession
	for _, s := range r.live {
		if repoID == "" || s.RepoID == repoID {
			out = append(out, s)
		}
	}
	return out, r.ended, nil
}

func sess(id, repo string, docs int64) gen.AgentSession {
	return gen.AgentSession{SessionID: id, RepoID: repo, Agent: "claude-code", StartedAt: time.Unix(1700000000, 0).UTC(), Live: true, DocsTouched: docs}
}

func TestActivityTopicSnapshotListsLiveSessions(t *testing.T) {
	rt := &activityRuntime{live: []gen.AgentSession{sess("a", "r1", 0), sess("b", "r2", 1)}}
	src := activityTopic(rt)
	open := func(repo string) *gen.AgentsActivitySnapshot {
		st, err := src.Subscribe(t.Context(), &session.TopicRequest{Topic: gen.TopicAgentsActivity, Params: &gen.AgentsActivityTopicParams{RepoID: repo}})
		if err != nil {
			t.Fatal(err)
		}
		snap := st.Snapshot.(*gen.AgentsActivitySnapshot)
		if err := snap.Validate(); err != nil {
			t.Fatal(err)
		}
		return snap
	}
	if s := open(""); len(s.Live) != 2 {
		t.Errorf("all repositories: %d live, want 2", len(s.Live))
	}
	if s := open("r2"); len(s.Live) != 1 || s.Live[0].SessionID != "b" {
		t.Errorf("one repository: %+v", s.Live)
	}
	// A runtime that keeps no hooked sessions serves an empty list, not null.
	st, err := activityTopic(&bareRuntime{}).Subscribe(t.Context(), &session.TopicRequest{Topic: gen.TopicAgentsActivity, Params: &gen.AgentsActivityTopicParams{}})
	if err != nil {
		t.Fatal(err)
	}
	if s := st.Snapshot.(*gen.AgentsActivitySnapshot); s.Live == nil || len(s.Live) != 0 {
		t.Errorf("no source: %#v", s.Live)
	}
}

type bareRuntime struct{ kit.Runtime }

func TestActivityDiffPublishesStartedUpdatedAndEnded(t *testing.T) {
	known := map[string]gen.AgentSession{}
	a := sess("a", "r", 0)
	ev := diffActivity(known, []gen.AgentSession{a}, nil)
	if len(ev) != 1 || ev[0].kind != gen.EventKindAgentSessionStartedV1 || ev[0].s.SessionID != "a" {
		t.Fatalf("start: %+v", ev)
	}
	if ev := diffActivity(known, []gen.AgentSession{a}, nil); len(ev) != 0 {
		t.Fatalf("no change published %+v", ev)
	}
	a.DocsTouched = 2
	ev = diffActivity(known, []gen.AgentSession{a}, nil)
	if len(ev) != 1 || ev[0].kind != gen.EventKindAgentSessionUpdatedV1 || ev[0].s.DocsTouched != 2 {
		t.Fatalf("update: %+v", ev)
	}
	a.Live, a.EndedAt = false, a.StartedAt.Add(time.Minute)
	ev = diffActivity(known, nil, []gen.AgentSession{a})
	if len(ev) != 1 || ev[0].kind != gen.EventKindAgentSessionEndedV1 || ev[0].s.Live || len(known) != 0 {
		t.Fatalf("end: %+v known=%v", ev, known)
	}
}
