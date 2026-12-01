package knowledgesearch

import (
	"context"
	"math/bits"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/service/knowledgesearch/fuzzy"
	"plumb.app/backend/internal/store"
)

// nameKind is what a name is.
type nameKind uint8

const (
	nkTitle nameKind = iota
	nkHeading
	nkPath
	nkSystem
	nkDecision
	nkIdea
)

// weight is a small bonus by kind between equal matches: a document's title first, then systems, decisions and
// ideas, then headings, then paths (file names get their own bonus, see matchPath).
func (k nameKind) weight() int {
	switch k {
	case nkTitle:
		return 8
	case nkSystem, nkDecision, nkIdea:
		return 6
	case nkHeading:
		return 4
	}
	return 0
}

func (k nameKind) field() string {
	switch k {
	case nkTitle:
		return "title"
	case nkHeading:
		return "heading"
	case nkPath:
		return "path"
	case nkSystem:
		return "system"
	case nkDecision:
		return "decision"
	}
	return "idea"
}

// names is a compact list of names with their prefilter masks (fuzzy.CharMask), kept as parallel slices so a query
// reads 16 bytes per name before it looks at any text. owner and ord say whose name it is (a content's index and a
// section ordinal, or a snapshot item's index).
type names struct {
	mask, starts []uint64
	text         []string
	kind         []nameKind
	owner        []uint32
	ord          []int32
	line         []int32
}

func (n *names) add(k nameKind, text string, owner uint32, ord, line int) {
	if strings.TrimSpace(text) == "" {
		return
	}
	m, s := fuzzy.CharMask(text)
	n.mask, n.starts = append(n.mask, m), append(n.starts, s)
	n.text, n.kind = append(n.text, text), append(n.kind, k)
	n.owner, n.ord, n.line = append(n.owner, owner), append(n.ord, int32(ord)), append(n.line, int32(line))
}

func (n *names) len() int { return len(n.mask) }

// contentNames is the repository's name index over the search projection: the titles and headings of every content
// it has loaded, once per content oid however many snapshots, branches or worktrees hold that content (seam 5 of
// the brief: text is stored once per unique content and attributed to snapshots by the caller's visibility filter).
// Contents are immutable, so a loaded content never changes; contents are loaded lazily, the first time a snapshot
// that holds them is searched.
type contentNames struct {
	mu     sync.RWMutex
	oids   []core.ContentOID
	titles []string // by content index
	byOID  map[core.ContentOID]uint32
	absent map[core.ContentOID]bool // not projected when last asked; asked again after the projection grows
	names  names
}

// maxContentNames bounds the index: past it, the index is dropped and rebuilt from the snapshots searched next
// (old contents of edited documents stop costing memory). Not measured on a real large repository.
const maxContentNames = 4_000_000

var repoNames sync.Map // repo id -> *contentNames

func namesOf(repoID string) *contentNames {
	if v, ok := repoNames.Load(repoID); ok {
		return v.(*contentNames)
	}
	v, _ := repoNames.LoadOrStore(repoID, &contentNames{byOID: map[core.ContentOID]uint32{}, absent: map[core.ContentOID]bool{}})
	return v.(*contentNames)
}

