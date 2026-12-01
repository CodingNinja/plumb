// Package probable ranks the files an unresolved file reference probably means (b2-41, decisions/b2-41-probable-link.md).
//
// A document often names a file by its bare name ("decomp.c", "the scripts in package.json") rather than by a
// relative path, so the link resolver reports it missing. Index holds a snapshot's files by name once; Suggest ranks
// the candidates for one reference by name match, tree distance from the referring document, words in the text
// around the reference, the folders of the document's other links and (optionally) co-change, and turns the scores
// into a confidence 0..1. It knows no language or vocabulary: words count only through how rare the folder names
// they match are in the tree. Pure and in memory; every lookup is a map read plus work on the candidates.
package probable

import (
	"cmp"
	"math"
	"path"
	"slices"
	"strings"
	"unicode"
)

// Reason is the strongest signal behind a candidate (the protocol's LinkSuggestionReason values).
type Reason string

// The reasons.
const (
	OnlyMatch       Reason = "only_match"
	SameFolder      Reason = "same_folder"
	NearestAbove    Reason = "nearest_above"
	Above           Reason = "above"
	Below           Reason = "below"
	MentionedNearby Reason = "mentioned_nearby"
	NearLinkedFiles Reason = "near_linked_files"
	ChangedTogether Reason = "changed_together"
	SameName        Reason = "same_name"
	CaseDiffers     Reason = "case_differs"
	SimilarName     Reason = "similar_name"
)

// HighConfidence is the confidence from which the reader opens the probable file on click without asking.
const HighConfidence = 0.75

// MaxResults is the most candidates Suggest returns: the probable file and four alternatives.
const MaxResults = 5

// Tuning (decisions/b2-41-probable-link.md). Not calibrated against a labelled set yet: tests owed.
const (
	nameExact, nameFold, nameNear = 1.0, 0.85, 0.4
	wProx, wCtx, wCo              = 0.55, 0.25, 0.20
	temperature                   = 12.0
	ceiling                       = 0.95
	maxNearScan                   = 60000 // names of one extension looked at for near names
	maxCandidates                 = 400   // candidates scored for one reference
)

// Index is a snapshot's files by name. Build it once per snapshot generation; it is read-only after NewIndex.
type Index struct {
	files   int
	byName  map[string][]string // exact base name -> paths
	byFold  map[string][]string // lower-cased base name -> paths
	byExt   map[string][]string // lower-cased extension -> distinct lower-cased base names
	segFreq map[string]int      // lower-cased folder name -> files below a folder of that name
}

// NewIndex indexes paths (repository-relative, "/" separated).
func NewIndex(paths []string) *Index {
	ix := &Index{
		files: len(paths), byName: make(map[string][]string, len(paths)), byFold: make(map[string][]string, len(paths)),
		byExt: map[string][]string{}, segFreq: map[string]int{},
	}
	for _, p := range paths {
		base := path.Base(p)
		ix.byName[base] = append(ix.byName[base], p)
		fold := strings.ToLower(base)
		if _, seen := ix.byFold[fold]; !seen {
			ext := strings.ToLower(path.Ext(base))
			ix.byExt[ext] = append(ix.byExt[ext], fold)
		}
		ix.byFold[fold] = append(ix.byFold[fold], p)
		if d := path.Dir(p); d != "." {
			for _, seg := range strings.Split(d, "/") {
				ix.segFreq[strings.ToLower(seg)]++
			}
		}
	}
	return ix
}

// Files is the number of files indexed.
func (ix *Index) Files() int { return ix.files }

// Query is one unresolved reference.
type Query struct {
	// DocPath is the referring document's repository-relative path.
	DocPath string
	// Target is the reference as written: a bare name, a relative or root path, maybe with an anchor.
	Target string
	// Context is the text around the reference (its paragraph, the nearest heading); optional.
	Context string
	// LinkedPaths are the files the document's other links resolve to; optional.
	LinkedPaths []string
	// CoChange, when set, returns for some of paths how many sampled commits of the document also changed them.
	// It is called once, with the scored candidates, and only when there is more than one.
	CoChange func(paths []string) map[string]int
}

// Candidate is one ranked file.
type Candidate struct {
	Path       string
	Confidence float64
	Reason     Reason
	// Text is the short plain-language reason.
	Text string
}

type scored struct {
	path                string
	name                float64
	up, down            int
	prox, ctx, link, co float64
	token               string // the word that matched, for the reason
	tokenFromTarget     bool
	score               float64
}

