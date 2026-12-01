package adr

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/markdown/doc"
)

// record is a decision with the keys of the ADRs it supersedes.
type record struct {
	contract.DecisionRecord
	supersedes []string
}

var (
	fileNumber    = regexp.MustCompile(`(?i)^(?:adr[-_ ]?)?(\d+)(?:\D|$)`)
	headNumber    = regexp.MustCompile(`(?i)^(?:ADR[-\s_]*(\d+)|(\d+)\.)\s*[:.\-–—]?\s*`)
	statusLine    = regexp.MustCompile(`(?im)^[\s>*_+-]*status\**\s*:\**\s*(.+)$`)
	dateLine      = regexp.MustCompile(`(?im)^[\s>*_+-]*date\**\s*:\**\s*(.+)$`)
	supersededBy  = regexp.MustCompile(`(?i)\bsuperseded\b[^\n]*?\bby\b[^\n]*?ADR[-\s_#]*(\d+)`) // "Superseded [on <date>] by ADR-n"
	supersedesLn  = regexp.MustCompile(`(?im)^[\s>*_+-]*(?:\**status\**\s*:\s*)?\**supersedes\b[^\n]*$`)
	adrRef        = regexp.MustCompile(`(?i)ADR[-\s_#]*(\d+)`)
	mdLink        = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	emphasis      = strings.NewReplacer("**", "", "__", "", "`", "")
	spaces        = regexp.MustCompile(`\s+`)
	dateLayouts   = []string{"2006-01-02", "2006/01/02", "2006.01.02", "January 2, 2006", "Jan 2, 2006", "2 January 2006", "2 Jan 2006", "January 2 2006", "02 Jan 2006"}
	statusHeading = []string{"status"}
)

// Section heading names, lower case.
var (
	contextNames      = []string{"context", "context and problem statement", "background"}
	decisionNames     = []string{"decision", "decision outcome", "the decision", "decisions"}
	consequenceNames  = []string{"consequences"}
	optionNames       = []string{"considered options", "options", "options considered", "alternatives", "alternatives considered", "other options", "other choices"}
	whyNames          = []string{"why", "rationale"}
	prosConsNames     = []string{"pros and cons of the options"}
	dateHeading       = []string{"date"}
	problemStatements = "context and problem statement"
)

