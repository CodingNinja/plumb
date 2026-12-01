package tripwires

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
)

// Tripwire is one active decision_tripwires row (the caller passes only rows read from the human ledger; disabled
// rows are ignored here too).
type Tripwire struct {
	ID, DecisionKey, Kind, Pattern string
	Enabled                        bool
	// ExceptPath is a file the tripwire never matches in: the decision's own document, which names the rejected
	// option by definition. Empty means none.
	ExceptPath string
	// Suggested is true for a watch Plumb suggested (a person's own watches count everywhere). A suggested
	// watch does not count hits in a Text marked Discussion (decisions/dw-02-watches-ui.md, rule A).
	Suggested bool
	// Cites are the phrases that name the decision (Cites): a sentence with one of them reports the decision and is
	// never a hit. Empty means every sentence counts.
	Cites []string
	// DecisionTitle is the decision's title, for the words of a document watch's finding.
	DecisionTitle string
}

// Dependency is one dependency fact of a manifest (a new one, as the caller decides).
type Dependency struct {
	Ecosystem, Name, Path string
	Line                  int
}

// ImportLine is one added line of a source diff.
type ImportLine struct {
	Path string
	Line int
	Text string
}

// SymbolName is one code symbol (a function, type or method) of a source file: what a keyword watch is checked
// against besides documents and import lines.
type SymbolName struct {
	Path string
	Line int
	// Name is the bare name, Qualified the dotted or scoped one; either may match.
	Name, Qualified string
}

// Text is a document or a proposal text. A proposal has no path.
type Text struct {
	// Source is SourceDoc or SourceProposal.
	Source string
	Path   string
	// ContentOID is the content the text came from, for evidence ("" for a proposal).
	ContentOID string
	Body       string
	// Discussion is true for a document that talks about decisions and options (a decision record, ADR, design,
	// idea or proposal document): it names rejected options by nature, so suggested watches skip it.
	Discussion bool
}

// Sources is what one check looks at. Every list is optional.
type Sources struct {
	Dependencies []Dependency
	Imports      []ImportLine
	// Symbols are code symbol names, matched by keyword tripwires only (m89-14).
	Symbols []SymbolName
	Texts   []Text
	// Paths are changed file paths, matched by path_glob tripwires only.
	Paths []string
}

// Hit is one tripwire match. Path is empty for a proposal text.
type Hit struct {
	TripwireID, DecisionKey, Kind, Pattern string
	Source                                 string
	Path, ContentOID                       string
	Line                                   int
	Excerpt                                string
	// Suggested is true when the watch was suggested by Plumb (false for one a person added).
	Suggested bool
	// Since and AddedAt say how the text relates to the decision's date (after.go; empty when not checked).
	Since   string
	AddedAt time.Time
	// DecisionTitle is the decision's title (document watches only; empty otherwise).
	DecisionTitle string
	// cites are the tripwire's Cites, so dating a hit does not pick a sentence that only names the decision.
	cites []string
	// Contradicts is set by Judged on a keyword hit: the sentence of the decision the change contradicts. A
	// keyword hit without it never becomes a finding.
	Contradicts *Contradiction
}

// Check returns the hits of the enabled tripwires on the sources, ordered by tripwire id, source, path, line, at most
// MaxHitsPerTripwire per tripwire. Its work is bounded by the input and MaxTextBytes per text, and does not grow with
// tripwires times texts: each text is split into words once and looked up in an index of the single-word patterns
// (thousands of suggested watches are checked in one pass over the documents); only phrases and other patterns with
// punctuation are searched text by text.
func Check(tws []Tripwire, src *Sources) []Hit {
	var out []Hit
	active := make([]Tripwire, 0, len(tws))
	for _, t := range tws {
		if t.Enabled && t.Pattern != "" && len(t.Pattern) <= MaxPatternLen && t.DecisionKey != "" {
			active = append(active, t)
		}
	}
	slices.SortFunc(active, func(a, b Tripwire) int { return cmp.Compare(a.ID, b.ID) })
	byWord := map[string][]int{} // lower-case word -> indexes of the active tripwires with that pattern
	isWord := make([]bool, len(active))
	for i := range active {
		if isWordPattern(&active[i]) {
			isWord[i] = true
			p := strings.ToLower(active[i].Pattern)
			byWord[p] = append(byWord[p], i)
		}
	}
	matched := scanTexts(active, byWord, src.Texts)
	var lower []string // lowercased texts, made on first use by a phrase pattern
	for i := range active {
		t := &active[i]
		var hits []Hit
		if isWord[i] {
			hits = textHits(t, matched[i], src.Texts)
		}
		hits = append(hits, checkOne(t, src, &lower, isWord[i])...)
		slices.SortStableFunc(hits, func(a, b Hit) int {
			return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
		})
		if len(hits) > MaxHitsPerTripwire {
			hits = hits[:MaxHitsPerTripwire]
		}
		out = append(out, hits...)
	}
	return out
}

