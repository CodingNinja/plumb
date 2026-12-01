package refusal

import (
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/claimrules"
)

// Stated is one claim that states the premise ("where stated"), with its normalised split. The adapter fills
// Claim from the claim store (authority label, state, creation time as claimrules.Claim documents).
type Stated struct {
	Claim claimrules.Claim
	// Subject, Predicate and Object are the claim's normalised split.
	Subject, Predicate, Object string
	// Proxy is true when the claim's epistemic label marks it as a proxy or inference (it counts as hedged).
	Proxy bool
}

// WeakestLink returns the index of the strongest-asserted claim whose origins are all hedged or proxy: an asserted
// claim that claimrules.Escalation finds to state as fact what a claim of another document hedged, while no claim
// of another document that it could have come from is asserted. Claims of one premise share their subject by
// construction, so the subject test of the escalation reads their normalised split (the object is the one
// checkable token). Among several, the document with the higher authority, then the smaller path and ordinal.
// ok is false when there is none. At most MaxStated claims are read, in the order given.
func WeakestLink(st []Stated) (int, bool) {
	if len(st) > MaxStated {
		st = st[:MaxStated]
	}
	var origins, later []int
	for i := range st {
		switch c := &st[i].Claim; {
		case c.Assertion == claimrules.AssertAsserted && !st[i].Proxy:
			later = append(later, i)
		case c.Assertion == claimrules.AssertHedged, c.Assertion == claimrules.AssertSpeculative, st[i].Proxy:
			origins = append(origins, i)
		}
	}
	best := -1
	for _, li := range later {
		l := normalised(&st[li])
		var pairs []claimrules.Pair
		for _, oi := range origins {
			if st[oi].Claim.Doc == st[li].Claim.Doc {
				continue
			}
			o := normalised(&st[oi])
			if o.Assertion == claimrules.AssertAsserted {
				o.Assertion = claimrules.AssertHedged // a proxy-labelled claim is an inference
			}
			pairs = append(pairs, claimrules.Pair{Origin: o, Later: l})
		}
		if !slices.Contains(claimrules.Escalation(pairs), true) || assertedElsewhere(st, later, li) {
			continue
		}
		if best < 0 || stronger(&st[li], &st[best]) {
			best = li
		}
	}
	return best, best >= 0
}

// assertedElsewhere is true when another document asserts the premise too: then the claim has an asserted origin
// and is not the weakest link.
func assertedElsewhere(st []Stated, later []int, li int) bool {
	for _, j := range later {
		if j != li && st[j].Claim.Doc != st[li].Claim.Doc && st[j].Claim.CreatedMs > 0 && st[li].Claim.CreatedMs > 0 &&
			st[j].Claim.CreatedMs < st[li].Claim.CreatedMs {
			return true
		}
	}
	return false
}

// normalised is the claim with its text replaced by its split and its token by the object, so that claims of one
// premise have the same masked words and share a token.
func normalised(s *Stated) claimrules.Claim {
	c := s.Claim
	c.Text = strings.Join([]string{s.Subject, s.Predicate, "#"}, " ")
	c.Tokens = []claimrules.Token{{Kind: "identifier", Value: s.Object}}
	return c
}

func authority(l string) int {
	switch l {
	case claimrules.LabelSourceOfTruth:
		return 2
	case claimrules.LabelCurrent:
		return 1
	}
	return 0
}

func stronger(a, b *Stated) bool {
	if x, y := authority(a.Claim.Authority), authority(b.Claim.Authority); x != y {
		return x > y
	}
	if a.Claim.Path != b.Claim.Path {
		return a.Claim.Path < b.Claim.Path
	}
	return a.Claim.Ordinal < b.Claim.Ordinal
}
