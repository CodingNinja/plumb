package reattach

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
)

// Name is the engine's name and version as recorded by the L2 pass.
const Name = "reattach@1"

// SignatureLen is the number of MinHash values in an anchor signature (ledger.doc_anchors.minhash_sig).
const SignatureLen = 16

// ErrInput reports input the engine cannot use (a malformed doc id, a doc without anchors, a duplicate id or
// anchor time). Errors wrap it.
var ErrInput = errors.New("reattach: invalid input")

// Signature is the 16 × UInt32 MinHash prefix stored with an anchor and computed for a live document
// (decisions/m1-01-minhash-mixers.md).
type Signature [SignatureLen]uint32

// Anchor is one ledger.doc_anchors row: how the document looked when a judgment was written.
type Anchor struct {
	Path             string
	ContentOID       string
	NormalizedSHA256 string
	MinHash          Signature
	CapturedAt       int64 // Unix milliseconds UTC
}

// Unmatched is a ledger doc id that is in doc_anchors, is not a live document and is not already aliased (the
// caller filters), with all of its anchors in any order.
type Unmatched struct {
	DocID   string
	Anchors []Anchor
}

// Revision is one version of a live document in its history.
type Revision struct {
	Commit     string
	ContentOID string
	Path       string
	// FirstParent is true when Commit is on the default branch's first-parent line (implies Reachable).
	FirstParent bool
	// Reachable is true when Commit is reachable from the default tip.
	Reachable bool
}

// LiveDoc is a document of the current index.
type LiveDoc struct {
	UID              string
	Path             string // current path
	ContentOID       string
	NormalizedSHA256 string
	MinHash          Signature // all zero when the document has no signature; it then never matches in the path step
	OriginCommit     string
	Revisions        []Revision // oldest first
}

// Rename says a live document at From now lives at To (one rename successor edge; chains are followed).
type Rename struct {
	From, To string
}

// Facts are the repository facts the reason rule reads.
type Facts struct {
	// WasShallow is repositories.was_shallow: the clone was shallow and has been unshallowed (§10.2).
	WasShallow bool
	// HistoryDeepened: the run is the history backfill, so a committed id that moved was made from the tip tree
	// alone and the history was read later.
	HistoryDeepened bool
}

// Input is everything Run needs.
type Input struct {
	RepoID    string
	AsOf      int64 // Unix milliseconds UTC; every alias row carries it as `at`
	Facts     Facts
	Unmatched []Unmatched
	Live      []LiveDoc
	Renames   []Rename
}

// Method is doc_aliases.method: the step that found the target.
type Method string

// Methods.
const (
	MethodExact   Method = "exact"
	MethodPath    Method = "path"
	MethodLineage Method = "lineage"
)

// Reason is doc_aliases.reason for an automatic re-attachment.
type Reason string

// Reasons.
const (
	ReasonProvisionalCommitted Reason = "provisional_committed"
	ReasonSquashMerge          Reason = "squash_merge"
	ReasonRebase               Reason = "rebase"
	ReasonUnshallow            Reason = "unshallow"
	ReasonHistoryDeepened      Reason = "history_deepened"
	ReasonHistoryRewrite       Reason = "history_rewrite"
)

// Alias is one ledger.doc_aliases row to write.
type Alias struct {
	RepoID    string
	Alias     string
	Canonical string
	Reason    Reason
	Method    Method
	At        int64
}

// Tie is a doc id with two or more candidates at one step: it is never attached automatically.
type Tie struct {
	Alias      string
	Method     Method   // the step that found the candidates
	Candidates []string // live doc uids, sorted
}

// Orphan is a doc id no step matched; it waits for its document and is never deleted.
type Orphan struct {
	DocID string
	Path  string // the latest anchor's path
}

// Result is the engine's output; every slice is sorted by doc id.
type Result struct {
	Aliases []Alias
	Ties    []Tie
	Orphans []Orphan
}

