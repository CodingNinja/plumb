package reader

import (
	"context"
	"slices"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
)

// knowledgeLists answers the plain knowledge list ops (b2-11, b2-12). The telltale repository has hand-written systems
// (systems.go, b2-24), decisions and ideas (decisions.go, b2-29); other repositories have none, so those screens show
// "nothing here" instead of a failure. It also plants the rules and stacks of its agent files (agentcontext.go).
// Only these methods are bound (registerBrowse); the rest of area knowledge is not served.
type knowledgeLists struct {
	gen.KnowledgeHandlers[*gen.Principal]
	a *Area
}

// meta checks the scope and returns the repository's freshness.
func (k knowledgeLists) meta(scope *gen.Scope) (gen.ResultMeta, error) {
	k.a.mu.Lock()
	defer k.a.mu.Unlock()
	repo, err := k.a.repoOf(scope)
	if err != nil {
		return gen.ResultMeta{}, err
	}
	return k.a.meta(repo.ID)
}

// SystemsList answers the demo systems (systems.go) of the telltale repository in one page, by key; other
// repositories have none.
func (k knowledgeLists) SystemsList(_ context.Context, _ *gen.Principal, p *gen.SystemsListParams) (*gen.SystemsListResult, error) {
	m, err := k.meta(&p.Scope)
	if err != nil {
		return nil, err
	}
	k.a.mu.Lock()
	defer k.a.mu.Unlock()
	repo, err := k.a.repoOf(&p.Scope)
	if err != nil {
		return nil, err
	}
	rows := []gen.SystemRow{}
	for _, s := range k.a.demoSystemsOf(repo) {
		rows = append(rows, k.a.listRow(repo.ID, &s))
	}
	return &gen.SystemsListResult{Systems: rows, Meta: m}, nil
}

// DecisionsList answers the demo decisions (decisions.go) of the telltale repository, by key, narrowed by status;
// other repositories have none.
func (k knowledgeLists) DecisionsList(_ context.Context, _ *gen.Principal, p *gen.DecisionsListParams) (*gen.DecisionsListResult, error) {
	m, err := k.meta(&p.Scope)
	if err != nil {
		return nil, err
	}
	k.a.mu.Lock()
	repo, err := k.a.repoOf(&p.Scope)
	var all []demoDecision
	if err == nil {
		all = k.a.demoDecisionsOf(repo)
	}
	k.a.mu.Unlock()
	if err != nil {
		return nil, err
	}
	rows := []gen.DecisionRow{}
	for _, d := range all {
		if statusIn(p.Statuses, d.row.Status) {
			rows = append(rows, d.row)
		}
	}
	slices.SortFunc(rows, func(a, b gen.DecisionRow) int { return strings.Compare(a.Key, b.Key) })
	start, n, err := pageParams(p.Cursor, p.Limit, 50, 200)
	if err != nil {
		return nil, err
	}
	res := &gen.DecisionsListResult{Decisions: []gen.DecisionRow{}, NextCursor: nextCursor(start, n, len(rows)), Meta: m}
	if start < len(rows) {
		res.Decisions = rows[start:min(start+n, len(rows))]
	}
	return res, nil
}

// IdeasList is DecisionsList for the demo ideas.
func (k knowledgeLists) IdeasList(_ context.Context, _ *gen.Principal, p *gen.IdeasListParams) (*gen.IdeasListResult, error) {
	m, err := k.meta(&p.Scope)
	if err != nil {
		return nil, err
	}
	k.a.mu.Lock()
	repo, err := k.a.repoOf(&p.Scope)
	var all []demoIdea
	if err == nil {
		all = k.a.demoIdeasOf(repo)
	}
	k.a.mu.Unlock()
	if err != nil {
		return nil, err
	}
	rows := []gen.IdeaRow{}
	for _, i := range all {
		if statusIn(p.Statuses, i.row.Status) {
			rows = append(rows, i.row)
		}
	}
	slices.SortFunc(rows, func(a, b gen.IdeaRow) int { return strings.Compare(a.Key, b.Key) })
	start, n, err := pageParams(p.Cursor, p.Limit, 50, 200)
	if err != nil {
		return nil, err
	}
	res := &gen.IdeasListResult{Ideas: []gen.IdeaRow{}, NextCursor: nextCursor(start, n, len(rows)), Meta: m}
	if start < len(rows) {
		res.Ideas = rows[start:min(start+n, len(rows))]
	}
	return res, nil
}

