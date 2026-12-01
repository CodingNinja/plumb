package main

import (
	"math"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// parsedDoc is what the simple, rule-based reader extracts from a document: enough for the demo, never an
// engine. Links come from a markdown link regex; mentions from inline code that looks like a path or symbol.
type parsedDoc struct {
	Frontmatter map[string]string
	Body        string
	BodyStart   int // 1-based line of the first body line
	Title       string
	Words       int
	Headings    []heading
	Anchors     map[string]bool
	Tasks       taskCount
	Links       []rawLink
	Mentions    []mention
	Lines       []string
}

type heading struct {
	Level int
	Text  string
	Slug  string
	Line  int
}

type taskCount struct{ Done, Total int }

type rawLink struct {
	Line   int
	Kind   string
	Text   string
	Target string
}

type mention struct {
	Line int
	Kind string // path, symbol
	Text string
}

var (
	linkRe     = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	autolinkRe = regexp.MustCompile(`<(https?://[^>\s]+)>`)
	wikilinkRe = regexp.MustCompile(`\[\[([^\]|#]+)(?:#([^\]|]+))?(?:\|([^\]]+))?\]\]`)
	codeSpanRe = regexp.MustCompile("`([^`\n]+)`")
	taskRe     = regexp.MustCompile(`^\s*[-*+]\s+\[([ xX])\]`)
	headingRe  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*(?:\{#([\w-]+)\})?\s*#*\s*$`)
	pathLikeRe = regexp.MustCompile(`^[\w.\-]+(?:/[\w.\-]+)+$|^[\w\-]+\.(?:swift|cpp|h|c|ts|md|sh|mdc|yaml|yml|json)$`)
	symbolRe   = regexp.MustCompile(`^(?:k[A-Z]\w+|[a-z]+[A-Z]\w*|[a-z][a-z0-9]*_[a-z0-9_]+|[A-Za-z_][\w:.]*\(\))$`)
	slugDropRe = regexp.MustCompile(`[^\p{L}\p{N} _-]`)
)

// parseDoc parses markdown text.
func parseDoc(text string) *parsedDoc {
	d := &parsedDoc{Frontmatter: map[string]string{}, Anchors: map[string]bool{}, BodyStart: 1}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	start := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				for _, l := range lines[1:i] {
					if k, v, ok := strings.Cut(l, ":"); ok && !strings.HasPrefix(l, " ") {
						d.Frontmatter[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
					}
				}
				start = i + 1
				break
			}
		}
	}
	d.Lines = lines
	d.BodyStart = start + 1
	d.Body = strings.Join(lines[start:], "\n")
	d.Words = len(strings.Fields(d.Body))
	seen := map[string]int{}
	inFence := false
	for i := start; i < len(lines); i++ {
		l, n := lines[i], i+1
		if strings.HasPrefix(strings.TrimSpace(l), "```") || strings.HasPrefix(strings.TrimSpace(l), "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := headingRe.FindStringSubmatch(l); m != nil {
			h := heading{Level: len(m[1]), Text: strings.TrimSpace(m[2]), Line: n}
			base := slug(h.Text)
			h.Slug = base
			if c := seen[base]; c > 0 {
				h.Slug = base + "-" + strconv.Itoa(c)
			}
			seen[base]++
			d.Anchors[h.Slug] = true
			if m[3] != "" {
				d.Anchors[m[3]] = true
			}
			d.Headings = append(d.Headings, h)
			if d.Title == "" && h.Level == 1 {
				d.Title = h.Text
			}
		}
		if m := taskRe.FindStringSubmatch(l); m != nil {
			d.Tasks.Total++
			if m[1] != " " {
				d.Tasks.Done++
			}
		}
		d.scanLine(l, n)
	}
	if t := d.Frontmatter["title"]; t != "" {
		d.Title = t
	}
	return d
}

func (d *parsedDoc) scanLine(l string, n int) {
	for _, m := range linkRe.FindAllStringSubmatch(l, -1) {
		kind := "link"
		if m[1] == "!" {
			kind = "image"
		}
		d.Links = append(d.Links, rawLink{Line: n, Kind: kind, Text: m[2], Target: m[3]})
	}
	for _, m := range autolinkRe.FindAllStringSubmatch(l, -1) {
		d.Links = append(d.Links, rawLink{Line: n, Kind: "autolink", Text: m[1], Target: m[1]})
	}
	for _, m := range wikilinkRe.FindAllStringSubmatch(l, -1) {
		t := m[1]
		if m[2] != "" {
			t += "#" + m[2]
		}
		d.Links = append(d.Links, rawLink{Line: n, Kind: "wikilink", Text: strings.TrimSpace(m[1]), Target: strings.TrimSpace(t)})
	}
	for _, m := range codeSpanRe.FindAllStringSubmatch(l, -1) {
		switch {
		case symbolRe.MatchString(m[1]):
			d.Mentions = append(d.Mentions, mention{Line: n, Kind: "symbol", Text: strings.TrimSuffix(m[1], "()")})
		case pathLikeRe.MatchString(m[1]):
			d.Mentions = append(d.Mentions, mention{Line: n, Kind: "path", Text: m[1]})
		}
	}
}

// slug is the GitHub-compatible slugger (APP_DESIGN 10.3).
func slug(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	t = slugDropRe.ReplaceAllString(t, "")
	return strings.ReplaceAll(t, " ", "-")
}

// readingMinutes is words at 220 per minute, rounded up; an empty document takes none.
func readingMinutes(words int) int {
	if words == 0 {
		return 0
	}
	return int(math.Ceil(float64(words) / 220))
}

// splitTags reads a frontmatter tags value: "[a, b]", "a, b" or "a b".
func splitTags(v string) []string {
	v = strings.Trim(v, "[]")
	f := strings.FieldsFunc(v, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	var out []string
	for _, t := range f {
		if t = strings.Trim(strings.TrimPrefix(t, "#"), `"'`); t != "" {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// resolveRelative resolves target against the directory of from, GitHub style; ok is false when it escapes.
func resolveRelative(from, target string) (string, bool) {
	var p string
	if rooted, ok := strings.CutPrefix(target, "/"); ok {
		p = path.Clean(rooted)
	} else {
		p = path.Clean(path.Join(path.Dir(from), target))
	}
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", false
	}
	return p, true
}
