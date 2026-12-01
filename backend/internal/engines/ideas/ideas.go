package ideas

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/markdown/doc"
)

// Status is the ideas.status CHECK.
type Status string

// The idea statuses.
const (
	Proposed     Status = "proposed"
	Exploring    Status = "exploring"
	Deferred     Status = "deferred"
	Rejected     Status = "rejected"
	Abandoned    Status = "abandoned"
	OpenQuestion Status = "open_question"
	Implemented  Status = "implemented"
)

// Idea is one idea of a document, without the columns the adapter owns (repo, source content, doc id).
type Idea struct {
	Key, Title, Summary string
	Status              Status
	// Anchor is the anchor of the section the idea is in; Line is its 1-based line.
	Anchor string
	Line   int
	// Reasoning is why the idea is worth pursuing; WhyNot why it was rejected or put off.
	Reasoning, WhyNot, RevisitCondition string
	RelatedDecisionKey                  string
	RelatedPaths                        []string
	// Documents are the repository documents the idea's line links to; Milestone is the one its revisit condition
	// names, when the plans have it.
	Documents []RelatedDoc
	Milestone *Milestone
	Extractor string
	Basis     engine.Basis
}

// Option is one option of a decision found in the same document (the decisions engine's or the adapter's output).
type Option struct {
	DecisionKey string
	Title       string
	// Outcome is chosen, rejected, deferred or considered.
	Outcome string
	Reason  string
	Anchor  string
	Line    int
}

// Doc is one document's input.
type Doc struct {
	Path     string
	Text     string
	Sections []doc.Section
	// Lifecycle is lifecycle_base ("completed" makes the unchecked tasks abandoned ideas).
	Lifecycle string
	// LastChange is the commit time of the source's last change; zero when unknown.
	LastChange time.Time
	// Linked is true when another document links to the source.
	Linked  bool
	Options []Option
	// Milestones finds the milestone with an id ("M4b") in the repository's plans; nil when unknown.
	Milestones func(id string) (Milestone, bool)
	// Extracted are the ideas the source adapter already extracted (TODO/FIXME comments); they pass through, with
	// the abandoned rule applied.
	Extracted []Idea
}

var (
	bulletRe  = regexp.MustCompile(`^(\s*)(?:[-*+]|\d{1,3}[.)])\s+(?:\[([ xX])\]\s+)?(.*)$`)
	headingRe = regexp.MustCompile(`^\s{0,3}#{1,6}\s`)
	fenceRe   = regexp.MustCompile("^\\s{0,3}(```|~~~)")
	linkRe    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	numberRe  = regexp.MustCompile(`^[\d.]+\s+`)
)

