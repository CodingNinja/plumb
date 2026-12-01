package capsule

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/sanitize"
)

// section is one capsule section before packing. lines are rendered lines; a section with a title prints it on a line
// of its own first.
type section struct {
	id    string
	title string
	lines []string
	// reserve is the number of leading lines that are never truncated away.
	reserve int
	taken   int
	// showTrunc prints the title and a truncation line although no line fits.
	showTrunc bool
}

// JSONSection is one section of the JSON form.
type JSONSection struct {
	ID        string   `json:"id"`
	Lines     []string `json:"lines"`
	Total     int      `json:"total"`
	Truncated int      `json:"truncated"`
}

// JSONCapsule is the JSON form of a capsule.
type JSONCapsule struct {
	Name          string        `json:"name"`
	AsOf          string        `json:"as_of"`
	Budget        int           `json:"budget_tokens"`
	TokenEstimate int           `json:"token_estimate"`
	Hash          string        `json:"capsule_hash"`
	Notice        string        `json:"notice"`
	Sections      []JSONSection `json:"sections"`
}

// Hash is the capsule_hash over the inputs and the budget: agents cache on it.
func Hash(in *Inputs, budget int) string {
	b, err := json.Marshal(struct {
		V      int
		Budget int
		In     *Inputs
	}{Version, ClampBudget(budget), in}, json.Deterministic(true))
	if err != nil {
		// Inputs holds only strings, ints and bools: marshalling cannot fail.
		panic(fmt.Sprintf("capsule: hash: %v", err))
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Build composes the capsule. It never exceeds the (clamped) budget.
func Build(in *Inputs, budget int) Capsule {
	budget = ClampBudget(budget)
	hash := Hash(in, budget)
	maxChars := maxCharsFor(budget)

	var dropped int
	idLines := identityLines(in, &dropped)
	secs := []*section{
		sourceSection(in, &dropped),
		nonFactSection(in, &dropped),
		constraintSection(in),
		decisionSection(in),
		entrySection(in, &dropped),
		directiveSection(in, &dropped),
		issueSection(in),
		questionSection(in),
		changeSection(in, &dropped),
	}
	if dropped > 0 {
		secs[0].lines = append(secs[0].lines, sanitize.Count(dropped))
	}

	// The header's token count is filled last; reserve the width of the budget's digits.
	width := len(strconv.Itoa(budget))
	used := 0
	for _, l := range idLines {
		used += lineCost(l)
	}
	used += width // the digits of the estimate inside the header
	avail := maxChars

	// Reserved lines: Known non-facts keep at least MinNonFacts lines (or all when fewer).
	nf := secs[1]
	if len(nf.lines) > 0 {
		k := min(MinNonFacts, len(nf.lines))
		nf.reserve = k
		left := avail - used - lineCost(nf.title)
		per := max(60, left/max(1, k+1)-1)
		for i := range k {
			nf.lines[i] = clip(nf.lines[i], min(MaxLineRunes, per))
		}
		used += lineCost(nf.title)
		for i := range k {
			used += lineCost(nf.lines[i])
		}
		nf.taken = k
	}
	if nf.taken < len(nf.lines) {
		// An upper bound: the final count has at most as many digits.
		used += lineCost(truncLine(nf, len(nf.lines)-nf.taken))
	}

	for _, s := range secs {
		n := len(s.lines)
		for i := s.taken; i < n; i++ {
			need := lineCost(s.lines[i])
			if i == 0 && s.title != "" {
				need += lineCost(s.title)
			}
			if i < n-1 && s != nf {
				need += lineCost(truncLine(s, n-i-1))
			}
			if used+need > avail {
				break
			}
			used += lineCost(s.lines[i])
			if i == 0 && s.title != "" {
				used += lineCost(s.title)
			}
			s.taken = i + 1
		}
		if s.taken == 0 && n > 0 && s.id != SecSources {
			// Nothing fit: the section may still say that it exists.
			t := lineCost(truncLine(s, n)) + lineCost(s.title)
			if used+t <= avail {
				used += t
				s.showTrunc = true
			}
		}
	}

	est := 0
	var md string
	for range 4 {
		md = render(in, idLines, secs, est, budget)
		next := Tokens(utf8.RuneCountInString(md))
		if next == est {
			break
		}
		est = next
	}
	// Safety net: trim whole trailing sections' lines until the estimate fits (never expected).
	for est > budget {
		trimmed := false
		for i := len(secs) - 1; i >= 0; i-- {
			if secs[i].taken > secs[i].reserve {
				secs[i].taken--
				trimmed = true
				break
			}
		}
		if !trimmed {
			break
		}
		md = render(in, idLines, secs, est, budget)
		est = Tokens(utf8.RuneCountInString(md))
	}
	md = render(in, idLines, secs, est, budget)
	est = Tokens(utf8.RuneCountInString(md))

	js := JSONCapsule{Name: displayName(in), AsOf: in.Identity.AsOf, Budget: budget, TokenEstimate: est, Hash: hash, Notice: Notice}
	idOut := slices.Clone(idLines)
	idOut[0] = strings.Replace(idOut[0], "\x00", strconv.Itoa(est), 1)
	js.Sections = append(js.Sections, JSONSection{ID: SecIdentity, Lines: idOut, Total: len(idOut)})
	for _, s := range secs {
		if len(s.lines) == 0 || s.taken == 0 && !s.showTrunc {
			continue
		}
		js.Sections = append(js.Sections, JSONSection{
			ID: s.id, Lines: slices.Clone(s.lines[:s.taken]), Total: len(s.lines), Truncated: len(s.lines) - s.taken,
		})
	}
	jb, err := json.Marshal(js, json.Deterministic(true))
	if err != nil {
		panic(fmt.Sprintf("capsule: json: %v", err))
	}
	return Capsule{Markdown: md, JSON: jb, TokenEstimate: est, Hash: hash}
}

func maxCharsFor(budget int) int {
	n := budget * estDen / estNum
	for Tokens(n+1) <= budget {
		n++
	}
	for n > 0 && Tokens(n) > budget {
		n--
	}
	return n
}

// lineCost is a line's runes plus its newline.
func lineCost(l string) int { return utf8.RuneCountInString(l) + 1 }

func truncLine(s *section, n int) string {
	return "… " + strconv.Itoa(n) + " more (get_context section=" + s.id + ")"
}

func render(in *Inputs, idLines []string, secs []*section, est, budget int) string {
	var b strings.Builder
	for i, l := range idLines {
		if i == 0 {
			l = strings.Replace(l, "\x00", strconv.Itoa(est), 1)
		}
		b.WriteString(l)
		b.WriteByte('\n')
	}
	for _, s := range secs {
		if len(s.lines) == 0 {
			continue
		}
		if s.taken == 0 && !s.showTrunc {
			continue
		}
		if s.title != "" {
			b.WriteString(s.title)
			b.WriteByte('\n')
		}
		for _, l := range s.lines[:s.taken] {
			b.WriteString(l)
			b.WriteByte('\n')
		}
		if s.taken < len(s.lines) {
			b.WriteString(truncLine(s, len(s.lines)-s.taken))
			b.WriteByte('\n')
		}
	}
	_ = in
	_ = budget
	return b.String()
}

// ---- sanitising and quoting -------------------------------------------------------------------------------------

// quote returns s inside quotation marks: control and bidi characters removed, inner quotes softened, whitespace
// collapsed and the length capped. Prose is only ever shown this way, never as an instruction.
func quote(s string, limit int) string {
	return `"` + cleanText(s, limit) + `"`
}

func cleanText(s string, limit int) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case r == '"':
			r = '\''
		case unicode.IsSpace(r):
			space = true
			continue
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r):
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return clip(b.String(), limit)
}

