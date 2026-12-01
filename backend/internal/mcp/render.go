package mcp

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"plumb.app/backend/internal/protocol/gen"
)

// A renderFn turns a result (as plumbd sent it) into a compact text body; "" means nothing to add.
type renderFn func(result []byte) string

// renderers maps an op to its rendering. Ops without one answer with the trust notice and structuredContent only.
var renderers = map[string]renderFn{
	gen.MethodKnowledgeSearch:       renderSearch,
	gen.MethodKnowledgeGetDocument:  renderDocument,
	gen.MethodKnowledgeDecisionDocs: renderDecisionDocs,
}

const (
	maxLine    = 300  // runes of one rendered value
	maxContent = 8000 // runes of wrapped document content
	maxRows    = 50
)

// ansi matches terminal escape sequences (CSI and OSC), removed whole so their parameters do not linger as text.
var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[\x20-\x2f]*[\x40-\x7e]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)?`)

// sanitise makes repository text safe to show a model: control and format characters (escape sequences, bidi
// overrides) become spaces, runs of whitespace collapse, invalid UTF-8 is replaced, and it is cut to limit runes.
func sanitise(s string, limit int) string {
	s = ansi.ReplaceAllString(strings.ToValidUTF8(s, "\uFFFD"), "")
	var b strings.Builder
	space := false
	n := 0
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
			n++
		}
		space = false
		if n >= limit {
			b.WriteString("...")
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// SafePath reports whether a repository-relative path may be shown unquoted: 1 to 120 characters of
// [A-Za-z0-9._/-] (a space, a quote, a non-ASCII or invisible character fails), and also relative, with no ".", ".."
// or empty segment. A path that fails is counted, not shown.
func SafePath(p string) bool {
	if !safePath.MatchString(p) || strings.HasPrefix(p, "/") {
		return false
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// safePath is the one character rule for a path in an agent-facing template (APP_DESIGN 12.7, 15.3 #16): the same
// regexp as service/knowledge's SafePath, kept local so the bridge stays free of that package's dependencies.
var safePath = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,120}$`)

// pathCounter shows clean paths and counts the rest.
// A document with several hits is counted once.
type pathCounter struct{ unusual map[string]bool }

func (c *pathCounter) show(p string) string {
	if SafePath(p) {
		return p
	}
	if c.unusual == nil {
		c.unusual = map[string]bool{}
	}
	c.unusual[p] = true
	return ""
}

func (c *pathCounter) footer() string {
	if len(c.unusual) == 0 {
		return ""
	}
	return fmt.Sprintf("+%d docs with unusual names", len(c.unusual))
}

func renderSearch(raw []byte) string {
	var r gen.KnowledgeSearchResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var lines []string
	var pc pathCounter
	for i := range r.Results {
		h := &r.Results[i]
		if i == maxRows {
			lines = append(lines, fmt.Sprintf("... %d more hits in structuredContent", len(r.Results)-maxRows))
			break
		}
		where := ""
		if h.Doc != nil {
			if p := pc.show(h.Doc.Path); p != "" {
				where = p
				if h.Anchor != "" {
					where += "#" + sanitise(h.Anchor, 80)
				}
			}
		}
		line := fmt.Sprintf("%d. %s", i+1, where)
		if h.Heading != "" {
			line += " " + sanitise(h.Heading, 120)
		}
		if h.Snippet != "" {
			line += fmt.Sprintf(" %q", sanitise(h.Snippet, maxLine))
		}
		if h.Why.Match != "" {
			line += " (matched: " + sanitise(h.Why.Match, 80) + ")"
		}
		if h.Refuted {
			line += " [a person recorded this as not true"
			if h.KnownNonFact != "" {
				line += fmt.Sprintf(": %q", sanitise(h.KnownNonFact, maxLine))
			}
			line += "; do not rely on it]"
		}
		lines = append(lines, strings.TrimSpace(line))
	}
	if len(r.Results) == 0 {
		lines = append(lines, "no hits")
	}
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}

func renderDocument(raw []byte) string {
	var r gen.KnowledgeDocumentResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	var lines []string
	if p := pc.show(r.Doc.Path); p != "" {
		lines = append(lines, p)
	}
	for i, o := range r.Outline {
		if i == maxRows*2 {
			lines = append(lines, fmt.Sprintf("... %d more outline lines in structuredContent", len(r.Outline)-i))
			break
		}
		lines = append(lines, fmt.Sprintf("%d: %s #%s", o.Line, sanitise(o.Title, 120), sanitise(o.Anchor, 80)))
	}
	if r.Content != "" {
		lines = append(lines, "<untrusted-repo-content>", wrapContent(r.Content), "</untrusted-repo-content>")
	}
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}

// wrapContent keeps line breaks (it is Markdown) but drops control and format characters, escapes the wrapper's
// own delimiter and caps the length.
func wrapContent(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	s = ansi.ReplaceAllString(s, "")
	s = strings.NewReplacer("<untrusted-repo-content", "&lt;untrusted-repo-content", "</untrusted-repo-content", "&lt;/untrusted-repo-content").Replace(s)
	var b strings.Builder
	n := 0
	for _, r := range s {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			continue
		}
		if n >= maxContent {
			b.WriteString("\n...")
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func renderDecisionDocs(raw []byte) string {
	var r gen.KnowledgeDecisionDocsResult
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var pc pathCounter
	lines := []string{fmt.Sprintf("%d decision documents", r.Total)}
	for i, d := range r.Decisions {
		if i == maxRows*4 {
			break
		}
		p := pc.show(d.Path)
		if p == "" {
			continue
		}
		date, status := sanitise(d.Date, 20), sanitise(d.Status, 40)
		if date == "" {
			date = "-"
		}
		if status == "" {
			status = "-"
		}
		lines = append(lines, date+" "+status+" "+p)
	}
	if r.NextCursor != "" {
		lines = append(lines, "more: pass next_cursor")
	}
	if f := pc.footer(); f != "" {
		lines = append(lines, f)
	}
	return strings.Join(lines, "\n")
}
