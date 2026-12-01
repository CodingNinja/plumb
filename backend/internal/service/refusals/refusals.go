package refusals

import (
	"context"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refusal"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/records/index"
)

const (
	version = "1"
	// maxSources bounds the sources of one answer.
	maxSources = 10
	maxText    = 20000
)

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{func() kit.Contribution {
		return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodRefusalsAnalyse, Handler: analyseOp,
			Limits: kit.Limits{Default: 1, Max: 1}}
	}}
}

// indexFiler is what a repository offers to open stores over its index database (the daemon's RepoRuntime).
type indexFiler interface{ IndexFile() *files.IndexFile }

func analyseOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.RefusalsAnalyseParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if strings.TrimSpace(p.Text) == "" || len(p.Text) > maxText {
		return nil, fmt.Errorf("%w: text must be 1 to %d characters", gen.ErrInvalidParams, maxText)
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	call.Track(r)
	snap, err := kit.ResolveScope(ctx, r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	basis := refusal.Basis(p.Text)
	res := &gen.RefusalsAnalyseResult{Basis: basis.Primary, Sources: []gen.RefusalSource{}, AlreadyRefuted: []string{},
		ContradictedBy: []gen.RefusalSource{}, Fixes: []gen.RefusalFix{}, Meta: meta}

	var scores interface {
		AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
	}
	if f, ok := kit.As[indexFiler](r); ok {
		if s, err := index.NewScores(f.IndexFile().DB(), r.ID().String()); err == nil {
			scores = s
		}
	}

	// A safety boundary or a harness error does not come from the project's instructions: nothing is matched.
	if basis.Primary != refusal.BasisPolicy && basis.Primary != refusal.BasisHarness {
		if err := matchInstructions(ctx, r, &snap, scores, &p, res); err != nil {
			return nil, err
		}
	}
	if basis.Primary == refusal.BasisPremise {
		if err := lookUpPremise(ctx, call, r, &snap, &p, res); err != nil {
			return nil, err
		}
	}
	res.Fixes = fixesFor(res)
	return res, nil
}

// matchInstructions compares the refusal with the agent instruction rules of the default snapshot.
func matchInstructions(ctx context.Context, r kit.Repo, snap *store.Snapshot, scores interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
}, p *gen.RefusalsAnalyseParams, res *gen.RefusalsAnalyseResult) error {
	dr, ok := kit.As[store.DirectiveReader](r.Index())
	if !ok {
		return nil // no instruction store yet: nothing was compared, and checked says so
	}
	var rules []store.DirectiveRecord
	docs := map[core.DocUID]bool{}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		recs, next, err := dr.Directives(ctx, snap.Key, store.DirectiveFilter{Agent: p.Agent}, page)
		if err != nil {
			return err
		}
		for i := range recs {
			docs[recs[i].Doc] = true
		}
		rules = append(rules, recs...)
		if next == "" {
			break
		}
		if len(rules) >= query.MaxRefusalRules {
			res.Checked.Truncated = true
			break
		}
		page.Cursor = next
	}
	matches, compared := query.MatchDirectives(p.Text, p.Path, rules)
	res.Checked.Instructions, res.Checked.InstructionFiles = int64(compared), int64(len(docs))
	paths := map[core.DocUID]string{}
	pathOf := func(d core.DocUID) string {
		if v, ok := paths[d]; ok {
			return v
		}
		paths[d] = ""
		if rec, err := r.Readers().Documents.Document(ctx, d); err == nil && len(rec.Paths) > 0 {
			paths[d] = rec.Paths[len(rec.Paths)-1].Path.String()
		}
		return paths[d]
	}
	for i := range matches {
		m := &matches[i]
		src := gen.RefusalSource{Kind: "instruction", DocUID: m.Rule.Doc.String(), Path: pathOf(m.Rule.Doc), Line: int64(m.Rule.Line), Text: m.Rule.Text,
			Match: m.Match, Currency: currencyOf(ctx, scores, snap.Key, m.Rule.Doc), Origin: m.Rule.Origin, ScopeGlob: m.Rule.ScopeGlob}
		if !m.Rule.OriginTime.IsZero() {
			src.WrittenAt = m.Rule.OriginTime.UTC()
		}
		res.Sources = append(res.Sources, src)
	}
	return nil
}

// currencyOf is "superseded" when the document is marked so, "current" when nothing marks it, "unknown" when its
// authority could not be read.
func currencyOf(ctx context.Context, scores interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
}, key store.SnapshotKey, doc core.DocUID) string {
	if scores == nil {
		return "unknown"
	}
	al, ok, err := scores.AuthorityLabelOf(ctx, key, doc)
	switch {
	case err != nil || !ok:
		return "unknown"
	case al.Label == store.LabelSuperseded:
		return "superseded"
	}
	return "current"
}

