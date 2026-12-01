// Package refutation is the pure refutation engine (refutation.match@1 and provenance.refuted_restated@1,
// APP_DESIGN §10.19). It matches the claims of a snapshot against the active human refutations of the ledger:
// exactly by pattern_key, or by equal subject_key with an object token Jaccard of at least MinObjectJaccard
// (subject_object). Paraphrase matches need embeddings and do not exist in M5. A claim that restates a refuted
// inference as asserted gets a finding candidate with a hedge-restoring fix prompt; MatchText applies the same
// matcher to the free texts of propose_change, register_* and report_session.
//
// Pure (P1): no clock, no ledger, store, git or file read. The adapter passes the human ledger rows and the
// injected as_of; revoked refutations (revoked_at set and <= as_of) never match.
package refutation

import (
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/claims"
)

// Match kinds, as stored in claim_refutations.match.
const (
	KindPatternKey    = "pattern_key"
	KindSubjectObject = "subject_object"
)

// Refutation is one human refutation row of the ledger (ledger.refutations).
type Refutation struct {
	ID               string
	Subject          string
	Predicate        string
	Object           string
	PatternKey       string
	SubjectKey       string
	Reason           string
	CorrectStatement string
	// At and RevokedAt are Unix ms; RevokedAt is 0 while the refutation is in force.
	At        int64
	RevokedAt int64
}

// Statement is "subject predicate object" as the human recorded it.
func (r *Refutation) Statement() string {
	return strings.Join(strings.Fields(r.Subject+" "+r.Predicate+" "+r.Object), " ")
}

// Active returns the refutations in force at asOf (Unix ms): those not revoked, or revoked after asOf. The result
// is sorted by id, and a refutation with an empty key has it filled in from its texts.
func Active(refs []Refutation, asOf int64) []Refutation {
	out := make([]Refutation, 0, len(refs))
	for _, r := range refs {
		if r.RevokedAt != 0 && r.RevokedAt <= asOf {
			continue
		}
		if r.SubjectKey == "" {
			r.SubjectKey = claims.SubjectKey(claims.Norm(r.Subject, claims.Agent))
		}
		if r.PatternKey == "" {
			r.PatternKey = claims.PatternKey(claims.Norm(r.Subject, claims.Agent), r.Predicate, claims.Norm(r.Object, claims.Agent))
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Refutation) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Claim is one claim of the snapshot with its SPO split (claims.subject_norm/object_norm) and what the finding
// needs to know about its document.
type Claim struct {
	Doc        string
	Path       string
	ContentOID string
	ClaimKey   string
	Ordinal    int
	Text       string
	Assertion  string // asserted | hedged | speculative
	StartByte  int
	// Subject, Object and PatternKey are the normalised split; all empty when the claim has none.
	Subject, Predicate, Object string
	PatternKey                 string
	// Instruction is true in an agent instruction file; SourceOfTruth when the document's authority label is
	// source_of_truth.
	Instruction   bool
	SourceOfTruth bool
}

// Match says refutation Ref (an index into the refutations given to Match) matches claim Claim.
type Match struct {
	Claim int
	Ref   int
	Kind  string
}

// MinObjectJaccard is the least object token Jaccard of a subject_object match (§10.19).
const MinObjectJaccard = 0.6

// MaxMatchesPerClaim bounds the refutations one claim is linked to.
const MaxMatchesPerClaim = 5

// MatchClaims finds, for every claim with a split, the refutations it matches, ordered by claim index then refutation
// id. refs should come from Active. Work is linear in the claims plus the refutations that share a subject_key.
func MatchClaims(cs []Claim, refs []Refutation) []Match {
	byPattern := map[string][]int{}
	bySubject := map[string][]int{}
	objToks := make([][]string, len(refs))
	for i := range refs {
		byPattern[refs[i].PatternKey] = append(byPattern[refs[i].PatternKey], i)
		bySubject[refs[i].SubjectKey] = append(bySubject[refs[i].SubjectKey], i)
		objToks[i] = strings.Fields(claims.Norm(refs[i].Object, claims.Agent))
	}
	var out []Match
	for ci := range cs {
		c := &cs[ci]
		if c.Subject == "" || c.Object == "" {
			continue
		}
		seen := map[int]bool{}
		n := 0
		for _, ri := range byPattern[c.PatternKey] {
			if c.PatternKey == "" || n == MaxMatchesPerClaim {
				break
			}
			seen[ri] = true
			out = append(out, Match{Claim: ci, Ref: ri, Kind: KindPatternKey})
			n++
		}
		ct := strings.Fields(c.Object)
		for _, ri := range bySubject[claims.SubjectKey(c.Subject)] {
			if seen[ri] || n == MaxMatchesPerClaim {
				continue
			}
			if Jaccard(ct, objToks[ri]) >= MinObjectJaccard {
				out = append(out, Match{Claim: ci, Ref: ri, Kind: KindSubjectObject})
				n++
			}
		}
	}
	return out
}

// Jaccard is |a ∩ b| / |a ∪ b| over the distinct tokens; 0 when both are empty.
func Jaccard(a, b []string) float64 {
	sa := map[string]struct{}{}
	for _, t := range a {
		sa[t] = struct{}{}
	}
	sb := map[string]struct{}{}
	for _, t := range b {
		sb[t] = struct{}{}
	}
	inter := 0
	for t := range sa {
		if _, ok := sb[t]; ok {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}