// isWordPattern reports whether the tripwire matches whole words in texts through the word index: a package,
// import or keyword tripwire whose pattern is one run of identifier characters.
func isWordPattern(t *Tripwire) bool {
	if t.Kind != KindPackage && t.Kind != KindImport && t.Kind != KindKeyword {
		return false
	}
	for _, r := range t.Pattern {
		if !isIdent(r) {
			return false
		}
	}
	return true
}

// scanTexts splits every text into identifier words once and returns, per active tripwire, the indexes of the texts
// that contain its word (ascending, each text at most once per tripwire). Texts over MaxTextBytes are cut there.
func scanTexts(active []Tripwire, byWord map[string][]int, texts []Text) map[int][]int {
	out := map[int][]int{}
	if len(byWord) == 0 || len(texts) == 0 {
		return out
	}
	last := map[int]int{} // tripwire -> 1 + the last text index recorded
	for x := range texts {
		body := texts[x].Body
		if len(body) > MaxTextBytes {
			body = strings.ToValidUTF8(body[:MaxTextBytes], "")
		}
		low := strings.ToLower(body)
		start := -1
		flush := func(end int) {
			if start < 0 {
				return
			}
			for _, i := range byWord[low[start:end]] {
				if last[i] != x+1 && (texts[x].Path == "" || active[i].ExceptPath != texts[x].Path) &&
					!(texts[x].Discussion && active[i].Suggested) {
					last[i] = x + 1
					out[i] = append(out[i], x)
				}
			}
			start = -1
		}
		for pos, r := range low {
			if isIdent(r) {
				if start < 0 {
					start = pos
				}
			} else {
				flush(pos)
			}
		}
		flush(len(low))
	}
	return out
}

// textHits makes the hits of a word tripwire from the texts scanTexts found, keeping the first MaxHitsPerTripwire by
// source and path, and finding the line only for those.
func textHits(t *Tripwire, idx []int, texts []Text) []Hit {
	slices.SortStableFunc(idx, func(a, b int) int {
		return cmp.Or(cmp.Compare(texts[a].Source, texts[b].Source), cmp.Compare(texts[a].Path, texts[b].Path))
	})
	var hits []Hit
	for _, x := range idx {
		line, ex, ok := firstUncitedWord(texts[x].Body, t.Pattern, t.Cites)
		if !ok {
			continue // every sentence with the word names the decision
		}
		hits = append(hits, Hit{
			TripwireID: t.ID, DecisionKey: t.DecisionKey, Kind: t.Kind, Pattern: t.Pattern, Source: texts[x].Source,
			Path: texts[x].Path, ContentOID: texts[x].ContentOID, Line: line, Excerpt: clip(ex), Suggested: t.Suggested,
			cites: t.Cites,
		})
		if len(hits) == MaxHitsPerTripwire {
			break
		}
	}
	return hits
}