// Run re-attaches every unmatched ledger doc id it can. It is deterministic: the output does not depend on the
// order of any input slice.
func Run(in *Input) (Result, error) {
	if err := validate(in); err != nil {
		return Result{}, err
	}
	ix := newIndex(in)
	unmatched := slices.Clone(in.Unmatched)
	slices.SortFunc(unmatched, func(a, b Unmatched) int { return cmp.Compare(a.DocID, b.DocID) })

	res := Result{Aliases: []Alias{}, Ties: []Tie{}, Orphans: []Orphan{}}
	for _, u := range unmatched {
		anchors := byCapture(u.Anchors)
		latest := &anchors[len(anchors)-1]
		method, candidates := ix.match(latest)
		switch len(candidates) {
		case 0:
			res.Orphans = append(res.Orphans, Orphan{DocID: u.DocID, Path: latest.Path})
		case 1:
			target := &ix.live[candidates[0]]
			res.Aliases = append(res.Aliases, Alias{
				RepoID: in.RepoID, Alias: u.DocID, Canonical: target.UID,
				Reason: reason(u.DocID, anchors, target, in.Facts), Method: method, At: in.AsOf,
			})
		default:
			uids := make([]string, len(candidates))
			for i, c := range candidates {
				uids[i] = ix.live[c].UID
			}
			res.Ties = append(res.Ties, Tie{Alias: u.DocID, Method: method, Candidates: uids})
		}
	}
	return res, nil
}

func validate(in *Input) error {
	seen := map[string]bool{}
	for _, u := range in.Unmatched {
		if _, err := core.ParseDocUID(u.DocID); err != nil {
			return fmt.Errorf("%w: unmatched %w", ErrInput, err)
		}
		if seen[u.DocID] {
			return fmt.Errorf("%w: unmatched doc id %q listed twice", ErrInput, u.DocID)
		}
		seen[u.DocID] = true
		if len(u.Anchors) == 0 {
			return fmt.Errorf("%w: unmatched doc id %q has no anchors", ErrInput, u.DocID)
		}
		at := map[int64]bool{}
		for _, a := range u.Anchors {
			if a.Path == "" || a.ContentOID == "" || a.NormalizedSHA256 == "" {
				return fmt.Errorf("%w: doc id %q has an anchor with an empty path, content oid or normalized sha256", ErrInput, u.DocID)
			}
			if at[a.CapturedAt] {
				return fmt.Errorf("%w: doc id %q has two anchors captured at %d", ErrInput, u.DocID, a.CapturedAt)
			}
			at[a.CapturedAt] = true
		}
	}
	live := map[string]bool{}
	for i := range in.Live {
		id := in.Live[i].UID
		if _, err := core.ParseDocUID(id); err != nil {
			return fmt.Errorf("%w: live %w", ErrInput, err)
		}
		if live[id] {
			return fmt.Errorf("%w: live doc %q listed twice", ErrInput, id)
		}
		live[id] = true
	}
	for _, u := range in.Unmatched {
		if live[u.DocID] {
			return fmt.Errorf("%w: doc id %q is both unmatched and live", ErrInput, u.DocID)
		}
	}
	return nil
}

// byCapture returns the anchors oldest first (captured_at is unique per doc, validated).
func byCapture(anchors []Anchor) []Anchor {
	out := slices.Clone(anchors)
	slices.SortFunc(out, func(a, b Anchor) int { return cmp.Compare(a.CapturedAt, b.CapturedAt) })
	return out
}

// index holds the live documents sorted by uid; candidate lists are indexes into live, so they come out sorted.
type index struct {
	live      []LiveDoc
	successor map[string][]string // rename From -> sorted To paths
}

func newIndex(in *Input) *index {
	live := slices.Clone(in.Live)
	slices.SortFunc(live, func(a, b LiveDoc) int { return cmp.Compare(a.UID, b.UID) })
	succ := map[string][]string{}
	for _, r := range in.Renames {
		if r.From != r.To && !slices.Contains(succ[r.From], r.To) {
			succ[r.From] = append(succ[r.From], r.To)
		}
	}
	for from := range succ {
		slices.Sort(succ[from])
	}
	return &index{live: live, successor: succ}
}