// Derive returns the ideas of d, sorted by line then key, at most MaxIdeasPerDoc. tip is the commit time of the
// snapshot's tip (zero when unknown, which switches the abandoned rule off).
func Derive(d *Doc, tip time.Time) []Idea {
	lines := splitLines(d.Text)
	fenced := fencedLines(lines)
	var out []Idea
	used := map[string]int{}
	claimed := map[int]bool{}

	add := func(i Idea) {
		n := used[i.Key]
		used[i.Key] = n + 1
		if n > 0 {
			i.Key = i.Key + "-" + itoa(n+1)
		}
		out = append(out, i)
	}

	headingLines := map[int]bool{}
	for i := range d.Sections {
		if d.Sections[i].Level > 0 {
			headingLines[d.Sections[i].HeadingRange.StartLine] = true
		}
	}
	for _, s := range d.Sections {
		class, ok := classify(s.Heading)
		if !ok || s.Level == 0 {
			continue
		}
		end := s.Range.EndLine
		start := s.HeadingRange.EndLine + 1
		for _, it := range listItems(lines, fenced, headingLines, start, end) {
			if claimed[it.line] || it.checked {
				continue
			}
			claimed[it.line] = true
			idea, ok := fromItem(it, class, d)
			if !ok {
				continue
			}
			idea.Anchor = s.Anchor
			idea.Extractor, idea.Basis = ExtractorSection, engine.Inferred
			add(idea)
		}
	}

	// Non-chosen options of a decision: merged into the section idea of the same title, else a new idea.
	bySlug := map[string]int{}
	for i := range out {
		bySlug[slug(out[i].Title)] = i
	}
	for _, o := range d.Options {
		st, ok := optionStatus(o.Outcome)
		if !ok || strings.TrimSpace(o.Title) == "" {
			continue
		}
		if i, found := bySlug[slug(o.Title)]; found {
			out[i].RelatedDecisionKey = o.DecisionKey
			if out[i].Status == Proposed && st != Proposed {
				out[i].Status = st
			}
			if out[i].WhyNot == "" && st != Proposed {
				out[i].WhyNot = clip(o.Reason, MaxSummaryRunes)
			}
			continue
		}
		idea := Idea{
			Key:   "idea:" + slug(o.DecisionKey) + ":" + slug(o.Title),
			Title: clip(o.Title, MaxTitleRunes), Summary: clip(o.Title, MaxSummaryRunes), Status: st,
			Anchor: o.Anchor, Line: o.Line, RelatedDecisionKey: o.DecisionKey,
			Extractor: ExtractorMADR, Basis: engine.Observed,
		}
		if st == Proposed {
			idea.Reasoning = clip(o.Reason, MaxSummaryRunes)
		} else {
			idea.WhyNot = clip(o.Reason, MaxSummaryRunes)
		}
		add(idea)
	}

	// Unchecked tasks of a completed plan were never done.
	if d.Lifecycle == completedLifecycle {
		for _, it := range allItems(lines, fenced) {
			if !it.unchecked || claimed[it.line] {
				continue
			}
			title := clip(clean(it.text), MaxTitleRunes)
			if title == "" {
				continue
			}
			add(Idea{
				Key: "idea:task:" + slug(title), Title: title, Summary: "Unchecked task of a completed plan: " + clip(clean(it.text), MaxSummaryRunes),
				Status: Abandoned, Anchor: sectionAt(d.Sections, it.line), Line: it.line,
				Reasoning: "The plan is completed and this task was never checked off.",
				Extractor: ExtractorTask, Basis: engine.Inferred,
			})
		}
	}

	for _, e := range d.Extracted {
		add(e)
	}

	for i := range out {
		applyAbandoned(&out[i], d, tip)
	}
	slices.SortStableFunc(out, func(a, b Idea) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Key, b.Key))
	})
	if len(out) > MaxIdeasPerDoc {
		out = out[:MaxIdeasPerDoc]
	}
	return out
}

// applyAbandoned turns an open idea into an abandoned one when its source has not changed for AbandonedAfter before
// the tip and nothing links to it.
func applyAbandoned(i *Idea, d *Doc, tip time.Time) {
	switch i.Status {
	case Proposed, Exploring, Deferred, OpenQuestion:
	default:
		return
	}
	if d.Linked || d.LastChange.IsZero() || tip.IsZero() || tip.Sub(d.LastChange) <= AbandonedAfter {
		return
	}
	i.Status = Abandoned
	if i.Reasoning == "" {
		i.Reasoning = "Its source has not changed for more than 90 days and no document links to it."
	}
}

func optionStatus(outcome string) (Status, bool) {
	switch outcome {
	case "rejected":
		return Rejected, true
	case "deferred":
		return Deferred, true
	case "considered":
		return Proposed, true
	}
	return "", false
}

func classify(heading string) (Status, bool) {
	h := strings.TrimSpace(numberRe.ReplaceAllString(strings.TrimSpace(heading), ""))
	for _, c := range headingClasses {
		if c.re.MatchString(h) {
			return c.status, true
		}
	}
	return "", false
}

// item is one list item with its continuation lines joined.
type item struct {
	line      int
	text      string
	checked   bool // "- [x]"
	unchecked bool // "- [ ]"
}

func splitLines(s string) []string {
	ls := strings.Split(s, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimSuffix(l, "\r")
	}
	return ls
}

// fencedLines marks (1-based) the lines inside a fenced code block, fences included.
func fencedLines(lines []string) []bool {
	f := make([]bool, len(lines)+2)
	in := false
	var marker string
	for i, l := range lines {
		if m := fenceRe.FindStringSubmatch(l); m != nil {
			if !in {
				in, marker = true, m[1]
			} else if m[1] == marker {
				in = false
				f[i+1] = true
				continue
			}
		}
		f[i+1] = in
	}
	return f
}