// decisionOf builds the decision of one ADR, or reports false when the file
// is not a decision: a README, index or template, or a file without a number
// and without a decision's shape (decisions/fp-20-root-decision-keys.md).
func decisionOf(in *contract.Input, out *contract.Output) (record, bool) {
	src := string(in.Bytes)
	secs := out.Sections
	base := in.Path.Base()
	stem := strings.TrimSuffix(base, in.Path.Ext())
	if notDecision.MatchString(stem) {
		return record{}, false
	}
	title, titleSec := headline(secs, out.Content.Title)
	num, width := numberOf(base, title)
	var key string
	var hint headingHint
	if num != "" {
		key = keyPrefix + num
		title = stripNumber(title)
	} else {
		if key = stemKey(stem); key == "" {
			return record{}, false
		}
		if titleSec < 0 {
			title, titleSec = firstHeading(secs, title)
		}
		title, hint = unnumberedTitle(title, stem)
	}

	// The text between the title and the first sub-heading, where Nygard's
	// "Status: …" lines live, and the front matter.
	pre := preface(src, secs, titleSec, out.Content.Frontmatter)
	body := afterFrontmatter(src, out.Content.Frontmatter)
	var r record
	r.Key, r.Title, r.SourceKind = key, title, contract.DecisionFromADR
	r.Extractor, r.Basis, r.Options = RuleDecision, doc.BasisObserved, []contract.DecisionOption{}
	if titleSec >= 0 {
		r.SourceAnchor, r.SourceRange = secs[titleSec].Anchor, secs[titleSec].Range
	}

	statusText := frontValue(out.Content.Frontmatter, "status")
	if statusText == "" {
		statusText = bodyOf(src, secs, statusHeading)
	}
	if statusText == "" {
		statusText = firstMatch(statusLine, pre)
	}
	r.Status = statusOf(statusText)
	if r.Status == contract.DecisionUnknown && hint.status != "" {
		statusText, r.Status = hint.statusText, hint.status
	}

	dateText := frontValue(out.Content.Frontmatter, "date")
	if dateText == "" {
		dateText = firstMatch(dateLine, pre)
	}
	if dateText == "" {
		dateText = bodyOf(src, secs, dateHeading)
	}
	r.DecidedAt = dateOf(dateText)
	if r.DecidedAt.IsZero() {
		r.DecidedAt = hint.date
	}
	if r.DecidedAt.IsZero() {
		r.DecidedAt = fileDate(base)
	}

	r.Context = orLabelled(bodyOf(src, secs, contextNames), body, contextNames)
	r.DecisionText = orLabelled(bodyOf(src, secs, decisionNames), body, decisionNames)
	r.Consequences = orLabelled(bodyOf(src, secs, consequenceNames), body, consequenceNames)
	if s := findSection(secs, []string{problemStatements}); s >= 0 {
		r.Question = firstParagraph(sectionText(src, secs, s))
	}
	if num == "" && r.DecisionText == "" {
		r.DecisionText = bodyOf(src, secs, decisionNames, decisionHeadingLead)
	}
	if num == "" && r.DecisionText == "" && r.Context == "" && statusText == "" && !inDecisionFolder(in.Path.String()) {
		// No number, not filed directly in a decisions folder, and nothing
		// that reads as a decision: a ledger entry or notes kept in a
		// subfolder (decisions/verify/V1.md).
		return record{}, false
	}

	links := statusText + "\n" + pre
	if m := supersededBy.FindStringSubmatch(links); m != nil {
		r.SupersededByKey = keyPrefix + pad(m[1], width)
		r.Status = contract.DecisionSuperseded
	}
	for _, ln := range supersedesLn.FindAllString(pre+"\n"+statusText, -1) {
		for _, m := range adrRef.FindAllStringSubmatch(ln, -1) {
			k := keyPrefix + pad(m[1], width)
			if k != key && !slices.Contains(r.supersedes, k) {
				r.supersedes = append(r.supersedes, k)
			}
		}
	}

	r.Options, r.RationaleQuote = optionsOf(src, secs, r.DecisionText, r.Status)
	if r.RationaleQuote == "" {
		r.RationaleQuote = orLabelled(bodyOf(src, secs, whyNames), body, whyNames)
	}
	return r, true
}

// headline returns the title heading text and the index of its section: the
// first level-1 heading, else the content title.
func headline(secs []doc.Section, fallback string) (string, int) {
	for i := range secs {
		if secs[i].Level == 1 {
			return secs[i].Heading, i
		}
	}
	return fallback, -1
}

// numberOf returns the ADR number as written in the file name (zero padding
// kept), else in the heading, with the digit width of the file name's number.
// A leading date (2026-11-27-x.md) is a date, not a number.
func numberOf(base, title string) (string, int) {
	if m := fileNumber.FindStringSubmatch(base); m != nil && fileDate(base).IsZero() {
		return m[1], len(m[1])
	}
	if m := headNumber.FindStringSubmatch(strings.TrimSpace(title)); m != nil {
		n := m[1] + m[2]
		return n, len(n)
	}
	return "", 0
}

func stripNumber(title string) string {
	t := strings.TrimSpace(title)
	if m := headNumber.FindString(t); m != "" {
		if rest := strings.TrimSpace(t[len(m):]); rest != "" {
			return rest
		}
	}
	return t
}

// pad left-pads a number with zeros to width.
func pad(n string, width int) string {
	if len(n) >= width {
		return n
	}
	return strings.Repeat("0", width-len(n)) + n
}