// match runs the three steps on the latest anchor and returns the first step with any candidate.
func (ix *index) match(a *Anchor) (Method, []int) {
	if c := ix.exact(a); len(c) > 0 {
		return MethodExact, c
	}
	if c := ix.path(a); len(c) > 0 {
		return MethodPath, c
	}
	if c := ix.lineage(a); len(c) > 0 {
		return MethodLineage, c
	}
	return "", nil
}

func (ix *index) exact(a *Anchor) []int {
	var out []int
	for i := range ix.live {
		if ix.live[i].NormalizedSHA256 != "" && ix.live[i].NormalizedSHA256 == a.NormalizedSHA256 {
			out = append(out, i)
		}
	}
	return out
}

func (ix *index) path(a *Anchor) []int {
	paths := ix.successors(a.Path)
	var out []int
	for i := range ix.live {
		d := &ix.live[i]
		if slices.Contains(paths, d.Path) && similar(&a.MinHash, &d.MinHash) {
			out = append(out, i)
		}
	}
	return out
}

// successors returns p and every path reachable from it over rename edges (cycles are cut).
func (ix *index) successors(p string) []string {
	seen := []string{p}
	for next := 0; next < len(seen); next++ {
		for _, to := range ix.successor[seen[next]] {
			if !slices.Contains(seen, to) {
				seen = append(seen, to)
			}
		}
	}
	return seen
}

// lineage matches the anchored blob against revision blobs; an empty revision oid is no evidence and is skipped.
func (ix *index) lineage(a *Anchor) []int {
	var out []int
	for i := range ix.live {
		if slices.ContainsFunc(ix.live[i].Revisions, func(r Revision) bool { return r.ContentOID != "" && r.ContentOID == a.ContentOID }) {
			out = append(out, i)
		}
	}
	return out
}

// similar reports MinHash J >= 0.80: at least 80% of the 16 positions agree (13 of 16), in integer arithmetic.
// An all-zero signature means "no signature" (a NULL minhash or a document without a contents row) and is no
// evidence: it is never similar to anything, including another all-zero signature.
func similar(a, b *Signature) bool {
	var none Signature
	if *a == none || *b == none {
		return false
	}
	equal := 0
	for i := range a {
		if a[i] == b[i] {
			equal++
		}
	}
	return equal*100 >= 80*SignatureLen
}

// reason derives doc_aliases.reason from the alias's kind, its anchors (oldest first), the target's revisions and
// the repository facts (decisions/m3b-11-reasons.md).
func reason(alias string, anchors []Anchor, target *LiveDoc, facts Facts) Reason {
	uid, _ := core.ParseDocUID(alias) // validated in Run
	switch uid.Kind() {
	case core.DocProvisional:
		return ReasonProvisionalCommitted
	case core.DocBranchOnly:
		return branchReason(anchors, target)
	case core.DocCommitted:
		if facts.WasShallow {
			return ReasonUnshallow
		}
		if facts.HistoryDeepened {
			return ReasonHistoryDeepened
		}
	}
	return ReasonHistoryRewrite
}

// branchReason: the branch's own commits merged (an anchored blob on a reachable commit off the first-parent
// line) is provisional_committed; two or more anchored blobs on the first-parent line in the order they were
// anchored is a rebase; anything else is a squash merge.
func branchReason(anchors []Anchor, target *LiveDoc) Reason {
	anchored := map[string]bool{}
	var order []string // distinct anchored blobs in first-capture order
	for _, a := range anchors {
		if !anchored[a.ContentOID] {
			anchored[a.ContentOID] = true
			order = append(order, a.ContentOID)
		}
	}
	firstAt := map[string]int{} // anchored blob -> index of its first first-parent revision
	for i, r := range target.Revisions {
		if !anchored[r.ContentOID] {
			continue
		}
		if r.Reachable && !r.FirstParent {
			return ReasonProvisionalCommitted
		}
		if _, ok := firstAt[r.ContentOID]; !ok && r.FirstParent {
			firstAt[r.ContentOID] = i
		}
	}
	matched, last := 0, -1
	for _, oid := range order {
		i, ok := firstAt[oid]
		if !ok {
			continue
		}
		if i <= last {
			return ReasonSquashMerge
		}
		matched, last = matched+1, i
	}
	if matched >= 2 {
		return ReasonRebase
	}
	return ReasonSquashMerge
}