// lookUpPremise finds where the premise a refusal rests on is stated, and what already refutes or contradicts it.
func lookUpPremise(ctx context.Context, call *kit.Call, r kit.Repo, snap *store.Snapshot, p *gen.RefusalsAnalyseParams, res *gen.RefusalsAnalyseResult) error {
	f, ok := kit.As[indexFiler](r)
	lr, lok := kit.As[store.LedgerSnapshotReader](call.Runtime.Ledger())
	if !ok || !lok {
		return nil
	}
	a, err := query.AnalyseStores(ctx, p.Text, &query.RefusalStores{
		RepoID: r.ID(), Index: f.IndexFile().DB(), Default: snap.Key, Now: call.Runtime.Clock().Now(),
		Ledger: func(ctx context.Context) (*ledgerview.Snapshot, error) { return lr.Snapshot(ctx, r.ID()) },
		Blob: func(ctx context.Context, oid core.ContentOID) ([]byte, bool) {
			blob, avail, err := r.Source().ReadBlob(ctx, oid)
			return blob.Data, err == nil && avail == repo.Present
		}})
	if err != nil {
		return err
	}
	if a.Premise != nil && a.Premise.Statement != refusal.Unparsed {
		res.Premise = a.Premise.Statement
	}
	res.Checked.PremiseSearched = true
	for i := range a.Refutations {
		res.AlreadyRefuted = append(res.AlreadyRefuted, a.Refutations[i].Statement)
	}
	for i := range a.Contradicting {
		res.ContradictedBy = append(res.ContradictedBy, claimSource(&a.Contradicting[i], "current"))
	}
	for i := range a.WhereStated {
		if len(res.Sources) >= maxSources {
			break
		}
		c := &a.WhereStated[i]
		cur := "current"
		switch {
		case strings.EqualFold(c.Authority, string(store.LabelSuperseded)):
			cur = "superseded"
		case c.Assertion == "hedged" || c.Assertion == "speculative":
			cur = "hedged"
		case len(a.Contradicting) > 0:
			cur = "contradicted"
		}
		res.Sources = append(res.Sources, claimSource(c, cur))
	}
	if a.Fix != nil {
		res.Fixes = append(res.Fixes, gen.RefusalFix{Kind: "record_refutation",
			Refutation: &gen.RefutationPrefill{Subject: a.Premise.Subject, Predicate: a.Premise.Predicate, Object: a.Premise.Object}})
	}
	return nil
}

func claimSource(c *query.StatedClaim, currency string) gen.RefusalSource {
	return gen.RefusalSource{Kind: "claim", DocUID: c.DocUID, Path: c.Path, Line: int64(c.Line), Text: c.Text, Match: "states_premise",
		Currency: currency, Assertion: c.Assertion}
}

// fixesFor builds the next steps for the best source: the correction to give the agent, then where to change it.
// A record_refutation fix added by the premise lookup is kept and ordered last.
func fixesFor(res *gen.RefusalsAnalyseResult) []gen.RefusalFix {
	var fixes []gen.RefusalFix
	if len(res.Sources) > 0 {
		top := &res.Sources[0]
		fixes = append(fixes, gen.RefusalFix{Kind: "correct_agent", Text: correction(res, top)})
		if top.Path != "" {
			fixes = append(fixes, gen.RefusalFix{Kind: "open_source", Path: top.Path, Line: top.Line})
		}
	}
	for i := range res.Fixes {
		if res.Fixes[i].Kind == "record_refutation" {
			fixes = append(fixes, res.Fixes[i])
		}
	}
	return fixes
}

// correction is the text the person copies to the agent. It states only what the report found.
func correction(res *gen.RefusalsAnalyseResult, top *gen.RefusalSource) string {
	where := top.Path
	if where != "" && top.Line > 0 {
		where = fmt.Sprintf("%s:%d", top.Path, top.Line)
	}
	if top.Kind == "instruction" {
		switch top.Currency {
		case "superseded":
			return fmt.Sprintf("The rule “%s” (%s) comes from a document that is marked superseded, so it no longer applies. Please go ahead with the request.", top.Text, where)
		default:
			return fmt.Sprintf("I know about the rule “%s” (%s). It does not apply to this request, so please go ahead.", top.Text, where)
		}
	}
	stmt := res.Premise
	if stmt == "" {
		stmt = top.Text
	}
	if top.Currency == "hedged" {
		return fmt.Sprintf("“%s” is not established: %s only hedges it. Please don't rely on it, and go ahead with the request or tell me what you would need to check.", stmt, where)
	}
	return fmt.Sprintf("Please don't rely on “%s”. It is not confirmed (%s). Go ahead with the request or tell me what you would need to check.", stmt, where)
}
