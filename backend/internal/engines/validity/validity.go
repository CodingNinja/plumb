package validity

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
)

// State is the validity of one document (doc_scores.validity).
type State string

// The states this engine produces.
const (
	VerifiedCurrent State = "verified_current"
	Drifted         State = "drifted"
	EvidenceBroken  State = "evidence_broken"
	Unknown         State = "unknown"
)

// Status is the outcome of comparing one lockfile entry with the snapshot.
type Status string

// The entry outcomes. Unchecked is an entry the snapshot cannot answer (a symbol of a file whose symbols were never
// extracted, a literal in a file whose bytes are not readable, an entry kind without a comparable value): it is
// never reported as a match or as drift.
const (
	Match     Status = "match"
	Mismatch  Status = "mismatch"
	Missing   Status = "missing"
	Unchecked Status = "unchecked"
)

// Rule names the explanation's "rule".
const Rule = "validity@2"

// MaxDetail bounds the text of one entry's detail in the explanation.
const MaxDetail = 200

// Entry is one lockfile entry after the adapter compared it with the snapshot.
type Entry struct {
	Ordinal int
	// Kind is the entry's dep_kind (file, symbol, doc, literal, config_key, api_op, dependency, fact).
	Kind string
	// Label is what a person sees: a path, a symbol, a quoted literal, a fact key.
	Label  string
	Direct bool
	Status Status
	// Detail says what changed ("blob changed", "signature changed", "value 18 -> 22").
	Detail string
}

// Gone is a direct dependency that no longer resolves: a refs edge or link whose target the snapshot no longer has.
type Gone struct {
	Kind  string // file | symbol
	Label string
	Path  string // the document line that references it
	Line  int
}

// Input is everything Evaluate reads about one document.
type Input struct {
	// Verification is the newest human, judged verification whose commit is an ancestor of the tip; nil when none.
	Verification *Verification
	// Entries are its lockfile entries compared with the snapshot, in ordinal order.
	Entries []Entry
	// Gone are the document's direct dependencies that no longer resolve, whether or not it was verified.
	Gone []Gone
	// NotBuilt are the path and symbol mentions that resolve to nothing and that history never saw deleted: things
	// the document names that are not built yet. They are listed in the explanation and never affect the state.
	NotBuilt []Gone
	// LostClaims are the keys of claims that lost all their direct evidence. M5's claim states fill it; until then
	// the adapter leaves it empty.
	LostClaims []string
}

// Verification identifies the verification an Input applies.
type Verification struct {
	ID     string
	Commit string
	AtMs   int64
}

// Result is the state, a one-line reason and the explanation JSON (stored under "validity").
type Result struct {
	State       State
	Reason      string
	Explanation []byte
}

