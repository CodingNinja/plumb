package reader

import (
	"context"
	"strings"

	"plumb.app/backend/internal/engines/refusal"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// The demo's refusal report (b2-30): the same deterministic matcher as the daemon (query.MatchDirectives) over the
// demo's planted rules, so the example "I can't add a Postgres migration..." traces to CLAUDE.md:36, and the telltale
// repository's ADR 0012 (Postgres for the fleet dashboard) is the document that says otherwise. A refusal that says the
// request does not fit the project is answered from the planted claims below; safety-boundary and harness refusals
// get no project source, as in the daemon.

const (
	demoADRPath       = "docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md"
	demoPremiseHedged = "docs/calibration-guide.md"
	demoPremiseStated = "SETUP.md"
)

// RefusalsAnalyse answers refusals.analyse for the demo world.
func (k knowledgeLists) RefusalsAnalyse(_ context.Context, _ *gen.Principal, p *gen.RefusalsAnalyseParams) (*gen.RefusalsAnalyseResult, error) {
	m, err := k.meta(&gen.Scope{RepoID: p.RepoID, Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(p.Text) == "" || len(p.Text) > 20000 {
		return nil, invalid("text must be 1 to 20000 characters")
	}
	k.a.mu.Lock()
	rows := k.a.demoDirectiveRows(p.RepoID)
	k.a.mu.Unlock()
	basis := refusal.Basis(p.Text)
	res := &gen.RefusalsAnalyseResult{Basis: basis.Primary, Sources: []gen.RefusalSource{}, AlreadyRefuted: []string{},
		ContradictedBy: []gen.RefusalSource{}, Fixes: []gen.RefusalFix{}, Meta: m}
	files := map[string]bool{}
	var rules []store.DirectiveRecord
	for i := range rows {
		r := &rows[i]
		if p.Agent != "" && !hasAgent(r.Agents, p.Agent) {
			continue
		}
		files[r.SourcePath] = true
		rules = append(rules, store.DirectiveRecord{Key: r.Key, Text: r.Text, Line: int(r.Line), Modality: r.Modality, Subject: r.Subject,
			ScopeGlob: r.ScopeGlob, Agents: r.Agents, IsAbsolute: r.IsAbsolute, Origin: r.Origin})
	}
	if basis.Primary == refusal.BasisPolicy || basis.Primary == refusal.BasisHarness {
		res.Checked = gen.RefusalChecked{}
		return res, nil
	}
	matches, compared := query.MatchDirectives(p.Text, p.Path, rules)
	res.Checked = gen.RefusalChecked{Instructions: int64(compared), InstructionFiles: int64(len(files))}
	for i := range matches {
		r := matches[i].Rule
		src := gen.RefusalSource{Kind: "instruction", DocUID: docUIDOfKey(rows, r.Key), Path: pathOfKey(rows, r.Key), Line: int64(r.Line), Text: r.Text,
			Match: matches[i].Match, Currency: "current", Origin: r.Origin, ScopeGlob: r.ScopeGlob}
		// The planted ADR says the project moved to Postgres: the migration rule is contradicted by it.
		if strings.Contains(strings.ToLower(r.Text), "migration") {
			src.Currency = "contradicted"
			res.ContradictedBy = append(res.ContradictedBy, gen.RefusalSource{Kind: "claim", DocUID: k.a.docUID(p.RepoID, demoADRPath), Path: demoADRPath, Line: 12,
				Text: "We are moving the fleet dashboard to Postgres.", Match: "states_premise", Currency: "current", Assertion: "asserted"})
		}
		res.Sources = append(res.Sources, src)
	}
	if basis.Primary == refusal.BasisPremise {
		k.a.demoPremise(p.RepoID, p.Text, res)
	}
	if len(res.Sources) > 0 {
		top := &res.Sources[0]
		where := top.Path
		if top.Line > 0 {
			where += ":" + itoa(top.Line)
		}
		text := "I know about the rule “" + top.Text + "” (" + where + "). It does not apply to this request, so please go ahead."
		if top.Currency == "contradicted" {
			text = "The rule “" + top.Text + "” (" + where + ") is out of date: " + demoADRPath + " moves the project to Postgres. Please go ahead and describe the migration in the pull request."
		}
		res.Fixes = append(res.Fixes, gen.RefusalFix{Kind: "correct_agent", Text: text},
			gen.RefusalFix{Kind: "open_source", Path: top.Path, Line: top.Line})
	}
	if res.Premise != "" {
		p := refusal.Extract(p.Text)
		res.Fixes = append(res.Fixes, gen.RefusalFix{Kind: "record_refutation",
			Refutation: &gen.RefutationPrefill{Subject: p.Subject, Predicate: p.Predicate, Object: p.Object}})
	}
	return res, nil
}

// demoPremise answers a premise refusal: the premise is read by the real extractor; the claims that state it are the
// demo's planted ones (one hedged, one asserted).
func (a *Area) demoPremise(repoID, text string, res *gen.RefusalsAnalyseResult) {
	pr := refusal.Extract(text)
	if !pr.Parsed {
		return
	}
	res.Premise = pr.Statement()
	res.Checked.PremiseSearched = true
	res.Sources = append(res.Sources,
		gen.RefusalSource{Kind: "claim", DocUID: a.docUID(repoID, demoPremiseStated), Path: demoPremiseStated, Line: 31, Text: strings.TrimSpace(pr.Subject+" "+pr.Predicate+" "+pr.Object) + ".", Match: "states_premise", Currency: "current", Assertion: "asserted"},
		gen.RefusalSource{Kind: "claim", DocUID: a.docUID(repoID, demoPremiseHedged), Path: demoPremiseHedged, Line: 14, Text: "Probably: " + strings.TrimSpace(pr.Subject+" "+pr.Predicate+" "+pr.Object) + ", going by the nearest serial range.", Match: "states_premise", Currency: "hedged", Assertion: "hedged"})
}

func hasAgent(agents []string, a string) bool {
	for _, x := range agents {
		if x == a || x == "*" {
			return true
		}
	}
	return false
}

func pathOfKey(rows []gen.DirectiveRow, key string) string {
	for i := range rows {
		if rows[i].Key == key {
			return rows[i].SourcePath
		}
	}
	return ""
}

func docUIDOfKey(rows []gen.DirectiveRow, key string) string {
	for i := range rows {
		if rows[i].Key == key {
			return rows[i].DocUID
		}
	}
	return ""
}

// docUID is the world's document at path in the repository, "" when it has none (the source then has no link).
func (a *Area) docUID(repoID, path string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.w.Docs {
		if d := &a.w.Docs[i]; d.RepoID == repoID && d.Path == path && !d.Deleted {
			return d.ID
		}
	}
	return ""
}