// clip shortens s to at most n runes, ending with "…" when it cut.
func clip(s string, n int) string {
	if n < 1 || utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:max(0, n-1)]) + "…"
}

func displayName(in *Inputs) string {
	return sanitize.Name(in.Identity.Name, sanitize.RepositoryFallback)
}

// tag is the "[basis]" chip of a line.
func tag(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	return " [" + strings.Join(kept, "; ") + "]"
}

func pathOrDrop(p string, dropped *int) (string, bool) {
	if sanitize.Valid(p) {
		return p, true
	}
	*dropped++
	return "", false
}

// ---- sections ---------------------------------------------------------------------------------------------------

func identityLines(in *Inputs, dropped *int) []string {
	id := &in.Identity
	name := displayName(in)
	roots, drop := sanitize.Paths(id.Roots)
	*dropped += drop
	shown := roots
	if len(shown) > 2 {
		shown = shown[:2]
	}
	rootText := strings.Join(shown, " ")
	if len(roots) > len(shown) {
		rootText += " +" + strconv.Itoa(len(roots)-len(shown)) + " more"
	}
	snap := cleanText(id.Snapshot, 60)
	head := "<!-- plumb capsule " + name + " @ " + snap + " · " + cleanText(id.AsOf, 24) + " · ≈\x00 tokens · " + Notice + " -->"
	title := "# " + name
	if rootText != "" {
		title += " (" + rootText + ")"
	}
	status := "Status: " + cleanText(id.Status, 24)
	if rootText != "" {
		status += " · " + rootText
	}
	status += fmt.Sprintf(" · %d docs · %d source files", id.Docs, id.Files)
	if id.OpenHigh > 0 {
		status += fmt.Sprintf(" · %d open high finding", id.OpenHigh)
		if id.OpenHigh > 1 {
			status += "s"
		}
	}
	return []string{head, title, status}
}

