package claimev

import "plumb.app/backend/internal/engines/engine"

// State is a claim's verification state (claim_states.state).
type State string

// The states.
const (
	Unevidenced  State = "unevidenced"
	Supported    State = "supported"
	Drifted      State = "drifted"
	Contradicted State = "contradicted"
	Verified     State = "verified"
)

// DepCheck is one lockfile entry of the claim's newest judged verification compared with the snapshot now. The
// adapter does the comparing (it reads files and symbols); this package only decides what it means.
//   - Gone: the file or symbol is missing, the literal is absent where it was recorded, or the fact's value differs.
//   - Changed: still there but its recorded content, signature or body hash differs.
type DepCheck struct {
	Kind          string
	Gone, Changed bool
}

// StateInput is what State reads. Links are the claim's L1 evidence now. Verified is true when a human (judged)
// verification, not superseded, covers the claim (by claim key or the whole document); Deps are its lockfile
// entries.
type StateInput struct {
	Links    []Row
	Verified bool
	Deps     []DepCheck
}

// Result is a state with its basis and the reason in one word, for evidence excerpts and tests.
type Result struct {
	State  State
	Basis  engine.Basis
	Reason string
	// LostDirect is true when a verified claim's recorded dependency is gone: the claim lost direct evidence
	// (§10.6 evidence_broken input).
	LostDirect bool
}

// Decide gives the claim's state. Order: a contradiction (a contradicting evidence row, or a recorded dependency
// that is gone) wins over everything; then, with a verification, drifted if a dependency changed, else verified
// (judged); without one, supported if some direct or structural evidence supports it, else unevidenced. Drift
// against the document's last change (no verification) needs per-file change times and is not decided here
// (decisions/m5-11-evidence-bounds.md).
func Decide(in *StateInput) Result {
	lost := false
	for _, d := range in.Deps {
		if d.Gone {
			lost = true
		}
	}
	for i := range in.Links {
		if in.Links[i].Stance == Contradicts {
			return Result{State: Contradicted, Basis: engine.Observed, Reason: "contradicting evidence", LostDirect: lost && in.Verified}
		}
	}
	if in.Verified {
		if lost {
			return Result{State: Contradicted, Basis: engine.Observed, Reason: "verified dependency gone", LostDirect: true}
		}
		for _, d := range in.Deps {
			if d.Changed {
				return Result{State: Drifted, Basis: engine.Observed, Reason: "verified dependency changed"}
			}
		}
		return Result{State: Verified, Basis: engine.Judged, Reason: "judged verification"}
	}
	direct := false
	supported := false
	for i := range in.Links {
		l := &in.Links[i]
		if l.Stance != Supports || l.Tier == engine.Semantic {
			continue
		}
		supported = true
		if l.Tier == engine.Direct {
			direct = true
		}
	}
	switch {
	case direct:
		return Result{State: Supported, Basis: engine.Observed, Reason: "direct evidence"}
	case supported:
		return Result{State: Supported, Basis: engine.Inferred, Reason: "structural evidence"}
	default:
		return Result{State: Unevidenced, Basis: engine.Observed, Reason: "no evidence"}
	}
}
