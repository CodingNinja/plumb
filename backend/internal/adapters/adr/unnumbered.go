package adr

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/markdown/doc"
)

// Decisions without a number (decisions/fp-20-root-decision-keys.md): a file
// such as decisions/ui-02-mark-legend.md is keyed by its file stem,
// "decision:ui-02-mark-legend". The key must never change once judgments
// hang on it, so it depends on the file name only, never on the content.
const stemPrefix = "decision:"

var (
	// notDecision is a file stem that is never a decision: a folder's README
	// or index, or a template to copy.
	notDecision = regexp.MustCompile(`(?i)^(?:readme|index|_index|toc|contents)$|(?:^|[-_. ])template(?:$|[-_. ])`)
	// datePrefix is a file name that starts with a date (2026-11-27-x.md).
	datePrefix = regexp.MustCompile(`^(\d{4})[-_](\d{2})[-_](\d{2})(?:[-_. ]|$)`)
	keyJunk    = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)
	// titleID is a title led by the file's id: "ui-02: the mark key".
	titleID = regexp.MustCompile(`^([\p{L}\p{N}._-]+):\s+(\S.*)$`)
	// titleStatus is a status in capitals at the end of a title: "(PROPOSED)".
	titleStatus = regexp.MustCompile(`\s*\(([A-Z][A-Z ]*[A-Z])\)\s*$`)
	// labelLine is a paragraph led by a label instead of a heading:
	// "Context: …", "**Decision:** …", "**Why.** …".
	labelLine   = regexp.MustCompile(`(?im)^[ \t>]*(?:\*\*|__)?(context and problem statement|context|background|decision outcome|the decision|decisions|decision|consequences|rationale|why|revisit if|status|date|considered options|options)(?:(?:\*\*|__)?[ \t]*:|\.(?:\*\*|__))(?:\*\*|__)?[ \t]*`)
	headingLine = regexp.MustCompile(`(?m)^ {0,3}#{1,6}[ \t]`)
	// decisionHeadingLead is a heading that starts with "Decision" or
	// "Decisions" and says more: "Decisions (by convention; PO may overrule)".
	decisionHeadingLead = regexp.MustCompile(`^(?:the )?decisions?\b[^\p{L}]`)
)

// inDecisionFolder reports whether a path sits directly in a folder named
// decisions or adr (any depth), where every file but a README, index or
// template is a decision by convention.
func inDecisionFolder(p string) bool {
	if !strings.Contains(p, "/") {
		return false
	}
	parent := strings.ToLower(path.Base(path.Dir(p)))
	return parent == "decisions" || parent == "adr"
}

// headingHint is what a kit-style title carries besides the title itself.
type headingHint struct {
	date       time.Time
	status     contract.DecisionStatus
	statusText string
}

// stemKey is the key of an unnumbered decision: the file stem in lower case,
// with runs of anything but letters, digits, '.', '_' and '-' made one '-'.
func stemKey(stem string) string {
	k := strings.Trim(keyJunk.ReplaceAllString(strings.ToLower(strings.TrimSpace(stem)), "-"), "-.")
	if k == "" {
		return ""
	}
	return stemPrefix + k
}

// fileDate is the date a file name starts with, or the zero time.
func fileDate(base string) time.Time {
	m := datePrefix.FindStringSubmatch(base)
	if m == nil {
		return time.Time{}
	}
	d, err := time.Parse("2006-01-02", m[1]+"-"+m[2]+"-"+m[3])
	if err != nil {
		return time.Time{}
	}
	return d.UTC()
}

// firstHeading is the title of a file without a level-1 heading: its first
// heading of any level, unless that heading names a section ("## Context").
func firstHeading(secs []doc.Section, fallback string) (string, int) {
	for i := range secs {
		if secs[i].Level == 0 {
			continue
		}
		if isSectionName(normHeading(secs[i].Heading)) {
			break
		}
		return secs[i].Heading, i
	}
	return fallback, -1
}

func isSectionName(h string) bool {
	for _, names := range [][]string{contextNames, decisionNames, consequenceNames, optionNames, prosConsNames, whyNames, statusHeading, dateHeading} {
		if slices.Contains(names, h) {
			return true
		}
	}
	return false
}

// unnumberedTitle reads the title of an unnumbered decision. The swairm kit
// writes "<id> · <date> · <milestone> · <title> (PROPOSED)": the id and date
// segments are dropped (the date is kept as a hint) and the last segment is
// the title. A title led by the file's own id ("ui-02: the mark key") loses
// the id. A status in capitals at the end becomes a status hint.
func unnumberedTitle(title, stem string) (string, headingHint) {
	var h headingHint
	t := strings.TrimSpace(title)
	if segs := strings.Split(t, "·"); len(segs) > 1 {
		var keep []string
		for i, s := range segs {
			s = strings.TrimSpace(s)
			switch d := dateOf(s); {
			case s == "":
			case i == 0 && !strings.ContainsAny(s, " \t"):
			case !d.IsZero() && h.date.IsZero():
				h.date = d
			default:
				keep = append(keep, s)
			}
		}
		if len(keep) > 0 {
			t = keep[len(keep)-1]
		}
	} else if m := titleID.FindStringSubmatch(t); m != nil && ledBy(stem, m[1]) {
		t = m[2]
	}
	if m := titleStatus.FindStringSubmatchIndex(t); m != nil {
		word := t[m[2]:m[3]]
		if st := statusOf(word); st != contract.DecisionUnknown && m[0] > 0 {
			h.status, h.statusText = st, word
			t = t[:m[0]]
		}
	}
	if t = strings.TrimSpace(t); t == "" {
		t = strings.TrimSpace(title)
	}
	return t, h
}

// ledBy reports whether the file stem starts with id as a whole word.
func ledBy(stem, id string) bool {
	s, i := strings.ToLower(stem), strings.ToLower(id)
	if !strings.HasPrefix(s, i) {
		return false
	}
	return len(s) == len(i) || strings.ContainsRune("-_. ", rune(s[len(i)]))
}

// afterFrontmatter is the source after its front matter.
func afterFrontmatter(src string, fm *doc.Frontmatter) string {
	if fm != nil {
		return src[min(fm.Range.EndByte, len(src)):]
	}
	return src
}

// orLabelled returns found, else the labelled paragraph of body named by
// names.
func orLabelled(found, body string, names []string) string {
	if found != "" {
		return found
	}
	return labelled(body, names)
}

// labelled is the text of the first paragraph led by one of the labels in
// names ("Decision: …"), up to the next label line or heading.
func labelled(body string, names []string) string {
	ms := labelLine.FindAllStringSubmatchIndex(body, -1)
	for i, m := range ms {
		if !slices.Contains(names, strings.ToLower(body[m[2]:m[3]])) {
			continue
		}
		start, end := m[1], len(body)
		if i+1 < len(ms) {
			end = ms[i+1][0]
		}
		if h := headingLine.FindStringIndex(body[start:end]); h != nil {
			end = start + h[0]
		}
		return strings.TrimSpace(body[start:end])
	}
	return ""
}
