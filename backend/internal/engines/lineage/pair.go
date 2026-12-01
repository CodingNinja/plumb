package lineage

import (
	"sort"
	"strings"

	"plumb.app/backend/internal/core/agentkind"
)

// windowOK reports whether a pair from commits i and j may be linked: the same
// commit, or at most maxWindow consecutive commits that all share one author
// email, or all share one real agent kind.
func (p *pairer) windowOK(i, j int) bool {
	if i > j {
		i, j = j, i
	}
	if i == j {
		return true
	}
	if j-i+1 > maxWindow {
		return false
	}
	first := p.commits[i]
	email := strings.ToLower(first.AuthorEmail)
	kind := first.Agent
	sameEmail := email != ""
	sameKind := kind.Valid() && kind != agentkind.Unknown
	for k := i + 1; k <= j; k++ {
		c := p.commits[k]
		if !strings.EqualFold(c.AuthorEmail, email) {
			sameEmail = false
		}
		if c.Agent != kind {
			sameKind = false
		}
	}
	return sameEmail || sameKind
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

type oidPair struct {
	a, d *entry
}

// pairByOID pairs an added and a deleted entry that have the same blob oid and
// different paths, inside one window. caseOnly restricts to paths equal under
// Unicode case folding (§10.17); without it any path pair qualifies
// (partial-clone mode). Closest commits first, then path order.
func (p *pairer) pairByOID(adds, dels []*entry, caseOnly bool) {
	byBlob := make(map[string][]*entry)
	for _, d := range dels {
		if d.blob != "" && !d.used {
			byBlob[d.blob] = append(byBlob[d.blob], d)
		}
	}
	var cands []oidPair
	for _, a := range adds {
		if a.used || a.blob == "" {
			continue
		}
		for _, d := range byBlob[a.blob] {
			if d.used || d.path == a.path || !p.windowOK(a.ci, d.ci) {
				continue
			}
			if caseOnly && !strings.EqualFold(a.path, d.path) {
				continue
			}
			cands = append(cands, oidPair{a, d})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		x, y := cands[i], cands[j]
		if dx, dy := abs(x.a.ci-x.d.ci), abs(y.a.ci-y.d.ci); dx != dy {
			return dx < dy
		}
		if x.d.path != y.d.path {
			return x.d.path < y.d.path
		}
		if x.a.path != y.a.path {
			return x.a.path < y.a.path
		}
		if x.d.ci != y.d.ci {
			return x.d.ci < y.d.ci
		}
		return x.a.ci < y.a.ci
	})
	for _, c := range cands {
		if c.a.used || c.d.used {
			continue
		}
		c.a.used, c.d.used = true, true
		p.emit(c.d, c.a, GitRename, 1, ReasonRenamed)
	}
}

func (p *pairer) emit(from, to *entry, via Via, sim float64, reason Reason) {
	later := max(from.ci, to.ci)
	p.res.Links = append(p.res.Links, Link{
		From: Side{from.path, from.blob}, To: Side{to.path, to.blob},
		Commit: p.commits[later].OID, Via: via, Similarity: sim, Reason: reason,
	})
}

type heurPair struct {
	a, d   *entry
	eq     int
	reason Reason
}

func reasonRank(r Reason) int {
	switch r {
	case ReasonMinHash:
		return 0
	case ReasonSameH1:
		return 1
	case ReasonRenamed, ReasonStem:
		return 2
	}
	return 2
}

// pairHeuristic is the rewrite-and-rename heuristic: MinHash J >= 0.30, equal
// non-empty H1, or equal stems after dropping version tokens. One-to-one, best
// J first.
func (p *pairer) pairHeuristic(adds, dels []*entry, sig Signals) {
	var as, ds []*entry
	for _, e := range adds {
		if !e.used {
			as = append(as, e)
		}
	}
	for _, e := range dels {
		if !e.used {
			ds = append(ds, e)
		}
	}
	for _, list := range [][]*entry{as, ds} {
		for _, e := range list {
			if sig != nil && e.blob != "" {
				if s, ok := sig(e.blob); ok {
					e.sig = s
					e.hasMH = len(s.MinHash) == minHashLen
				}
			}
			e.dir, e.stem = stemOf(e.path)
		}
	}
	// Index deleted entries by commit so each added entry scans only its window.
	byCommit := make(map[int][]*entry)
	for _, d := range ds {
		byCommit[d.ci] = append(byCommit[d.ci], d)
	}
	var cands []heurPair
	for _, a := range as {
		for ci := a.ci - (maxWindow - 1); ci <= a.ci+(maxWindow-1); ci++ {
			if len(byCommit[ci]) == 0 || !p.windowOK(a.ci, ci) {
				continue
			}
			for _, d := range byCommit[ci] {
				if d.path == a.path {
					continue
				}
				eq := -1
				if a.hasMH && d.hasMH {
					eq = equalPositions(a.sig.MinHash, d.sig.MinHash)
				}
				var reason Reason
				switch {
				case eq >= minEqual:
					reason = ReasonMinHash
				case a.sig.H1 != "" && a.sig.H1 == d.sig.H1:
					reason = ReasonSameH1
				case sameStemFamily(a, d):
					reason = ReasonStem
				default:
					continue
				}
				if reason != ReasonMinHash {
					eq = 0
					if a.hasMH && d.hasMH {
						eq = fullEqual(a.sig.MinHash, d.sig.MinHash)
					}
				}
				cands = append(cands, heurPair{a: a, d: d, eq: eq, reason: reason})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		x, y := cands[i], cands[j]
		if x.eq != y.eq {
			return x.eq > y.eq
		}
		if rx, ry := reasonRank(x.reason), reasonRank(y.reason); rx != ry {
			return rx < ry
		}
		if x.d.path != y.d.path {
			return x.d.path < y.d.path
		}
		if x.a.path != y.a.path {
			return x.a.path < y.a.path
		}
		if x.d.ci != y.d.ci {
			return x.d.ci < y.d.ci
		}
		return x.a.ci < y.a.ci
	})
	for _, c := range cands {
		if c.a.used || c.d.used {
			continue
		}
		c.a.used, c.d.used = true, true
		p.emit(c.d, c.a, LineageHeuristic, float64(c.eq)/minHashLen, c.reason)
	}
}

// equalPositions counts equal positions of two 128-value signatures, giving up
// early (returning a value below minEqual) once the threshold is out of reach.
func equalPositions(a, b []uint32) int {
	eq := 0
	for i := range minHashLen {
		if a[i] == b[i] {
			eq++
		} else if eq+(minHashLen-1-i) < minEqual {
			return eq
		}
	}
	return eq
}

func fullEqual(a, b []uint32) int {
	eq := 0
	for i := range minHashLen {
		if a[i] == b[i] {
			eq++
		}
	}
	return eq
}

func sortResult(commits []Commit, res *Result) {
	pos := make(map[string]int, len(commits))
	for i, c := range commits {
		if _, ok := pos[c.OID]; !ok {
			pos[c.OID] = i
		}
	}
	sort.Slice(res.Links, func(i, j int) bool {
		x, y := res.Links[i], res.Links[j]
		if pos[x.Commit] != pos[y.Commit] {
			return pos[x.Commit] < pos[y.Commit]
		}
		return sideLess(x.To, y.To, x.From, y.From)
	})
	sort.Slice(res.Copies, func(i, j int) bool {
		x, y := res.Copies[i], res.Copies[j]
		if pos[x.Commit] != pos[y.Commit] {
			return pos[x.Commit] < pos[y.Commit]
		}
		return sideLess(x.To, y.To, x.From, y.From)
	})
}

func sideLess(xt, yt, xf, yf Side) bool {
	if xt != yt {
		if xt.Path != yt.Path {
			return xt.Path < yt.Path
		}
		return xt.Blob < yt.Blob
	}
	if xf.Path != yf.Path {
		return xf.Path < yf.Path
	}
	return xf.Blob < yf.Blob
}