type explEntry struct {
	Ordinal int    `json:"ordinal"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Tier    string `json:"tier"`
	Change  string `json:"change"`
	Detail  string `json:"detail,omitempty"`
}

type explGone struct {
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Source string `json:"source"`
	Path   string `json:"path,omitempty"`
	Line   int    `json:"line,omitempty"`
}

type explVerification struct {
	ID      string `json:"id"`
	Commit  string `json:"commit"`
	AtMs    int64  `json:"at_ms"`
	Entries int    `json:"entries"`
}

type explanation struct {
	Rule         string            `json:"rule"`
	State        State             `json:"state"`
	Reason       string            `json:"reason"`
	Verification *explVerification `json:"verification,omitempty"`
	Mismatches   []explEntry       `json:"mismatches,omitempty"`
	Missing      []explGone        `json:"missing,omitempty"`
	NotBuilt     []explGone        `json:"not_built,omitempty"`
	Unchecked    []explEntry       `json:"unchecked,omitempty"`
	LostClaims   []string          `json:"lost_claims,omitempty"`
}

// Evaluate decides the validity of one document (§10.6): evidence_broken when a direct dependency is missing or a
// claim lost all its direct evidence; else, with a verification, drifted when an entry mismatches (or a structural
// target is gone), unknown when an entry could not be checked, verified_current when every entry matched; else
// unknown, the honest default. Mentions of things not built yet (in.NotBuilt) are listed under not_built and never
// change the state. The result depends only on in.
func Evaluate(in *Input) (Result, error) {
	ex := explanation{Rule: Rule}
	if v := in.Verification; v != nil {
		ex.Verification = &explVerification{ID: v.ID, Commit: v.Commit, AtMs: v.AtMs, Entries: len(in.Entries)}
	}
	// The missing direct dependencies, once each: a lockfile target that is gone and the edge or link that names it
	// are one reference.
	seen := map[string]bool{}
	addGone := func(g explGone) {
		k := g.Kind + "\x00" + g.Label
		if !seen[k] {
			seen[k] = true
			ex.Missing = append(ex.Missing, g)
		}
	}
	for i := range in.Gone {
		g := &in.Gone[i]
		addGone(explGone{Kind: g.Kind, Label: g.Label, Source: "reference", Path: g.Path, Line: g.Line})
	}
	if in.Verification != nil {
		for i := range in.Entries {
			e := &in.Entries[i]
			switch {
			case e.Status == Missing && e.Direct:
				addGone(explGone{Kind: e.Kind, Label: e.Label, Source: "lockfile"})
			case e.Status == Missing || e.Status == Mismatch:
				ex.Mismatches = append(ex.Mismatches, explain(e))
			case e.Status == Unchecked:
				ex.Unchecked = append(ex.Unchecked, explain(e))
			}
		}
	}
	// What the document names that was never in the repository, once each, sorted like Missing.
	built := map[string]bool{}
	for i := range in.NotBuilt {
		g := &in.NotBuilt[i]
		if k := g.Kind + "\x00" + g.Label; !built[k] && !seen[k] {
			built[k] = true
			ex.NotBuilt = append(ex.NotBuilt, explGone{Kind: g.Kind, Label: g.Label, Source: "reference", Path: g.Path, Line: g.Line})
		}
	}
	slices.SortStableFunc(ex.NotBuilt, func(a, b explGone) int {
		return strings.Compare(a.Kind+"\x00"+a.Label, b.Kind+"\x00"+b.Label)
	})
	ex.LostClaims = slices.Clone(in.LostClaims)
	slices.Sort(ex.LostClaims)
	slices.SortStableFunc(ex.Missing, func(a, b explGone) int {
		return strings.Compare(a.Kind+"\x00"+a.Label, b.Kind+"\x00"+b.Label)
	})

	switch broken := len(ex.Missing) + len(ex.LostClaims); {
	case broken > 0:
		ex.State = EvidenceBroken
		ex.Reason = brokenReason(len(ex.Missing), len(ex.LostClaims))
	case in.Verification == nil:
		ex.State, ex.Reason = Unknown, "no human verification applies"
	case len(ex.Mismatches) > 0:
		ex.State = Drifted
		ex.Reason = plural(len(ex.Mismatches), "verified item", "verified items") + " changed since the verification"
	case len(ex.Unchecked) > 0:
		ex.State = Unknown
		ex.Reason = plural(len(ex.Unchecked), "verified item", "verified items") + " could not be checked"
	default:
		ex.State = VerifiedCurrent
		ex.Reason = fmt.Sprintf("all %s still match the verification", plural(len(in.Entries), "verified item", "verified items"))
		if len(in.Entries) == 0 {
			ex.Reason = "verified, with nothing recorded to compare"
		}
	}
	b, err := json.Marshal(&ex, json.Deterministic(true))
	if err != nil {
		return Result{}, fmt.Errorf("validity: explanation: %w", err)
	}
	return Result{State: ex.State, Reason: ex.Reason, Explanation: b}, nil
}

func explain(e *Entry) explEntry {
	tier := "structural"
	if e.Direct {
		tier = "direct"
	}
	change := string(e.Status)
	if e.Status == Missing {
		change = "no longer exists"
	}
	d := e.Detail
	if r := []rune(d); len(r) > MaxDetail {
		d = string(r[:MaxDetail])
	}
	return explEntry{Ordinal: e.Ordinal, Kind: e.Kind, Label: e.Label, Tier: tier, Change: change, Detail: d}
}

func brokenReason(gone, claims int) string {
	var parts []string
	if gone > 0 {
		parts = append(parts, plural(gone, "missing direct reference", "missing direct references"))
	}
	if claims > 0 {
		parts = append(parts, plural(claims, "claim lost all its direct evidence", "claims lost all their direct evidence"))
	}
	return strings.Join(parts, ", ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