// Suggest ranks the files q.Target probably means, best first, at most MaxResults. Empty when no file has the same
// or a similar name.
func (ix *Index) Suggest(q *Query) []Candidate {
	base, written := splitTarget(q.Target)
	if base == "" {
		return nil
	}
	fold := strings.ToLower(base)
	exact := ix.byName[base]
	var cands []scored
	add := func(paths []string, name float64) {
		for _, p := range paths {
			if len(cands) >= maxCandidates {
				return
			}
			if p == q.DocPath {
				continue
			}
			cands = append(cands, scored{path: p, name: name})
		}
	}
	add(exact, nameExact)
	var folded []string
	for _, p := range ix.byFold[fold] {
		if path.Base(p) != base {
			folded = append(folded, p)
		}
	}
	add(folded, nameFold)
	if len(cands) < MaxResults {
		for _, n := range ix.nearNames(fold) {
			add(ix.byFold[n], nameNear)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	unique := len(exact) == 1 && len(folded) == 0 && cands[0].name == nameExact

	docDir := dirSegs(q.DocPath)
	tokens := tokenize(q.Context)
	for _, w := range written {
		tokens[strings.ToLower(w)] = true
	}
	linkedDirs := map[string]bool{}
	for _, lp := range q.LinkedPaths {
		linkedDirs[path.Dir(lp)] = true
	}
	nearestUp := math.MaxInt
	for i := range cands {
		c := &cands[i]
		cd := dirSegs(c.path)
		common := commonPrefix(docDir, cd)
		c.up, c.down = len(docDir)-common, len(cd)-common
		c.prox = proximity(c.up, c.down)
		if c.down == 0 && c.up > 0 {
			nearestUp = min(nearestUp, c.up)
		}
		c.ctx, c.token, c.tokenFromTarget = ix.contextScore(cd[common:], tokens, written)
		c.link = linkScore(path.Dir(c.path), linkedDirs)
	}
	if q.CoChange != nil && len(cands) > 1 {
		paths := make([]string, len(cands))
		for i := range cands {
			paths[i] = cands[i].path
		}
		counts := q.CoChange(paths)
		for i := range cands {
			cands[i].co = min(1, float64(counts[cands[i].path])/3)
		}
	}
	for i := range cands {
		c := &cands[i]
		c.score = c.name * (wProx*c.prox + wCtx*max(c.ctx, 0.8*c.link) + wCo*c.co)
	}
	slices.SortStableFunc(cands, func(a, b scored) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(len(a.path), len(b.path)), strings.Compare(a.path, b.path))
	})
	// Softmax over the scores: how much the best stands out from the rest.
	var sum float64
	top := cands[0].score
	for i := range cands {
		sum += math.Exp(temperature * (cands[i].score - top))
	}
	out := make([]Candidate, 0, min(len(cands), MaxResults))
	for i := range cands[:min(len(cands), MaxResults)] {
		c := &cands[i]
		p := math.Exp(temperature*(c.score-top)) / sum
		conf := ceiling * p * c.name
		reason, text := explain(c, base, unique && c.name == nameExact, c.up == nearestUp && c.down == 0)
		out = append(out, Candidate{Path: c.path, Confidence: math.Round(conf*100) / 100, Reason: reason, Text: text})
	}
	return out
}