// listItems returns the top-level list items on lines start..end (1-based, inclusive), stopping at a heading line.
func listItems(lines []string, fenced []bool, headings map[int]bool, start, end int) []item {
	var out []item
	base := -1
	for n := max(start, 1); n <= end && n <= len(lines); n++ {
		if headings[n] || fenced[n] || headingRe.MatchString(lines[n-1]) {
			if headings[n] || headingRe.MatchString(lines[n-1]) && !fenced[n] {
				break
			}
			continue
		}
		m := bulletRe.FindStringSubmatch(lines[n-1])
		if m == nil {
			// A continuation of the open item: indented or lazy text before a blank line.
			if len(out) > 0 && strings.TrimSpace(lines[n-1]) != "" && lineCount(out[len(out)-1].text) < maxItemLines {
				out[len(out)-1].text += " " + strings.TrimSpace(lines[n-1])
			}
			continue
		}
		indent := len(m[1])
		if base < 0 {
			base = indent
		}
		if indent > base && len(out) > 0 {
			out[len(out)-1].text += " " + strings.TrimSpace(m[3])
			continue
		}
		out = append(out, item{line: n, text: strings.TrimSpace(m[3]), checked: m[2] == "x" || m[2] == "X", unchecked: m[2] == " "})
	}
	return out
}

// allItems returns every list item outside code fences (one per line, no continuation).
func allItems(lines []string, fenced []bool) []item {
	var out []item
	for n, l := range lines {
		if fenced[n+1] {
			continue
		}
		if m := bulletRe.FindStringSubmatch(l); m != nil {
			out = append(out, item{line: n + 1, text: strings.TrimSpace(m[3]), checked: m[2] == "x" || m[2] == "X", unchecked: m[2] == " "})
		}
	}
	return out
}

func lineCount(s string) int { return strings.Count(s, " ")/20 + 1 }

// fromItem builds an idea from a list item under a heading of class def. A chosen option is not an idea.
func fromItem(it item, def Status, d *Doc) (Idea, bool) {
	text := clean(it.text)
	if text == "" {
		return Idea{}, false
	}
	var title, rest string
	status, explicit := def, false
	if t, w, r, ok := splitMarker(text); ok && def != OpenQuestion {
		// "Title. Chosen: reason", "Title. Rejected: reason" (the form of a decision's option list).
		if w.chosen {
			return Idea{}, false
		}
		title, rest, status, explicit = t, r, w.status, true
	} else {
		title, rest = splitTitle(text)
	}
	if explicit {
		// The marker settled the status.
	} else if w, after, ok := matchStatus(title); ok && rest != "" && strings.TrimSpace(after) == "" {
		// "Rejected: Redis. Too heavy." (the status leads) or "Redis: rejected. Too heavy."
		if w.chosen {
			return Idea{}, false
		}
		status, explicit = w.status, true
		title, rest = splitTitle(rest)
	} else if w, after, ok := matchStatus(rest); ok {
		if w.chosen {
			return Idea{}, false
		}
		status, explicit = w.status, true
		rest = strings.TrimLeft(after, " .,:;-—–")
	}
	if !explicit && strings.HasSuffix(strings.TrimSpace(text), "?") && def == Proposed {
		status = OpenQuestion
	}
	revisit, desc, reason := splitRest(rest, explicit)
	title = clip(strings.Trim(title, " .:;-—–"), MaxTitleRunes)
	if title == "" {
		return Idea{}, false
	}
	idea := Idea{
		Key: "idea:" + slug(title), Title: title, Summary: clip(desc, MaxSummaryRunes), Status: status,
		Line: it.line, RevisitCondition: revisit, Documents: linksOf(it.text, d.Path),
	}
	if id := MilestoneID(revisit); id != "" && d.Milestones != nil {
		if m, ok := d.Milestones(id); ok {
			idea.Milestone = &m
		}
	}
	switch status {
	case Rejected, Deferred, Abandoned:
		idea.WhyNot = reason
	default:
		idea.Reasoning = reason
	}
	return idea, true
}

// splitMarker finds the first ". " or "; " whose following text starts with a status word that ends at ":", ",",
// "." or the end of the text ("Use Postgres. Later we may add Redis." has no marker). It returns the title before it,
// the word and the reason after it.
func splitMarker(s string) (title string, w statusMatch, reason string, ok bool) {
	for i := 0; i+2 <= len(s); i++ {
		if (s[i] != '.' && s[i] != ';') || s[i+1] != ' ' || i == 0 {
			continue
		}
		after := strings.TrimLeft(s[i+2:], " ")
		for _, sw := range statusWords {
			loc := sw.re.FindStringIndex(after)
			if loc == nil {
				continue
			}
			tail := after[loc[1]:]
			if tail != "" && !strings.ContainsRune(":,.", rune(tail[0])) {
				continue
			}
			t := strings.TrimSpace(s[:i])
			if t == "" {
				continue
			}
			return t, sw, strings.TrimLeft(tail, " .,:;-—–"), true
		}
	}
	return "", statusMatch{}, "", false
}

