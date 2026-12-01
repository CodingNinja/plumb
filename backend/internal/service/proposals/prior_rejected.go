package proposals

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"plumb.app/backend/internal/engines/prior"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/knowledge"
)

// kindRejectedProposal is the prior-match kind for a proposal a person turned down (§12.4: reject reason -> prior_matches).
const kindRejectedProposal = "rejected_proposal"

// maxRejectedLookups bounds how many recent rejected rows are compared; maxRejectedMatches bounds what is returned.
const (
	maxRejectedLookups = 300
	maxRejectedMatches = 3
	maxReasonRunes     = 600
)

// rejectedMatches finds proposals of this repository a person rejected whose title is similar to the one now
// proposed (title and text), or that targeted one of the same paths. The reason is the person's text: it is
// cleaned and returned as data (original_reasoning), never as an instruction.
func (l ledgerDB) rejectedMatches(ctx context.Context, repoID, title, text string, paths []string) ([]gen.KnowledgePriorMatch, error) {
	rows, err := l.db.Readers().QueryContext(ctx, `SELECT id, COALESCE(target_path, ''), payload, decided_at,
		COALESCE(decision_reason, '') FROM proposals WHERE repo_id = ? AND status = 'rejected' AND undone_at IS NULL
		AND kind IN (?, ?) ORDER BY decided_at DESC LIMIT ?`, repoID, string(gen.ProposalKindChange),
		string(gen.ProposalKindDecision), maxRejectedLookups)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	want := prior.Tokens(title + " " + text)
	type hit struct {
		m  gen.KnowledgePriorMatch
		at int64
	}
	var hits []hit
	for rows.Next() {
		var id, target, raw, reason string
		var decided sql.NullInt64
		if err := rows.Scan(&id, &target, &raw, &decided, &reason); err != nil {
			return nil, err
		}
		var p payload
		if json.Unmarshal([]byte(raw), &p) != nil {
			continue
		}
		score, basis := rejectedScore(&p, target, want, paths)
		if score == 0 {
			continue
		}
		when := ""
		if decided.Valid {
			when = " on " + time.UnixMilli(decided.Int64).UTC().Format("2006-01-02")
		}
		reason = knowledge.Clean(strings.TrimSpace(reason))
		if r := []rune(reason); len(r) > maxReasonRunes {
			reason = string(r[:maxReasonRunes]) + "…"
		}
		guidance := "A person rejected this earlier proposal" + when + "."
		if reason == "" {
			guidance += " They gave no reason."
		}
		guidance += " If you propose it again, say what changed since then; if nothing changed, leave it."
		hits = append(hits, hit{at: decided.Int64, m: gen.KnowledgePriorMatch{
			Kind: kindRejectedProposal, ID: id, Status: "rejected", Title: knowledge.Clean(p.Title),
			Similarity: score, OriginalReasoning: reason, MatchBasis: basis, Guidance: guidance,
			Sources: []gen.KnowledgeSource{},
		}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].m.Similarity != hits[j].m.Similarity {
			return hits[i].m.Similarity > hits[j].m.Similarity
		}
		return hits[i].at > hits[j].at
	})
	out := []gen.KnowledgePriorMatch{}
	for i := range hits {
		if len(out) == maxRejectedMatches {
			break
		}
		out = append(out, hits[i].m)
	}
	return out, nil
}

// rejectedScore is 0 for no match, else a similarity in (0,1]: the share of the rejected title's terms found in
// the new text (at least two terms, or the whole of a one-word title), or a fixed 0.6 for the same path.
func rejectedScore(p *payload, target string, want []string, paths []string) (float64, string) {
	have := prior.Tokens(p.Title)
	inter := 0
	for _, t := range slices.Compact(slices.Sorted(slices.Values(have))) {
		if slices.Contains(want, t) {
			inter++
		}
	}
	titleScore := 0.0
	if n := len(slices.Compact(slices.Sorted(slices.Values(have)))); n > 0 && (inter >= 2 || (n == 1 && inter == 1)) {
		titleScore = float64(inter) / float64(n)
	}
	// A "Change to <path>" title carries no meaning of its own; only the path counts for those.
	if strings.HasPrefix(p.Title, "Change to ") {
		titleScore = 0
	}
	pathScore := 0.0
	if target != "" && slices.Contains(paths, target) {
		pathScore = 0.6
	}
	switch {
	case titleScore >= 0.6 && titleScore >= pathScore:
		return min(titleScore, 1), "similar title to a rejected proposal"
	case pathScore > 0:
		return pathScore, "same file as a rejected proposal"
	}
	return 0, ""
}

// priorWithRejected is prior plus the rejected proposals that match (listed first: a person said no to them).
func (s *submission) priorWithRejected(ctx context.Context, repoID, title, text string, paths []string) []gen.KnowledgePriorMatch {
	rej, err := s.l.rejectedMatches(ctx, repoID, title, text, paths)
	if err != nil {
		s.call.Log.WarnContext(ctx, "proposals: rejected-proposal lookup failed", "err", fmt.Sprint(err))
	}
	return append(rej, s.prior(ctx, text, paths)...)
}
