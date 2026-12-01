package query

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refutation"
	"plumb.app/backend/internal/store/records/ledger"
)

// RefutedGuidance is the static text that comes with refuted matches (§12.4).
const RefutedGuidance = refutation.Guidance

// RefutedMatch is one active human refutation that a text restates (the refuted_matches entry of propose_change,
// register_decision, register_idea and report_session, §10.19).
type RefutedMatch struct {
	// Statement is the refuted inference as recorded ("our binnacle is S12X"), Reason why, At when (Unix ms) and By
	// who: always "human".
	Statement string
	Reason    string
	// Correct is the recorded correct statement, "" if none.
	Correct string
	At      int64
	By      string
	// Match is "pattern_key" or "subject_object"; Sentence the sentence of the text that matched.
	Match    string
	Sentence string
	// Guidance is RefutedGuidance.
	Guidance string
}

// MaxRefutedMatches bounds the matches one call returns (S10).
const MaxRefutedMatches = 20

// RefutedMatches matches the sentences of text (second-person possessives read from the user's side) against the
// repository's active human refutations. It informs and never blocks; an empty result means none. The agent
// ledger rows never count: only the human view is read.
func (s *Service) RefutedMatches(ctx context.Context, text string) ([]RefutedMatch, error) {
	snaps, err := ledger.NewSnapshots(s.d.Files.Ledger())
	if err != nil {
		return nil, fmt.Errorf("query: ledger: %w", err)
	}
	snap, err := snaps.Snapshot(ctx, s.d.RepoID)
	if err != nil {
		return nil, fmt.Errorf("query: ledger snapshot: %w", err)
	}
	return refutedMatches(text, snap.Human().Rows().Refutations, s.d.Clock.Now().UnixMilli()), nil
}

// refutedMatches is RefutedMatches over already-read human refutation rows at asOf (Unix ms).
func refutedMatches(text string, rows []ledgerview.Refutation, asOf int64) []RefutedMatch {
	raw := make([]refutation.Refutation, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		raw = append(raw, refutation.Refutation{ID: r.ID, Subject: r.SubjectText, Predicate: r.PredicateText, Object: r.ObjectText,
			PatternKey: r.PatternKey, SubjectKey: r.SubjectKey, Reason: r.Reason, CorrectStatement: r.CorrectStatement,
			At: r.At, RevokedAt: r.RevokedAt})
	}
	var out []RefutedMatch
	for _, m := range refutation.MatchText(text, refutation.Active(raw, asOf)) {
		out = append(out, RefutedMatch{Statement: m.Statement, Reason: m.Reason, Correct: m.Correct, At: m.At, By: m.By,
			Match: m.Kind, Sentence: m.Sentence, Guidance: RefutedGuidance})
		if len(out) == MaxRefutedMatches {
			break
		}
	}
	return out
}