// preface is the front matter and the text of the title section before its
// first sub-heading.
func preface(src string, secs []doc.Section, titleSec int, fm *doc.Frontmatter) string {
	start := 0
	if fm != nil {
		start = min(fm.Range.EndByte, len(src))
	}
	end := len(src)
	for i := max(titleSec+1, 0); i < len(secs); i++ {
		if secs[i].Level >= 2 {
			end = secs[i].Range.StartByte
			break
		}
	}
	if titleSec >= 0 {
		start = max(start, secs[titleSec].HeadingRange.EndByte)
	}
	if start >= end || end > len(src) {
		return ""
	}
	return src[start:end]
}

// sectionText is the text of section i up to the next heading.
func sectionText(src string, secs []doc.Section, i int) string {
	start := secs[i].HeadingRange.EndByte
	end := len(src)
	if i+1 < len(secs) {
		end = secs[i+1].Range.StartByte
	}
	if start >= end || end > len(src) {
		return ""
	}
	return strings.TrimSpace(src[start:end])
}

// findSection returns the first section (level 2-6) whose normalised heading
// is in names, or -1. With a lead pattern, a heading that starts with one of
// the names followed by more words ("Decisions (by convention)") also counts.
func findSection(secs []doc.Section, names []string, lead ...*regexp.Regexp) int {
	for i := range secs {
		if secs[i].Level < 2 {
			continue
		}
		h := normHeading(secs[i].Heading)
		if slices.Contains(names, h) || (len(lead) > 0 && lead[0].MatchString(h)) {
			return i
		}
	}
	return -1
}

func bodyOf(src string, secs []doc.Section, names []string, lead ...*regexp.Regexp) string {
	if i := findSection(secs, names, lead...); i >= 0 {
		return sectionText(src, secs, i)
	}
	return ""
}

func normHeading(h string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimRight(strings.TrimSpace(emphasis.Replace(h)), ":")))
}

func firstMatch(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func firstParagraph(s string) string {
	para, _, _ := strings.Cut(strings.TrimSpace(s), "\n\n")
	return collapse(para)
}

func collapse(s string) string { return strings.TrimSpace(spaces.ReplaceAllString(s, " ")) }

// plain removes Markdown links and emphasis.
func plain(s string) string { return collapse(emphasis.Replace(mdLink.ReplaceAllString(s, "$1"))) }

func frontValue(fm *doc.Frontmatter, key string) string {
	if v, ok := fm.Lookup(key); ok && v.Kind != doc.ValueNull && len(v.Items) == 0 && len(v.Fields) == 0 {
		return strings.TrimSpace(v.Text)
	}
	return ""
}

// statusOf maps the words of a status to the decisions.status values.
func statusOf(text string) contract.DecisionStatus {
	t := strings.ToLower(plain(firstLine(text)))
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(t, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("superseded", "replaced by", "obsoleted"):
		return contract.DecisionSuperseded
	case has("reverted"):
		return contract.DecisionReverted
	case has("rejected", "declined"):
		return contract.DecisionRejected
	case has("deferred", "postponed"):
		return contract.DecisionDeferred
	case has("proposed", "draft", "pending", "under discussion", "under review"):
		return contract.DecisionProposed
	case has("accepted", "approved", "adopted", "decided", "implemented"):
		return contract.DecisionAccepted
	}
	return contract.DecisionUnknown
}

func firstLine(s string) string {
	for l := range strings.SplitSeq(s, "\n") {
		if strings.TrimSpace(l) != "" {
			return l
		}
	}
	return ""
}

// dateOf parses the first date of text (UTC), or returns the zero time.
func dateOf(text string) time.Time {
	t := plain(firstLine(text))
	if t == "" {
		return time.Time{}
	}
	t = strings.Trim(t, " .")
	// A time or suffix after the date ("2020-01-02T10:00:00Z", "2020-01-02 (revised)").
	cands := []string{t}
	if len(t) >= 10 {
		cands = append(cands, t[:10])
	}
	if i := strings.IndexAny(t, "(,;"); i > 0 && !strings.HasPrefix(t[i:], ", 2") {
		cands = append(cands, strings.TrimSpace(t[:i]))
	}
	for _, c := range cands {
		for _, l := range dateLayouts {
			if d, err := time.Parse(l, c); err == nil {
				return d.UTC()
			}
		}
	}
	return time.Time{}
}
