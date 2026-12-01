package lineage

import (
	"sort"

	"plumb.app/backend/internal/core/agentkind"
)

// Status is the git change status of one knowledge file in one commit.
type Status byte

// Git change statuses. T (type change) is treated as M.
const (
	Added    Status = 'A'
	Modified Status = 'M'
	Deleted  Status = 'D'
	Renamed  Status = 'R'
	Copied   Status = 'C'
	TypeChg  Status = 'T'
)

// Change is one knowledge-file change. For A and M the new blob is Blob; for D
// the deleted blob is OldBlob (Blob is accepted when OldBlob is empty); for R
// and C OldPath/OldBlob name the source. Similarity is git's percentage (0..100)
// for R and C entries, 0 when git gave none.
type Change struct {
	Status     Status
	Path       string
	OldPath    string
	Blob       string
	OldBlob    string
	Similarity int
}

// Commit is one first-parent commit in the examined run.
type Commit struct {
	OID         string
	AuthorEmail string
	Agent       agentkind.Kind
	Time        int64 // committer time, Unix seconds; carried for callers, order is given by the slice
	Changes     []Change
}

// Mode selects how much the caller could read.
type Mode int

const (
	// Normal: git ran with rename detection and content signals exist.
	Normal Mode = iota
	// PartialClone: trees only, no signals; only OID-equal pairs are lineage.
	PartialClone
)

// Signal carries what the heuristic needs to know about one blob.
type Signal struct {
	MinHash []uint32 // 128 values as stored in contents.minhash
	H1      string
}

// Signals looks a blob oid up; ok is false when nothing is known.
type Signals func(blob string) (sig Signal, ok bool)

// Via says how a link was found (document_paths.via).
type Via string

// Link origins.
const (
	GitRename        Via = "git_rename"
	LineageHeuristic Via = "lineage_heuristic"
)

// Reason says which rule produced a link.
type Reason string

// Link reasons.
const (
	ReasonRenamed Reason = "renamed"
	ReasonMinHash Reason = "minhash"
	ReasonSameH1  Reason = "same_h1"
	ReasonStem    Reason = "stem"
)

// Side is one end of a link or copy.
type Side struct {
	Path string
	Blob string
}

// Link says document From became document To. Commit is the later commit of
// the pair (the one that completes it). Similarity is git's score / 100, or
// the MinHash estimate (0 when either blob has no signal).
type Link struct {
	From, To   Side
	Commit     string
	Via        Via
	Similarity float64
	Reason     Reason
}

// Copy says To is a new document derived from From; never lineage.
type Copy struct {
	From, To Side
	Commit   string
}

// Result is the engine output, sorted.
type Result struct {
	Links  []Link
	Copies []Copy
}

const (
	minHashLen = 128
	// minhash J >= 0.30 with 128 positions: equal >= 39 (38.4).
	minEqual = 39
	// maxWindow is the most consecutive commits a pair may span.
	maxWindow = 3
)

type entry struct {
	ci    int // commit index
	path  string
	blob  string
	sig   Signal
	hasMH bool
	dir   string
	stem  string
	used  bool
}

// Detect pairs the changes of commits (first-parent order) into links and
// copies. sig may be nil (always so in PartialClone mode, which ignores it).
func Detect(commits []Commit, mode Mode, sig Signals) Result {
	var res Result
	var adds, dels []*entry
	for ci := range commits {
		for _, ch := range commits[ci].Changes {
			switch ch.Status {
			case Renamed:
				res.Links = append(res.Links, Link{
					From: Side{ch.OldPath, ch.OldBlob}, To: Side{ch.Path, ch.Blob},
					Commit: commits[ci].OID, Via: GitRename,
					Similarity: float64(ch.Similarity) / 100, Reason: ReasonRenamed,
				})
			case Copied:
				res.Copies = append(res.Copies, Copy{
					From: Side{ch.OldPath, ch.OldBlob}, To: Side{ch.Path, ch.Blob}, Commit: commits[ci].OID,
				})
			case Modified, TypeChg:
				// not lineage evidence
			case Added:
				adds = append(adds, &entry{ci: ci, path: ch.Path, blob: ch.Blob})
			case Deleted:
				b := ch.OldBlob
				if b == "" {
					b = ch.Blob
				}
				dels = append(dels, &entry{ci: ci, path: ch.Path, blob: b})
			}
		}
	}
	sort.Slice(adds, func(i, j int) bool { return entryLess(adds[i], adds[j]) })
	sort.Slice(dels, func(i, j int) bool { return entryLess(dels[i], dels[j]) })

	p := &pairer{commits: commits, res: &res}
	p.pairByOID(adds, dels, true)
	if mode == PartialClone {
		p.pairByOID(adds, dels, false)
	} else {
		p.pairHeuristic(adds, dels, sig)
	}
	sortResult(commits, &res)
	return res
}

func entryLess(a, b *entry) bool {
	if a.path != b.path {
		return a.path < b.path
	}
	if a.ci != b.ci {
		return a.ci < b.ci
	}
	return a.blob < b.blob
}

type pairer struct {
	commits []Commit
	res     *Result
}