// checkOne returns the hits of one tripwire in the dependencies, imports, paths and, for a pattern the word index
// does not cover, the texts.
func checkOne(t *Tripwire, src *Sources, lower *[]string, wordIndexed bool) []Hit {
	var hits []Hit
	add := func(source, p, oid string, line int, ex string) {
		hits = append(hits, Hit{
			TripwireID: t.ID, DecisionKey: t.DecisionKey, Kind: t.Kind, Pattern: t.Pattern, Source: source,
			Path: p, ContentOID: oid, Line: line, Excerpt: clip(ex), Suggested: t.Suggested, cites: t.Cites,
			DecisionTitle: t.DecisionTitle,
		})
	}
	switch t.Kind {
	case KindPackage, KindImport, KindKeyword:
		for i := range src.Dependencies {
			d := &src.Dependencies[i]
			if depMatches(t, d.Name) {
				add(SourceDependency, d.Path, "", d.Line, d.Ecosystem+":"+d.Name)
			}
		}
		for i := range src.Imports {
			l := &src.Imports[i]
			if importMatches(t, l.Text) {
				add(SourceImport, l.Path, "", l.Line, strings.TrimSpace(l.Text))
			}
		}
		if t.Kind == KindKeyword {
			for i := range src.Symbols {
				s := &src.Symbols[i]
				if t.ExceptPath != "" && s.Path == t.ExceptPath {
					continue
				}
				if symbolMatches(p0(t), s) {
					add(SourceSymbol, s.Path, "", s.Line, cmp.Or(s.Qualified, s.Name))
				}
			}
		}
		if wordIndexed {
			break
		}
		if *lower == nil {
			*lower = make([]string, len(src.Texts))
			for i := range src.Texts {
				b := src.Texts[i].Body
				if len(b) > MaxTextBytes {
					b = strings.ToValidUTF8(b[:MaxTextBytes], "")
				}
				(*lower)[i] = strings.ToLower(b)
			}
		}
		p := strings.ToLower(t.Pattern)
		for i := range src.Texts {
			x := &src.Texts[i]
			if x.Path != "" && x.Path == t.ExceptPath || x.Discussion && t.Suggested || hasWord((*lower)[i], p) < 0 {
				continue
			}
			line, ex, ok := firstUncitedWord(x.Body, t.Pattern, t.Cites)
			if !ok {
				continue // every sentence with the word names the decision
			}
			add(x.Source, x.Path, x.ContentOID, line, ex)
		}
	case KindPathGlob:
		if IsDocWatch(t.Kind, t.Pattern) { // a document watch: exactly this document, never one of the same name
			for _, p := range src.Paths {
				if p == t.Pattern && p != t.ExceptPath {
					add(SourcePath, p, "", 0, p)
				}
			}
			break
		}
		re := globRegexp(t.Pattern)
		if re == nil {
			return nil
		}
		for _, p := range src.Paths {
			if p != t.ExceptPath && globMatch(re, t.Pattern, p) {
				add(SourcePath, p, "", 0, p)
			}
		}
	}
	return hits
}

func p0(t *Tripwire) string { return strings.ToLower(t.Pattern) }

// symbolMatches reports whether the keyword (lower case) is one whole word of the symbol's name, camel case and
// snake case split into words: ProcessPayments and process_payments both have the word "payments".
func symbolMatches(p string, s *SymbolName) bool {
	for _, n := range []string{s.Name, s.Qualified} {
		if n == "" {
			continue
		}
		if strings.EqualFold(n, p) || hasWord(strings.ToLower(splitCamel(n)), p) >= 0 {
			return true
		}
	}
	return false
}