func sourceSection(in *Inputs, dropped *int) *section {
	s := &section{id: SecSources}
	for i := range in.Sources {
		d := &in.Sources[i]
		p, ok := pathOrDrop(d.Path, dropped)
		if !ok {
			continue
		}
		if d.Distrust == "" {
			ver := ""
			if d.Verified != "" {
				ver = "verified " + cleanText(d.Verified, 40)
			}
			s.lines = append(s.lines, "Source of truth: "+p+" ("+joinNonEmpty(", ", cleanText(d.Intent, 24), cleanText(d.Band, 12), ver)+")"+tag(basisOr(d.Basis)))
			continue
		}
		reason := cleanText(d.Distrust, 24)
		if d.ReplacedBy != "" {
			if rp, ok := pathOrDrop(d.ReplacedBy, dropped); ok {
				reason += " by " + rp
			}
		}
		s.lines = append(s.lines, "Do not trust: "+p+" ("+reason+")"+tag(basisOr(d.Basis)))
	}
	// Sources first, then do-not-trust, each in input order.
	slices.SortStableFunc(s.lines, func(a, b string) int {
		return boolInt(strings.HasPrefix(a, "Do not trust")) - boolInt(strings.HasPrefix(b, "Do not trust"))
	})
	return s
}

func nonFactSection(in *Inputs, dropped *int) *section {
	s := &section{id: SecNonFacts}
	if len(in.Refutations) == 0 {
		return s
	}
	s.title = "Known non-facts:"
	for i := range in.Refutations {
		r := &in.Refutations[i]
		stmt := strings.TrimSpace(joinNonEmpty(" ", r.Subject, r.Predicate, r.Object))
		l := "- ✕ REFUTED: " + quote(stmt, MaxQuoteRunes)
		if r.Reason != "" {
			l += " — " + quote(r.Reason, MaxQuoteRunes)
		}
		by := joinNonEmpty(", ", cleanText(r.Actor, 24), cleanText(r.Date, 16))
		if by != "" {
			l += " (" + by + ")"
		}
		if r.Correct != "" {
			l += "; correct: " + quote(r.Correct, MaxQuoteRunes)
		}
		if len(r.RestatedIn) > 0 {
			kept, drop := sanitize.Paths(r.RestatedIn)
			*dropped += drop
			if len(kept) > 3 {
				kept = kept[:3]
			}
			if len(kept) > 0 {
				l += "; still restated in " + strings.Join(kept, ", ")
			}
		}
		s.lines = append(s.lines, l+" [judged]")
	}
	return s
}

func constraintSection(in *Inputs) *section {
	s := &section{id: SecConstraints}
	if len(in.Constraints) == 0 {
		return s
	}
	cs := slices.Clone(in.Constraints)
	// Rules keep the order of their instruction file; the other ranks list the best-evidenced first.
	slices.SortStableFunc(cs, func(a, b Constraint) int {
		if a.Rank != b.Rank {
			return a.Rank - b.Rank
		}
		if a.Rule || b.Rule {
			return 0
		}
		if a.EvidenceRows != b.EvidenceRows {
			return b.EvidenceRows - a.EvidenceRows
		}
		return strings.Compare(a.Text, b.Text)
	})
	s.title = "Constraints:"
	for i := range cs {
		c := &cs[i]
		if c.Rule {
			src := ""
			if p, _, _ := strings.Cut(c.Source, ":"); sanitize.Valid(p) {
				src = " — " + cleanText(c.Source, 80)
			}
			s.lines = append(s.lines, "- "+quote(c.Text, MaxQuoteRunes)+src+tag("instruction"))
			continue
		}
		strength := effectiveAssertion(c)
		extra := ""
		if strength != "asserted" {
			extra = strength
		}
		if c.Changed {
			extra = joinNonEmpty("; ", extra, "evidence changed since verification")
		}
		loc := ""
		if c.EvidenceLoc != "" && sanitize.Valid(strings.SplitN(c.EvidenceLoc, ":", 2)[0]) {
			loc = c.EvidenceLoc
		}
		src := ""
		if c.Source != "" {
			src = " — " + cleanText(c.Source, 80)
		}
		s.lines = append(s.lines, "- "+quote(c.Text, MaxQuoteRunes)+src+tag(joinNonEmpty(": ", cleanText(c.State, 16), loc), extra))
	}
	return s
}

