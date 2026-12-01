package knowledge

import (
	"context"
	"strings"

	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// priorGuidance is the static guidance of every prior match (§12.4): it informs, never blocks.
const priorGuidance = "This was turned down or set aside before. If you proceed, say what changed since then and cite its key; " +
	"if nothing changed, follow the earlier reasoning."

func checkPriorOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeCheckPriorDecisionsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	dr, ok := decisionsOf(t.Repo)
	if !ok {
		return nil, notBuilt("decisions")
	}
	text := strings.TrimSpace(p.Proposal + " " + strings.Join(p.Dependencies, " "))
	matches, truncated, err := query.CheckPriorOver(ctx, dr, t.Snapshot.Key, text, p.Paths)
	if err != nil {
		return nil, err
	}
	res := &gen.KnowledgeCheckPriorResult{
		Index: Envelope(&t), Trust: gen.TrustNotice, PriorMatches: []gen.KnowledgePriorMatch{},
		NoneFound: len(matches) == 0, Truncated: truncated,
	}
	for i := range matches {
		res.PriorMatches = append(res.PriorMatches, priorMatchOf(&matches[i]))
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

func priorMatchOf(m *query.PriorMatch) gen.KnowledgePriorMatch {
	out := gen.KnowledgePriorMatch{
		Kind: m.Kind, ID: m.Key, Status: m.Status, Title: Clean(m.Title), Similarity: min(max(m.Score, 0), 1),
		OriginalReasoning: Clean(m.Reasoning), RevisitCondition: Clean(m.RevisitWhen), TripwireHit: Clean(m.Tripwire),
		MatchBasis: m.MatchBasis, Guidance: priorGuidance, Sources: []gen.KnowledgeSource{},
	}
	for _, a := range m.Alternatives {
		if t := Clean(a.Title); t != "" {
			out.Alternatives = append(out.Alternatives, gen.KnowledgeDecisionOption{Title: t, Outcome: a.Outcome, Reason: Clean(a.Reason)})
		}
	}
	for _, s := range m.Sources {
		src := gen.KnowledgeSource{Line: int64(s.Line), Commit: s.Commit}
		if SafePath(s.Path) {
			src.Path = s.Path
		}
		if !s.Date.IsZero() {
			src.Date = s.Date.UTC()
		}
		out.Sources = append(out.Sources, src)
	}
	return out
}