// splitCamel puts a space at each lower-to-upper step and for each underscore: "ProcessPayments" becomes "Process Payments".
func splitCamel(n string) string {
	var b strings.Builder
	var prev rune
	for _, r := range n {
		if r == '_' {
			r = ' '
		} else if unicode.IsUpper(r) && unicode.IsLower(prev) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

func depMatches(t *Tripwire, name string) bool {
	n, p := strings.ToLower(name), strings.ToLower(t.Pattern)
	if n == p || strings.HasPrefix(n, p+"/") {
		return true
	}
	if t.Kind == KindPackage && strings.Contains(n, "/") && slices.Contains(strings.Split(n, "/"), p) {
		return true // a Go module path names the package as one of its parts: github.com/lib/pq for "pq"
	}
	return t.Kind == KindKeyword && hasWord(n, p) >= 0
}

var quoted = regexp.MustCompile("[\"'`]([^\"'`\\s]+)[\"'`]")
var bareImport = regexp.MustCompile(`^\s*(?:import|from|use|require|extern crate|#include)\s+<?([A-Za-z0-9_@./-]+)`)

// moduleRefs lists the module names a source line refers to: quoted strings and the word after import/from.
func moduleRefs(line string) []string {
	var refs []string
	for _, m := range quoted.FindAllStringSubmatch(line, 8) {
		refs = append(refs, strings.ToLower(m[1]))
	}
	if m := bareImport.FindStringSubmatch(line); m != nil {
		refs = append(refs, strings.ToLower(m[1]))
	}
	return refs
}

func importMatches(t *Tripwire, line string) bool {
	if len(line) > MaxTextBytes {
		return false
	}
	p := strings.ToLower(t.Pattern)
	if t.Kind == KindKeyword {
		return hasWord(strings.ToLower(line), p) >= 0
	}
	for _, r := range moduleRefs(line) {
		if r == p || strings.HasPrefix(r, p+"/") || strings.HasPrefix(r, p+".") {
			return true
		}
	}
	return false
}

// TextsWithWord counts, for each word, the texts that contain it, with the test Check makes: a whole word, any case,
// within the first MaxTextBytes of a text. Keys are the lower-cased words. Words made only of identifier characters
// are found in one pass over each text; others (such as "gap-filler") are searched text by text.
func TextsWithWord(words, texts []string) map[string]int {
	out := make(map[string]int, len(words))
	ident := map[string]bool{}
	var other []string
	for _, w := range words {
		p := strings.ToLower(w)
		if _, dup := out[p]; dup || p == "" {
			continue
		}
		out[p] = 0
		if strings.IndexFunc(p, func(r rune) bool { return !isIdent(r) }) < 0 {
			ident[p] = true
		} else {
			other = append(other, p)
		}
	}
	for _, body := range texts {
		if len(body) > MaxTextBytes {
			body = strings.ToValidUTF8(body[:MaxTextBytes], "")
		}
		low := strings.ToLower(body)
		if len(ident) > 0 {
			found := map[string]bool{}
			start := -1
			flush := func(end int) {
				if start < 0 {
					return
				}
				if w := low[start:end]; ident[w] && !found[w] {
					found[w] = true
					out[w]++
				}
				start = -1
			}
			for pos, r := range low {
				if isIdent(r) {
					if start < 0 {
						start = pos
					}
				} else {
					flush(pos)
				}
			}
			flush(len(low))
		}
		for _, p := range other {
			if hasWord(low, p) >= 0 {
				out[p]++
			}
		}
	}
	return out
}

// hasWord returns the index of the first occurrence of pat in s that is not part of a longer identifier, or -1.
func hasWord(s, pat string) int {
	for from := 0; from <= len(s)-len(pat); {
		i := strings.Index(s[from:], pat)
		if i < 0 {
			return -1
		}
		i += from
		before := i == 0 || !isIdent(lastRune(s[:i]))
		after := i+len(pat) == len(s) || !isIdent(firstRune(s[i+len(pat):]))
		if before && after {
			return i
		}
		from = i + 1
	}
	return -1
}

func isIdent(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127
}

func firstRune(s string) rune { r, _ := utf8.DecodeRuneInString(s); return r }
func lastRune(s string) rune  { r, _ := utf8.DecodeLastRuneInString(s); return r }

// globRegexp compiles a path glob: ** crosses directories, * and ? do not, a trailing / means everything below.
func globRegexp(g string) *regexp.Regexp {
	g = strings.TrimPrefix(g, "./")
	if strings.HasSuffix(g, "/") {
		g += "**"
	}
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(g); i++ {
		switch c := g[i]; c {
		case '*':
			if i+1 < len(g) && g[i+1] == '*' {
				i++
				if i+1 < len(g) && g[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}

// globMatch matches p against the glob; a glob without a slash matches the file name at any depth.
func globMatch(re *regexp.Regexp, glob, p string) bool {
	if !strings.Contains(strings.TrimSuffix(glob, "/"), "/") {
		return re.MatchString(path.Base(p)) || re.MatchString(p)
	}
	return re.MatchString(p)
}

func clip(s string) string {
	if utf8.RuneCountInString(s) > engine.MaxExcerpt {
		return string([]rune(s)[:engine.MaxExcerpt])
	}
	return s
}