// splitTarget returns the base name a target names and the folders written before it (without ".", ".." and
// empty parts). An anchor, query or line suffix is dropped.
func splitTarget(t string) (base string, dirs []string) {
	t = strings.TrimSpace(strings.Trim(strings.TrimSpace(t), "`'\"<>"))
	if i := strings.IndexAny(t, "#?"); i >= 0 {
		t = t[:i]
	}
	t = strings.ReplaceAll(t, "\\", "/")
	var parts []string
	for _, s := range strings.Split(t, "/") {
		if s != "" && s != "." && s != ".." {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	base = parts[len(parts)-1]
	if i := strings.LastIndexByte(base, ':'); i > 0 && allDigits(base[i+1:]) { // decomp.c:42
		base = base[:i]
	}
	return base, parts[:len(parts)-1]
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// nearNames are the indexed names (lower-cased) with the same extension whose stem extends, or is extended by,
// fold's stem ("decomp_v2.c" for "decomp.c"), or is one or two edits from it. Closest first, at most MaxResults.
func (ix *Index) nearNames(fold string) []string {
	ext := path.Ext(fold)
	stem := strings.TrimSuffix(fold, ext)
	if len([]rune(stem)) < 3 {
		return nil
	}
	type near struct {
		name string
		d    int
	}
	var found []near
	for i, n := range ix.byExt[ext] {
		if i >= maxNearScan {
			break
		}
		if n == fold {
			continue
		}
		s := strings.TrimSuffix(n, ext)
		diff := len(s) - len(stem)
		if diff < -6 || diff > 6 || len(s) < 3 {
			continue
		}
		switch {
		case strings.HasPrefix(s, stem) || strings.HasPrefix(stem, s):
			found = append(found, near{n, abs(diff)})
		case abs(diff) <= 2 && len(stem) >= 5:
			if d := editDistance(s, stem, 2); d <= 2 {
				found = append(found, near{n, d + 1})
			}
		}
	}
	slices.SortFunc(found, func(a, b near) int { return cmp.Or(cmp.Compare(a.d, b.d), strings.Compare(a.name, b.name)) })
	out := make([]string, 0, min(len(found), MaxResults))
	for i := range found[:min(len(found), MaxResults)] {
		out = append(out, found[i].name)
	}
	return out
}

// editDistance is the Levenshtein distance of a and b, or limit+1 once it is past limit.
func editDistance(a, b string, limit int) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		best := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			best = min(best, cur[j])
		}
		if best > limit {
			return limit + 1
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func dirSegs(p string) []string {
	d := path.Dir(p)
	if d == "." || d == "/" || d == "" {
		return nil
	}
	return strings.Split(d, "/")
}

func commonPrefix(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// proximity scores tree distance: the same folder, then folders above (closest first), then below, then elsewhere.
func proximity(up, down int) float64 {
	switch {
	case up == 0 && down == 0:
		return 1
	case down == 0:
		return max(0.45, 0.92-0.12*float64(up-1))
	case up == 0:
		return max(0.25, 0.65-0.1*float64(down-1))
	default:
		return 0.45 / (1 + 0.3*float64(up+down))
	}
}

// tokenize splits text into lower-cased words of letters and digits (any script), two runes or more, and also
// keeps the parts of words joined by "-", "_" or ".".
func tokenize(text string) map[string]bool {
	out := map[string]bool{}
	if text == "" {
		return out
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' && r != '.'
	}) {
		w = strings.Trim(w, "-_.")
		if len([]rune(w)) >= 2 {
			out[w] = true
		}
		for _, part := range strings.FieldsFunc(w, func(r rune) bool { return r == '-' || r == '_' || r == '.' }) {
			if len([]rune(part)) >= 2 {
				out[part] = true
			}
		}
	}
	return out
}

// contextScore is how strongly words around the reference name a folder of the candidate below the folder it shares
// with the document: the rarest matching folder name wins (a word matching "src" says little; one matching a
// package name says a lot). A folder written in the target itself counts in full.
func (ix *Index) contextScore(segs []string, tokens map[string]bool, written []string) (score float64, token string, fromTarget bool) {
	if len(tokens) == 0 {
		return 0, "", false
	}
	n := float64(max(ix.files, 2))
	for _, s := range segs {
		ls := strings.ToLower(s)
		if !tokens[ls] {
			continue
		}
		if slices.ContainsFunc(written, func(w string) bool { return strings.EqualFold(w, s) }) {
			return 1, s, true
		}
		idf := math.Log(n/float64(max(ix.segFreq[ls], 1))) / math.Log(n)
		w := min(1, max(0, idf)*1.25)
		if w > score {
			score, token = w, s
		}
	}
	return score, token, false
}

// linkScore is 1 when the candidate sits in a folder the document links into, 0.5 when it is a folder above or
// below one, else 0.
func linkScore(dir string, linked map[string]bool) float64 {
	if len(linked) == 0 {
		return 0
	}
	if linked[dir] {
		return 1
	}
	for d := range linked {
		if strings.HasPrefix(d, dir+"/") || strings.HasPrefix(dir, d+"/") {
			return 0.5
		}
	}
	return 0
}

// explain names the strongest signal of a candidate in plain words.
func explain(c *scored, base string, unique, nearestAbove bool) (Reason, string) {
	switch {
	case c.name == nameNear:
		return SimilarName, "Similar name" + where(c, nearestAbove)
	case c.name == nameFold:
		return CaseDiffers, "Same name with different capitals" + where(c, nearestAbove)
	case unique:
		return OnlyMatch, "Only file named " + base
	case c.up == 0 && c.down == 0:
		return SameFolder, "In the same folder as this document"
	case c.ctx >= 0.5 && c.tokenFromTarget:
		return MentionedNearby, "In a folder named " + c.token + ", as the link says"
	case c.ctx >= 0.5:
		return MentionedNearby, "Mentioned with “" + c.token + "” nearby"
	case c.link >= 1:
		return NearLinkedFiles, "Next to files this document links to"
	case nearestAbove:
		return NearestAbove, "Nearest " + base + " above this document"
	case c.co >= 0.67:
		return ChangedTogether, "Often changed together with this document"
	case c.down == 0:
		return Above, "In a folder above this document"
	case c.up == 0:
		return Below, "In a folder below this document"
	default:
		return SameName, "Same name, elsewhere in the repository"
	}
}

func where(c *scored, nearestAbove bool) string {
	switch {
	case c.up == 0 && c.down == 0:
		return ", in the same folder"
	case nearestAbove:
		return ", closest above this document"
	default:
		return ""
	}
}
