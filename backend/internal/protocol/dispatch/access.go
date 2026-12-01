package dispatch

import (
	"context"
	"sync"

	"plumb.app/backend/internal/protocol/gen"
)

// Values AccessSource answers; they are the values of the agents.access setting (core/settings).
const (
	AccessReadPropose = "read_propose"
	AccessReadOnly    = "read_only"
	AccessHidden      = "hidden"
)

// AccessSource tells the dispatcher what the person lets agents do in a repository (the per-repository setting
// agents.access). The daemon implements it and keeps its answers cached until the setting changes, so asking per
// call is cheap.
type AccessSource interface {
	// AgentAccess resolves the repository a call is about, by id or by folder path (either may be empty), and
	// answers its id and one of the Access values. It answers "" when no registered repository matches: nothing
	// to protect, the handler answers not found as usual.
	AgentAccess(ctx context.Context, repoID, repoPath string) (id, mode string)
}

// accessGate holds the optional source; the zero value allows everything.
type accessGate struct {
	mu  sync.RWMutex
	src AccessSource
}

// SetAccess makes the dispatcher enforce the person's per-repository agent access for agent principals.
func (d *Dispatcher) SetAccess(src AccessSource) {
	d.access.mu.Lock()
	d.access.src = src
	d.access.mu.Unlock()
}

func (g *accessGate) source() AccessSource {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.src
}

// accessEnvelope is what the gate reads from params to find the repository a call is about.
type accessEnvelope struct {
	RepoID   string `json:"repo_id,omitzero"`
	RepoPath string `json:"repo_path,omitzero"`
}

// agentGate refuses an agent's call into a repository the person hides from agents, and an agent's write into one
// they share read-only. It answers nil for people, for calls about no repository and when no source is set.
func (d *Dispatcher) agentGate(ctx context.Context, p *gen.Principal, spec *gen.OpSpec, env *accessEnvelope, target Target) error {
	src := d.access.source()
	if src == nil || p.Kind != gen.PrincipalKindAgent {
		return nil
	}
	repoID := env.RepoID
	if repoID == "" {
		repoID = target.RepoID
	}
	if repoID == "" && env.RepoPath == "" {
		return nil
	}
	_, mode := src.AgentAccess(ctx, repoID, env.RepoPath)
	switch {
	case mode == AccessHidden:
		return gen.NewApplicationError(gen.PlumbCodeForbidden, "error.agents.hidden",
			"Plumb isn't sharing this repository with agents.", false, nil)
	case mode == AccessReadOnly && spec.Idempotent:
		return gen.NewApplicationError(gen.PlumbCodeForbidden, "error.agents.read_only",
			"Plumb lets agents read this repository but not change it or propose changes.", false, nil)
	}
	return nil
}

// agentView drops the repositories hidden from agents out of a list an agent asked for.
func (d *Dispatcher) agentView(ctx context.Context, p *gen.Principal, result any) any {
	src := d.access.source()
	if src == nil || p.Kind != gen.PrincipalKindAgent {
		return result
	}
	list, ok := result.(*gen.ReposListResult)
	if !ok {
		return result
	}
	out := *list
	out.Repos = make([]gen.RepoRow, 0, len(list.Repos))
	for i := range list.Repos {
		if _, mode := src.AgentAccess(ctx, list.Repos[i].RepoID, ""); mode != AccessHidden {
			out.Repos = append(out.Repos, list.Repos[i])
		}
	}
	return &out
}
