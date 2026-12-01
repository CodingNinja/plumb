package knowledge

import (
	"math"
	"path"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/prior"
)

// before_create_doc asks "does a document already cover this?". Three rules, none specific to a repository:
//
//   - The title decides by itself. When the proposed title equals a document's title (ignoring case, punctuation,
//     word order and singular or plural), that document covers the subject whatever the summary says.
//   - A document is found by what it covers: its title, its path (folder and file names) and its section headings.
//     A per-folder README titled only "units" is still the home of "Units and suffixes" and "Conversions".
//   - A word counts as much as it is rare among the repository's document names, so a word every document uses
//     ("data", "check", "how") cannot carry a match on its own. A match needs at least two title words, or the one
//     word of a one-word title.
const (
	createSummaryShare = 0.5  // the share of the title's missing cover the summary can fill; it never lowers a score
	createTitleWord    = 1.0  // a title word found in the document's path
	createHeadingWord  = 0.7  // a title word found only in a section heading
	createGenericTitle = 0.55 // a title many documents share ("Overview"): listed, not blocking
)

// foldWord makes the singular and the plural of a word one: prior.Tokens drops a trailing s, this also joins the
// leftovers of -ies, -xes, -ches, -shes and -sses ("categories", "boxes", "classes").
func foldWord(w string) string {
	switch {
	case len(w) > 3 && strings.HasSuffix(w, "ie"):
		return w[:len(w)-2] + "y"
	case len(w) > 3 && (strings.HasSuffix(w, "xe") || strings.HasSuffix(w, "che") || strings.HasSuffix(w, "she") || strings.HasSuffix(w, "sse")):
		return w[:len(w)-1]
	}
	return w
}

// words is s as folded, distinct meaningful words.
func words(s string) []string {
	return dedupe(slices.Collect(func(yield func(string) bool) {
		for _, w := range prior.Tokens(s) {
			if !yield(foldWord(w)) {
				return
			}
		}
	}))
}

// pathWords is the words of every folder and the file name of a repository path.
func pathWords(p string) []string {
	p = strings.TrimSuffix(p, path.Ext(p))
	return words(strings.ReplaceAll(p, "/", " "))
}

// createName is what one document is known by.
type createName struct {
	d        *corpusDoc
	titles   [][]string // the title, and the first heading when it differs from it
	title    map[string]bool
	path     map[string]bool
	headings []createHeading
}

type createHeading struct {
	text  string
	words map[string]bool
}

// nameBook is every document's names with how many documents use each word.
type nameBook struct {
	docs []createName
	df   map[string]int
}

func newNameBook(docs []corpusDoc) *nameBook {
	b := &nameBook{docs: make([]createName, len(docs)), df: map[string]int{}}
	for i := range docs {
		d := &docs[i]
		n := &b.docs[i]
		n.d, n.title, n.path = d, map[string]bool{}, set(pathWords(d.rec.Path.String()))
		own := words(d.title)
		n.titles = append(n.titles, own)
		for _, w := range own {
			n.title[w] = true
		}
		for j, h := range d.headings {
			hw := words(h)
			switch {
			case len(hw) == 0 || slices.Equal(sortedCopy(hw), sortedCopy(own)):
				// the heading is the title again
			case j == 0:
				n.titles = append(n.titles, hw) // a first heading that is not the title is a second name for it
			default:
				n.headings = append(n.headings, createHeading{text: Clean(h), words: set(hw)})
			}
		}
		for w := range n.title {
			b.df[w]++
		}
		for w := range n.path {
			if !n.title[w] {
				b.df[w]++
			}
		}
	}
	return b
}

func sortedCopy(ss []string) []string {
	c := slices.Clone(ss)
	slices.Sort(c)
	return c
}

// weight is how much a word says: high for a word few documents use, low for one most do. Words no document uses
// weigh the most, but they can only lower a score (nothing matches them).
func (b *nameBook) weight(w string) float64 {
	return max(0.1, math.Log(float64(len(b.docs)+1)/(float64(b.df[w])+0.5)))
}

func (b *nameBook) sum(ws []string, in func(string) bool) float64 {
	var s float64
	for _, w := range ws {
		if in == nil || in(w) {
			s += b.weight(w)
		}
	}
	return s
}

// createBelowSameTitle is the most a document without the proposed title can score.
const createBelowSameTitle = 0.95