func (k knowledgeLists) DirectivesList(_ context.Context, _ *gen.Principal, p *gen.DirectivesListParams) (*gen.DirectivesListResult, error) {
	m, err := k.meta(&p.Scope)
	if err != nil {
		return nil, err
	}
	k.a.mu.Lock()
	all := k.a.demoDirectiveRows(p.Scope.RepoID)
	k.a.mu.Unlock()
	rows := []gen.DirectiveRow{}
	for _, r := range all {
		if p.Agent == "" || slices.Contains(r.Agents, p.Agent) || slices.Contains(r.Agents, "*") {
			rows = append(rows, r)
		}
	}
	start, n, err := pageParams(p.Cursor, p.Limit, 50, 200)
	if err != nil {
		return nil, err
	}
	res := &gen.DirectivesListResult{Directives: []gen.DirectiveRow{}, NextCursor: nextCursor(start, n, len(rows)), Meta: m}
	if start < len(rows) {
		res.Directives = rows[start:min(start+n, len(rows))]
	}
	return res, nil
}

func (k knowledgeLists) StacksList(_ context.Context, _ *gen.Principal, p *gen.StacksListParams) (*gen.StacksListResult, error) {
	m, err := k.meta(&p.Scope)
	if err != nil {
		return nil, err
	}
	k.a.mu.Lock()
	rows := k.a.demoStackRows(p.Scope.RepoID, p.Agent)
	k.a.mu.Unlock()
	start, n, err := pageParams(p.Cursor, p.Limit, 50, 200)
	if err != nil {
		return nil, err
	}
	res := &gen.StacksListResult{Stacks: []gen.StackRow{}, NextCursor: nextCursor(start, n, len(rows)), Meta: m}
	if start < len(rows) {
		res.Stacks = rows[start:min(start+n, len(rows))]
	}
	return res, nil
}

// SystemsGet answers a demo system's page; any other key is not_found.
func (k knowledgeLists) SystemsGet(_ context.Context, _ *gen.Principal, p *gen.SystemsGetParams) (*gen.SystemsGetResult, error) {
	m, err := k.meta(&p.Scope)
	if err != nil {
		return nil, err
	}
	k.a.mu.Lock()
	defer k.a.mu.Unlock()
	repo, err := k.a.repoOf(&p.Scope)
	if err != nil {
		return nil, err
	}
	for _, s := range k.a.demoSystemsOf(repo) {
		if s.row.Key == p.Key {
			out := k.a.page(repo.ID, &s, k.a.w.Manifest.AsOf)
			out.Meta = m
			return out, nil
		}
	}
	return nil, gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found", "not found", false, nil)
}

// DecisionsGet answers a demo decision's page: its options, assumptions, tripwires and what replaced what; any other
// key is not_found.
func (k knowledgeLists) DecisionsGet(_ context.Context, _ *gen.Principal, p *gen.DecisionsGetParams) (*gen.DecisionsGetResult, error) {
	m, err := k.meta(&p.Scope)
	if err != nil {
		return nil, err
	}
	k.a.mu.Lock()
	repo, err := k.a.repoOf(&p.Scope)
	var all []demoDecision
	if err == nil {
		all = k.a.demoDecisionsOf(repo)
	}
	k.a.mu.Unlock()
	if err != nil {
		return nil, err
	}
	byKey := map[string]*demoDecision{}
	for i := range all {
		byKey[all[i].row.Key] = &all[i]
	}
	d := byKey[p.Key]
	if d == nil {
		return nil, gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found", "not found", false, nil)
	}
	ref := func(x *demoDecision) gen.KnowledgeRef {
		return gen.KnowledgeRef{Key: x.row.Key, Title: x.row.Title, Status: x.row.Status}
	}
	out := &gen.DecisionsGetResult{Decision: d.row, Options: append([]gen.DecisionOptionRow{}, d.options...),
		Assumptions: append([]gen.DecisionAssumption{}, d.assumptions...), Supersedes: []gen.KnowledgeRef{}, ReplacedBy: []gen.KnowledgeRef{},
		Tripwires: append([]gen.DecisionTripwire{}, d.tripwires...), Watches: []gen.DecisionWatch{}, Meta: m}
	for _, x := range all {
		if x.row.SupersededBy == p.Key {
			out.Supersedes = append(out.Supersedes, ref(&x))
		}
	}
	seen := map[string]bool{p.Key: true}
	for next := byKey[d.row.SupersededBy]; next != nil && !seen[next.row.Key] && len(out.ReplacedBy) < 10; next = byKey[next.row.SupersededBy] {
		seen[next.row.Key] = true
		out.ReplacedBy = append(out.ReplacedBy, ref(next))
	}
	return out, nil
}

// registerKnowledgeLists binds the five list ops and the two detail ops.
func (a *Area) registerKnowledgeLists(r interface {
	Handle(string, gen.Handler[*gen.Principal])
}) {
	ops := gen.BindKnowledge[*gen.Principal](knowledgeLists{a: a})
	for _, m := range []string{gen.MethodSystemsList, gen.MethodDecisionsList, gen.MethodIdeasList, gen.MethodDirectivesList, gen.MethodStacksList, gen.MethodSystemsGet, gen.MethodDecisionsGet, gen.MethodRefusalsAnalyse, gen.MethodKnowledgeWhatIf} {
		r.Handle(m, ops[m])
	}
}
