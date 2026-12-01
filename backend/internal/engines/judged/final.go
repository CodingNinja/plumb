package judged

// The bases of lifecycle_final: the step of §10.7 that decided.
const (
	BasisOverride       = "override"
	BasisBase           = "lifecycle_base"
	BasisStale          = "stale"
	BasisEvidenceBroken = "evidence_broken"
	BasisDrifted        = "drifted"
	BasisDraft          = "agent_draft"
	BasisActive         = "active"
)

// DraftWindowMs is how long after creation an agent's document is a draft: seven days.
const DraftWindowMs = 7 * 24 * 60 * 60 * 1000

// FinalInput is what lifecycle_final reads about one document.
type FinalInput struct {
	// Base is lifecycle_base and Overrides the document's human lifecycle overrides.
	Base      string
	Overrides []Override
	// Band is the freshness band ("stale", ...) and Validity the validity state ("drifted", ...), both as stored.
	Band, Validity string
	// AgentCreated says an agent created the document; CreatedMs is its creation time in Unix ms, 0 when unknown.
	AgentCreated bool
	CreatedMs    int64
	// HasInbound says another node links to the document; HumanCommitSince says a human commit changed it after it
	// was created.
	HasInbound       bool
	HumanCommitSince bool
	// AsOfMs is the frozen as_of in Unix ms.
	AsOfMs int64
}

// Result is the judged lifecycle, the final one and the basis of the final.
type Result struct {
	Judged, Final, Basis string
}

// DraftCandidate reports whether the draft step could decide: an agent created the document less than seven days
// before as_of and nothing links to it. The adapter looks for a human commit only then.
func DraftCandidate(in *FinalInput) bool {
	return in.AgentCreated && in.CreatedMs != 0 && in.AsOfMs-in.CreatedMs < DraftWindowMs && !in.HasInbound
}

// Resolve returns lifecycle_judged and lifecycle_final with the basis, in the order of §10.7: user override,
// lifecycle_base when not active, needs_review, draft, active.
func Resolve(in *FinalInput) Result {
	j, overridden := Judge(in.Base, in.Overrides)
	r := Result{Judged: j}
	switch {
	case overridden:
		r.Final, r.Basis = j, BasisOverride
	case j != Active:
		r.Final, r.Basis = j, BasisBase
	case in.Band == "stale":
		r.Final, r.Basis = NeedsReview, BasisStale
	case in.Validity == "evidence_broken":
		r.Final, r.Basis = NeedsReview, BasisEvidenceBroken
	case in.Validity == "drifted":
		r.Final, r.Basis = NeedsReview, BasisDrifted
	case DraftCandidate(in) && !in.HumanCommitSince:
		r.Final, r.Basis = Draft, BasisDraft
	default:
		r.Final, r.Basis = Active, BasisActive
	}
	return r
}