type statusMatch = struct {
	re     *regexp.Regexp
	status Status
	chosen bool
}

// matchStatus finds an explicit status word at the start of s and returns the rest.
func matchStatus(s string) (statusMatch, string, bool) {
	s = strings.TrimSpace(s)
	for _, w := range statusWords {
		if loc := w.re.FindStringIndex(s); loc != nil {
			return w, s[loc[1]:], true
		}
	}
	return statusMatch{}, "", false
}

// splitTitle splits "Title: rest", "Title - rest" or "Title. rest"; with none of those the first sentence (at most
// 80 runes) is the title.
func splitTitle(s string) (title, rest string) {
	best := -1
	sep := 0
	for _, p := range []string{": ", " — ", " – ", " - "} {
		if i := strings.Index(s, p); i > 0 && (best < 0 || i < best) {
			best, sep = i, len(p)
		}
	}
	if best > 0 && len([]rune(s[:best])) <= 100 {
		return strings.TrimSpace(s[:best]), strings.TrimSpace(s[best+sep:])
	}
	if i := strings.Index(s, ". "); i > 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
	}
	return strings.TrimSpace(s), ""
}

// revisitAndReason takes the first sentence with a revisit condition out of rest; what remains is the reason.
func revisitAndReason(rest string) (revisit, reason string) {
	var keep []string
	for _, sent := range sentences(rest) {
		if revisit == "" {
			for _, re := range revisitPatterns {
				if m := re.FindStringSubmatch(sent); m != nil {
					revisit = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(m[1]), ".;!"))
					break
				}
			}
			if revisit != "" {
				continue
			}
		}
		keep = append(keep, sent)
	}
	return clip(revisit, MaxSummaryRunes), clip(strings.Join(keep, " "), MaxSummaryRunes)
}

// splitRest sorts the sentences of an idea's text after its title: the revisit condition, the reason it was not
// taken (only one that is stated: after an explicit status word, or a sentence with "because", "not now",
// "deferred until" or "the owner has not decided"), the sentences that only point at other documents (left out, they
// come back as related documents), and the description, which is what remains.
func splitRest(rest string, explicit bool) (revisit, desc, reason string) {
	revisit, _ = revisitAndReason(rest)
	var d, r []string
	revisitDone := false
	for _, sent := range sentences(rest) {
		if !revisitDone {
			found := false
			for _, re := range revisitPatterns {
				if re.MatchString(sent) {
					found = true
					break
				}
			}
			if found {
				revisitDone = true
				continue
			}
		}
		switch {
		case isLinkSentence(sent):
		case explicit || reasonRe.MatchString(sent):
			r = append(r, sent)
		default:
			d = append(d, sent)
		}
	}
	return revisit, clip(strings.Join(d, " "), MaxSummaryRunes), clip(strings.Join(r, " "), MaxSummaryRunes)
}

func sentences(s string) []string {
	var out []string
	for s = strings.TrimSpace(s); s != ""; {
		i := strings.Index(s, ". ")
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, strings.TrimSpace(s[:i+1]))
		s = strings.TrimSpace(s[i+2:])
	}
	return out
}

// clean removes inline Markdown from an item's text.
func clean(s string) string {
	s = linkRe.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("**", "", "__", "", "`", "", "~~", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// slug lower-cases s and joins its letters and digits with hyphens.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		} else {
			dash = true
		}
	}
	if b.Len() > 60 {
		return strings.TrimRight(b.String()[:60], "-")
	}
	return b.String()
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// sectionAt names the anchor of the innermost section holding line.
func sectionAt(secs []doc.Section, line int) string {
	best, bestStart := "", -1
	for _, s := range secs {
		if s.Range.StartLine <= line && line <= s.Range.EndLine && s.Range.StartLine > bestStart {
			best, bestStart = s.Anchor, s.Range.StartLine
		}
	}
	return best
}

// WantsText reports whether the document's text can give ideas: a heading that is an idea heading, or unchecked
// tasks in a completed plan. The adapter reads the bytes only then.
func WantsText(secs []doc.Section, uncheckedInCompletedPlan bool) bool {
	if uncheckedInCompletedPlan {
		return true
	}
	for i := range secs {
		if _, ok := classify(secs[i].Heading); ok && secs[i].Level > 0 {
			return true
		}
	}
	return false
}