// ensure loads the names of those of oids the index does not hold. grew says the projection gained contents since
// the last call, so contents that were absent are asked for again.
func (c *contentNames) ensure(ctx context.Context, idx store.SearchIndex, oids []core.ContentOID, grew bool) error {
	c.mu.RLock()
	var missing []core.ContentOID
	seen := map[core.ContentOID]bool{}
	for _, o := range oids {
		if _, ok := c.byOID[o]; ok || seen[o] || (!grew && c.absent[o]) {
			continue
		}
		seen[o] = true
		missing = append(missing, o)
	}
	c.mu.RUnlock()
	if len(missing) == 0 {
		return nil
	}
	var loaded []store.ContentNames
	for chunk := range slices.Chunk(missing, store.MaxLimit) {
		got, err := idx.Names(ctx, chunk)
		if err != nil {
			return err
		}
		loaded = append(loaded, got...)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.names.len() > maxContentNames {
		*c = contentNames{byOID: map[core.ContentOID]uint32{}, absent: map[core.ContentOID]bool{}}
	}
	for _, o := range missing {
		c.absent[o] = true
	}
	for i := range loaded {
		ln := &loaded[i]
		if _, ok := c.byOID[ln.OID]; ok {
			continue
		}
		delete(c.absent, ln.OID)
		id := uint32(len(c.oids))
		c.oids = append(c.oids, ln.OID)
		c.titles = append(c.titles, ln.Title)
		c.byOID[ln.OID] = id
		c.names.add(nkTitle, ln.Title, id, -1, 0)
		for _, h := range ln.Headings {
			c.names.add(nkHeading, h.Heading, id, h.Ordinal, h.Line)
		}
	}
	return nil
}

// titleOf is the projected title of the content, else the file name of p.
func (c *contentNames) titleOf(oid core.ContentOID, p string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if i, ok := c.byOID[oid]; ok && c.titles[i] != "" {
		return c.titles[i]
	}
	return path.Base(p)
}

// nameHit is one matched name.
type nameHit struct {
	kind   nameKind
	owner  uint32 // content index (title, heading), document index (path) or item index (system, decision, idea)
	ord    int
	line   int
	text   string
	res    fuzzy.Result
	strong bool
	rank   int
}

func better(a, b *nameHit) bool {
	if a.strong != b.strong {
		return a.strong
	}
	if a.rank != b.rank {
		return a.rank > b.rank
	}
	if a.text != b.text {
		return a.text < b.text
	}
	if a.owner != b.owner {
		return a.owner < b.owner
	}
	return a.ord < b.ord
}

// scanFilter says which names a scan may return: by kind, and by owner (a content or document the snapshot has).
type scanFilter struct {
	kinds   map[nameKind]bool
	visible func(owner uint32) bool
}

// scan matches q against every name of n that passes the masks and f, in parallel chunks, and returns the best k.
// typos lets a word match with one typo (fuzzy.Query.Typos).
func scan(q *fuzzy.Query, n *names, f scanFilter, k int, typos bool) []nameHit {
	total := n.len()
	if total == 0 || k <= 0 {
		return nil
	}
	workers := min(runtime.GOMAXPROCS(0), max(1, total/20_000))
	chunk := (total + workers - 1) / workers
	parts := make([][]nameHit, workers)
	var wg sync.WaitGroup
	for w := range workers {
		lo, hi := w*chunk, min(total, (w+1)*chunk)
		wg.Go(func() {
			parts[w] = scanRange(q.Clone(typos), n, f, k, lo, hi, typos)
		})
	}
	wg.Wait()
	var all []nameHit
	for _, p := range parts {
		all = append(all, p...)
	}
	slices.SortFunc(all, func(a, b nameHit) int {
		if better(&a, &b) {
			return -1
		}
		if better(&b, &a) {
			return 1
		}
		return 0
	})
	if len(all) > k {
		all = all[:k]
	}
	return all
}

func scanRange(q *fuzzy.Query, n *names, f scanFilter, k, lo, hi int, typos bool) []nameHit {
	var top []nameHit // kept sorted best first, at most k
	slack := 0
	if typos {
		slack = 1
	}
	for i := lo; i < hi; i++ {
		if miss := q.Mask &^ n.mask[i]; miss != 0 && bits.OnesCount64(miss) > slack {
			continue
		}
		if miss := q.StartMask &^ n.starts[i]; miss != 0 && bits.OnesCount64(miss) > slack {
			continue
		}
		kind := n.kind[i]
		if f.kinds != nil && !f.kinds[kind] {
			continue
		}
		if f.visible != nil && !f.visible(n.owner[i]) {
			continue
		}
		var res fuzzy.Result
		var ok bool
		if kind == nkPath {
			res, ok = matchPath(q, n.text[i])
		} else {
			res, ok = q.Match(n.text[i])
		}
		if !ok || (!typos && res.How == fuzzy.Typo) {
			continue
		}
		h := nameHit{
			kind: kind, owner: n.owner[i], ord: int(n.ord[i]), line: int(n.line[i]), text: n.text[i], res: res,
			strong: res.How.Strong(), rank: res.Score + kind.weight(),
		}
		if len(top) == k && !better(&h, &top[k-1]) {
			continue
		}
		at, _ := slices.BinarySearchFunc(top, h, func(a, b nameHit) int {
			if better(&a, &b) {
				return -1
			}
			return 1
		})
		top = slices.Insert(top, at, h)
		if len(top) > k {
			top = top[:k]
		}
	}
	return top
}

// fileBonus favours a match in a path's file name over one spread across its folders.
const fileBonus = 12

// matchPath matches q against the file name of p first (ranges moved to p's offsets), else against the whole path.
func matchPath(q *fuzzy.Query, p string) (fuzzy.Result, bool) {
	base := path.Base(p)
	if res, ok := q.Match(base); ok {
		off := utf8.RuneCountInString(p) - utf8.RuneCountInString(base)
		for i := range res.Ranges {
			res.Ranges[i].Start += off
			res.Ranges[i].End += off
		}
		res.Score += fileBonus
		return res, true
	}
	return q.Match(p)
}