// effectiveAssertion caps an investigation claim at hedged unless it is verified (P8: certainty is preserved, never
// raised).
func effectiveAssertion(c *Constraint) string {
	a := c.Assertion
	if a == "" {
		a = "asserted"
	}
	if c.Investigation && c.State != "verified" && a == "asserted" {
		return "hedged"
	}
	return a
}

func decisionSection(in *Inputs) *section {
	s := &section{id: SecDecisions}
	if len(in.Decisions) == 0 {
		return s
	}
	var acc, rest []string
	for i := range in.Decisions {
		d := &in.Decisions[i]
		src := ""
		if d.Source != "" {
			src = " [" + cleanText(d.Source, 80) + "]"
		}
		if d.Status == "accepted" {
			acc = append(acc, "- Accepted: "+quote(d.Title, MaxQuoteRunes)+src)
			continue
		}
		l := "- Rejected/deferred: " + quote(d.Title, MaxQuoteRunes)
		if d.Reason != "" {
			l += " — " + quote(d.Reason, MaxQuoteRunes) + "."
		}
		if d.Revisit != "" {
			l += " Revisit when " + quote(d.Revisit, MaxQuoteRunes) + "."
		}
		rest = append(rest, l+src)
	}
	s.title = "Decisions:"
	s.lines = append(acc, rest...)
	return s
}

func entrySection(in *Inputs, dropped *int) *section {
	s := &section{id: SecEntryPoints}
	eps := slices.Clone(in.EntryPoints)
	slices.SortStableFunc(eps, func(a, b EntryPoint) int {
		if a.Inbound != b.Inbound {
			return b.Inbound - a.Inbound
		}
		return strings.Compare(a.Name, b.Name)
	})
	var items []string
	for i := range eps {
		if len(items) == MaxEntryPoints {
			break
		}
		e := &eps[i]
		name := strings.ReplaceAll(strings.TrimSuffix(e.Name, "()"), "::", ".")
		if !sanitize.Valid(name) || !sanitize.Valid(e.Path) {
			*dropped++
			continue
		}
		items = append(items, name+" ("+e.Path+":"+strconv.Itoa(e.Line)+")")
	}
	if len(items) == 0 {
		return s
	}
	// One line per entry point so that truncation counts them; the first carries the label.
	for i, it := range items {
		if i == 0 {
			s.lines = append(s.lines, "Entry points: "+it)
		} else {
			s.lines = append(s.lines, "  "+it)
		}
	}
	return s
}

func directiveSection(in *Inputs, dropped *int) *section {
	s := &section{id: SecInstructions}
	for i := range in.Directives {
		d := &in.Directives[i]
		p, ok := pathOrDrop(d.Path, dropped)
		if !ok {
			continue
		}
		c := ""
		if d.Conflict {
			c = "conflict"
		}
		s.lines = append(s.lines, "Instructions in scope: "+p+" — "+quote(d.Text, MaxQuoteRunes)+tag("observed", c))
	}
	return s
}

func issueSection(in *Inputs) *section {
	s := &section{id: SecIssues}
	for i := range in.Findings {
		f := &in.Findings[i]
		if f.ClosedViaCompanion {
			s.lines = append(s.lines, "Known issues: closed via iPhone: "+quote(f.Reason, MaxQuoteRunes)+" — "+quote(f.Title, MaxQuoteRunes))
			continue
		}
		s.lines = append(s.lines, "Known issues: "+quote(f.Title, MaxQuoteRunes)+tag(cleanText(f.Basis, 12), cleanText(f.Severity, 10)))
	}
	return s
}

func questionSection(in *Inputs) *section {
	s := &section{id: SecQuestions}
	for i := range in.Questions {
		q := &in.Questions[i]
		l := "Open questions: " + quote(q.Text, MaxQuoteRunes)
		if q.Revisit != "" {
			l += " Revisit when " + quote(q.Revisit, MaxQuoteRunes) + "."
		}
		s.lines = append(s.lines, l+tag(cleanText(q.Basis, 12)))
	}
	return s
}

func changeSection(in *Inputs, dropped *int) *section {
	s := &section{id: SecChanges}
	for i := range in.RecentChanges {
		c := &in.RecentChanges[i]
		p, ok := pathOrDrop(c.Path, dropped)
		if !ok {
			continue
		}
		s.lines = append(s.lines, "Recent changes: "+p+" changed in "+cleanText(c.Ref, 12)+" ("+cleanText(c.Date, 16)+")")
	}
	return s
}

func basisOr(b string) string {
	if b == "" {
		return "observed"
	}
	return cleanText(b, 12)
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
