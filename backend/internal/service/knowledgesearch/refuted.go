package knowledgesearch

import (
	"context"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/refutation"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
)

// maxNonFact is the longest known_non_fact a hit carries (the catalogue's limit).
const maxNonFact = 500

// markRefuted sets refuted and known_non_fact on the hits whose text restates something a person recorded as not
// true (the human refutations of the repository's ledger, matched the way propose_change matches them). It informs
// and never drops a hit. A repository with no ledger or no refutations leaves the hits as they are; a ledger that
// cannot be read is logged and leaves them as they are too.
func markRefuted(ctx context.Context, call *kit.Call, t *knowledge.Target, hits []gen.KnowledgeSearchHit) {
	if len(hits) == 0 {
		return
	}
	lr, ok := kit.As[store.LedgerSnapshotReader](call.Runtime.Ledger())
	if !ok {
		return
	}
	snap, err := lr.Snapshot(ctx, t.Repo.ID())
	if err != nil {
		call.Log.WarnContext(ctx, "knowledgesearch: refutation check failed", "err", err)
		return
	}
	rows := snap.Human().Rows().Refutations
	if len(rows) == 0 {
		return
	}
	raw := make([]refutation.Refutation, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		raw = append(raw, refutation.Refutation{ID: r.ID, Subject: r.SubjectText, Predicate: r.PredicateText, Object: r.ObjectText,
			PatternKey: r.PatternKey, SubjectKey: r.SubjectKey, Reason: r.Reason, CorrectStatement: r.CorrectStatement,
			At: r.At, RevokedAt: r.RevokedAt})
	}
	active := refutation.Active(raw, call.Runtime.Clock().Now().UnixMilli())
	if len(active) == 0 {
		return
	}
	for i := range hits {
		h := &hits[i]
		if h.Kind != gen.KnowledgeResultKindSection {
			continue // a name is not a statement
		}
		if ms := refutation.MatchText(h.Snippet, active); len(ms) > 0 {
			h.Refuted = true
			h.KnownNonFact = clip(knowledge.Clean(ms[0].Statement), maxNonFact)
		}
	}
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}
