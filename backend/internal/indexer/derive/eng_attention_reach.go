package derive

import (
	"encoding/json"
	"errors"
	"fmt"

	"plumb.app/backend/internal/engines/briefing"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

// The two reach terms that come from other engines' stored results (decisions/dg-01-reach-terms.md): how many other
// systems depend on a document's system (system_graphs) and whether the agent briefing names the document
// (briefings). Both are single reads of rows the same derive pass wrote, ordered before attention by the columns the
// attention spec declares; nothing is computed per request, per commit or from history.

// systemDependents returns, per document uid, how many other systems depend on the system the document belongs to
// (the largest count when it belongs to several). A system depends on another when the stored graph has an edge from
// it to the other; the edge's kind (links today, code imports later) is not read, and several edges between one pair
// count once. Empty when no graph was computed or no system has dependents.
func (a *attentionBuild) systemDependents() (map[string]int, error) {
	env := a.env
	if env.IndexDB == nil {
		return nil, nil
	}
	views, err := recindex.NewViews(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("attention: views: %w", err)
	}
	rec, err := views.SystemGraph(a.ctx, env.Key)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("attention: system graph: %w", err)
	}
	var g struct {
		Edges []struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"edges"`
	}
	if err := json.Unmarshal(rec.Graph, &g); err != nil {
		return nil, fmt.Errorf("attention: stored system graph: %w", err)
	}
	dependents := map[string]map[string]bool{} // system -> the other systems that depend on it
	for _, e := range g.Edges {
		if e.From == e.To {
			continue
		}
		if dependents[e.To] == nil {
			dependents[e.To] = map[string]bool{}
		}
		dependents[e.To][e.From] = true
	}
	if len(dependents) == 0 {
		return nil, nil
	}
	sr, err := recindex.NewSubsystems(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("attention: subsystems: %w", err)
	}
	out := map[string]int{}
	for key, from := range dependents {
		ms, err := pageAll(func(p store.Page) ([]store.MemberRecord, store.Cursor, error) {
			return sr.Members(a.ctx, env.Key, store.OwnerRef{Kind: store.OwnerSubsystem, Key: key}, p)
		})
		if err != nil {
			return nil, fmt.Errorf("attention: members of %s: %w", key, err)
		}
		for i := range ms {
			if ms[i].MemberKind == store.MemberDoc && len(from) > out[ms[i].MemberID] {
				out[ms[i].MemberID] = len(from)
			}
		}
	}
	return out, nil
}

// briefingPaths returns the paths of the documents the stored deterministic briefing names for agents to start from:
// read first, decisions, active work and each system's main document. Not the most-linked list (the inbound-link term
// already counts those), not agent instruction files (ReachAgentContext), and not thin spots or probably abandoned
// work (agents are not pointed at those). Empty when no briefing was stored.
func (a *attentionBuild) briefingPaths() (map[string]bool, error) {
	env := a.env
	if env.IndexDB == nil {
		return nil, nil
	}
	views, err := recindex.NewViews(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("attention: views: %w", err)
	}
	rec, err := views.Briefing(a.ctx, env.Key, store.BriefingDeterministic)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("attention: briefing: %w", err)
	}
	var b briefing.Briefing
	if err := json.Unmarshal(rec.JSON, &b); err != nil {
		return nil, fmt.Errorf("attention: stored briefing: %w", err)
	}
	out := map[string]bool{}
	for _, list := range [][]string{b.ReadFirst, b.Decisions, b.Active} {
		for _, p := range list {
			out[p] = true
		}
	}
	for i := range b.Systems {
		if p := b.Systems[i].CanonicalDoc; p != "" {
			out[p] = true
		}
	}
	return out, nil
}