// createMatch is how one document answers one proposal.
type createMatch struct {
	score    float64
	sameName bool     // the proposed title is the document's title
	generic  bool     // many documents carry that same title
	titleHit []string // title words found in the document's title
	pathHit  []string // title or summary words found only in its path
	sections []string // section headings that carry a title or summary word
	carried  int      // title words the document answers with real weight
}

// match scores one document against the proposal's title words and summary words (the summary's words that are
// not already title words).
func (b *nameBook) match(n *createName, title, summary []string) createMatch {
	var m createMatch
	tw := b.sum(title, nil)
	if tw == 0 {
		return m
	}
	for _, nt := range n.titles {
		if len(nt) > 0 && slices.Equal(sortedCopy(nt), sortedCopy(title)) {
			m.sameName = true
		}
	}
	if m.sameName {
		m.score = 1
		return m
	}
	// How much of the document's own title the proposal accounts for: 1 when the title is only about this, small
	// when the title is long and the proposal shares a few words with it.
	var spec float64
	if ow := b.sum(words(n.d.title), nil); ow > 0 {
		spec = b.sum(words(n.d.title), func(w string) bool { return slices.Contains(title, w) }) / ow
	}
	credit := func(w string, summaryWord bool) float64 {
		best := 0.0
		if n.title[w] {
			best = max(best, spec)
			m.titleHit = appendOnce(m.titleHit, w)
		}
		// A word of the path counts in full only when it is not a word of the title: a file named after its title
		// (0049-ingest-never-masks-data-to-pass-a-check.md) says the title again, and two ordinary words of a long
		// title must not score like the folder a document lives in.
		if n.path[w] && !n.title[w] {
			best = max(best, createTitleWord)
			m.pathHit = appendOnce(m.pathHit, w)
		}
		for _, h := range n.headings {
			if h.words[w] {
				if createHeadingWord > best {
					best = createHeadingWord
				}
				m.sections = appendOnce(m.sections, h.text)
			}
		}
		if best >= 0.5 && !summaryWord {
			m.carried++
		}
		return best
	}
	var got float64
	for _, w := range title {
		got += credit(w, false) * b.weight(w)
	}
	titleCover := got / tw
	m.score = titleCover
	if sw := b.sum(summary, nil); sw > 0 {
		var sgot float64
		for _, w := range summary {
			sgot += credit(w, true) * b.weight(w)
		}
		m.score = titleCover + (1-titleCover)*createSummaryShare*sgot/sw
	}
	if m.carried < min(2, len(title)) {
		m.score = min(m.score, createOverlap-0.01) // one shared word is not a cover
	}
	// Only the document with the proposed title itself scores 1: "100%" has to mean the same thing at the top.
	m.score = min(m.score, createBelowSameTitle)
	return m
}

func appendOnce(ss []string, s string) []string {
	if slices.Contains(ss, s) {
		return ss
	}
	return append(ss, s)
}

// sameTitleCount is how many documents carry exactly this title.
func (b *nameBook) sameTitleCount(title []string) int {
	c := 0
	for i := range b.docs {
		for _, nt := range b.docs[i].titles {
			if slices.Equal(sortedCopy(nt), sortedCopy(title)) {
				c++
				break
			}
		}
	}
	return c
}

// why says in plain words what matched.
func (m createMatch) why(d *corpusDoc) string {
	if m.sameName {
		return "Same title as \"" + Clean(d.title) + "\"."
	}
	var parts []string
	if len(m.sections) > 0 {
		q := make([]string, 0, 2)
		for _, s := range m.sections[:min(2, len(m.sections))] {
			q = append(q, "'"+s+"'")
		}
		verb := " cover this."
		if len(q) == 1 {
			q[0] = "Its section " + q[0]
			verb = " covers this."
			parts = append(parts, q[0]+verb)
		} else {
			parts = append(parts, "Its sections "+strings.Join(q, " and ")+verb)
		}
	}
	if len(m.titleHit) > 0 {
		parts = append(parts, "Its title shares: "+strings.Join(m.titleHit, ", ")+".")
	}
	if len(m.pathHit) > 0 {
		parts = append(parts, "Its file path names: "+strings.Join(m.pathHit, ", ")+".")
	}
	return strings.Join(parts, " ")
}
