package authority

import (
	"math"
	"path"
	"strconv"
	"strings"
)

// Override is a ledger override the formula reads: whether it exists and when the human made it (Unix ms UTC).
type Override struct {
	Present bool
	AtMs    int64
}

// Input is everything the score of one document reads.
type Input struct {
	// Path is the repository path; its directory names drive the path terms.
	Path string
	// Status is the frontmatter status, "" when the document has none.
	Status string
	// RootLinked is true when a root document links to this one.
	RootLinked bool
	// Inbound is the number of distinct other documents linking here.
	Inbound int
	// Validity is doc_scores.validity ("" counts as unknown).
	Validity string
	// FamilyLoser is true when the document loses within a version family.
	FamilyLoser bool
	// HumanLastChange is true when the last content change has no agent attribution.
	HumanLastChange bool
	// Freshness is the freshness score; nil when freshness does not apply (exempt or unknown).
	Freshness *int
	// Intent, Stance and LifecycleBase are the L1 classification (never lifecycle_final, §8.6).
	Intent, Stance, LifecycleBase string
	// LastChangeMs is when the document last changed in the repository (Unix ms UTC); a repository declaration
	// (the frontmatter status) is as recent as that change.
	LastChangeMs int64
	// Pin is the ledger's authority_pin ("" none) and PinAtMs when it was made.
	Pin     string
	PinAtMs int64
	// Superseded is a ledger supersession override of this document (it was superseded by, or is superseded by, a
	// document the human named).
	Superseded Override
}

// Term is one named part of the score. Points is the signed change the term made (rounded to two decimals), Detail
// says why in words.
type Term struct {
	Name   string  `json:"name"`
	Points float64 `json:"points"`
	Detail string  `json:"detail"`
}

// Result is the score and its explanation.
type Result struct {
	A     int    `json:"score"`
	Terms []Term `json:"terms"`
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// Score computes A and the explanation for one document (§10.7). The terms are listed in formula order; the caps,
// the gate, the pins and the clamp appear as terms whose points are the change they made, and a term that does not
// apply is omitted (the base and the clamp are always listed).
func Score(in *Input) Result {
	a := float64(Base)
	terms := []Term{{Name: TermBase, Points: Base, Detail: "every document starts here"}}
	add := func(name string, pts float64, detail string) {
		a += pts
		terms = append(terms, Term{Name: name, Points: round2(pts), Detail: detail})
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	switch {
	case positiveStatus[status]:
		add(TermStatus, StatusPoints, "frontmatter status "+status)
	case negativeStatus[status]:
		add(TermStatus, -StatusPoints, "frontmatter status "+status)
	}
	if in.RootLinked {
		add(TermRootLinked, RootLinkedPoints, "linked from a root document")
	}
	if in.Inbound > 0 {
		add(TermInbound, math.Min(InboundMax, InboundFactor*math.Log2(1+float64(in.Inbound))), pluralLinks(in.Inbound))
	}
	switch in.Validity {
	case "verified_current":
		add(TermValidity, ValidityVerified, "validity verified_current")
	case "drifted":
		add(TermValidity, ValidityDrifted, "validity drifted")
	case "evidence_broken":
		add(TermValidity, ValidityBroken, "validity evidence_broken")
	}
	switch dir := dirSegments(in.Path); {
	case anyIn(dir, archiveDirs):
		add(TermPath, ArchivePenalty, "path in an archive directory")
	case anyIn(dir, scratchDirs):
		add(TermPath, ScratchPenalty, "path in a scratch directory")
	}
	if in.FamilyLoser {
		add(TermFamilyLoser, FamilyLoserPenalty, "another version of this document is the family's winner")
	}
	if in.HumanLastChange {
		add(TermHumanChange, HumanChangePoints, "the last content change was made by a human")
	}
	if in.Freshness != nil {
		add(TermFreshness, float64(*in.Freshness-FreshnessCenter)/FreshnessDivisor, "freshness score "+strconv.Itoa(*in.Freshness))
	}
	capTo := func(name string, limit int, detail string) {
		if a > float64(limit) {
			add(name, float64(limit)-a, detail)
		}
	}
	if !gateIntents[in.Intent] || in.Stance != "current" {
		capTo(TermGate, GateCap, "intent "+in.Intent+", stance "+in.Stance+": cannot be a Source of truth")
	}
	if cappedBases[in.LifecycleBase] {
		capTo(TermLifecycleCap, LifecycleCap, "lifecycle "+in.LifecycleBase)
	}
	if ledgerWins(in.Superseded, in) {
		capTo(TermSupersededCap, LifecycleCap, "superseded by a ledger override")
	}
	if in.Pin == PinKindSourceOfTruth || in.Pin == PinKindNotAuthoritative {
		if ledgerWins(Override{Present: true, AtMs: in.PinAtMs}, in) {
			target := float64(PinSourceOfTruth)
			if in.Pin == PinKindNotAuthoritative {
				target = PinNotAuthoritative
			}
			add(TermPin, target-a, "pinned "+in.Pin+" in the ledger")
		} else {
			terms = append(terms, Term{Name: TermPin, Detail: "pin " + in.Pin + " " + OverriddenByRepo})
		}
	}
	final := int(math.Round(math.Max(Min, math.Min(Max, a))))
	if a < Min || a > Max {
		terms = append(terms, Term{Name: TermClamp, Points: round2(float64(final) - a), Detail: "clamped to 0..100"})
	}
	return Result{A: final, Terms: terms}
}

// ledgerWins implements P2 (§10.7): repository declarations beat ledger overrides, which beat inference. A ledger
// override applies unless the repository declared a status after the human made it. An absent override never wins.
func ledgerWins(o Override, in *Input) bool {
	if !o.Present {
		return false
	}
	return strings.TrimSpace(in.Status) == "" || in.LastChangeMs <= o.AtMs
}

func dirSegments(p string) []string {
	d := path.Dir(strings.ToLower(p))
	if d == "." || d == "/" {
		return nil
	}
	return strings.Split(d, "/")
}

func anyIn(segs []string, set map[string]bool) bool {
	for _, s := range segs {
		if set[s] {
			return true
		}
	}
	return false
}

func pluralLinks(n int) string {
	if n == 1 {
		return "1 inbound document link"
	}
	return strconv.Itoa(n) + " inbound document links"
}
