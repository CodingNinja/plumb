// Package mermaid extracts node, edge and participant labels from Mermaid
// source (APP_DESIGN §10.3, §10.4). It is a small deterministic line scanner
// for flowchart/graph and sequenceDiagram syntax, not a Mermaid parser: any
// other diagram kind, and any line it does not understand, yields nothing and
// never an error. It is pure: no I/O, clock or randomness.
//
// Offsets in a Mention are byte offsets into the text given to Parse, which
// must be UTF-8 with LF line endings (markdown/text.Normalise gives that).
package mermaid

import (
	"strings"

	"plumb.app/backend/internal/markdown/doc"
)

// Role says what a Mention names.
type Role string

// The roles of a Mention.
const (
	// RoleNode is a flowchart node id; Label is its display text.
	RoleNode Role = "node"
	// RoleParticipant is a sequence-diagram participant or actor id; Label is its alias.
	RoleParticipant Role = "participant"
	// RoleEdge is an edge or message label; ID is the label text itself.
	RoleEdge Role = "edge"
)

// Mention is one name found in a diagram.
type Mention struct {
	Role Role
	// ID is the node or participant id as written, or the edge label text.
	ID string
	// Label is the display text ("" when the id is its own label); for an
	// edge it equals ID.
	Label string
	// Start and End are the byte offsets of the first occurrence of the
	// mention in the text (the id token, or the label text for an edge).
	Start, End int
}

// Parse returns the mentions of one diagram in source order: each node or
// participant once (at its first occurrence, with the first label given for
// it) and every edge label. Unsupported diagram kinds give nil.
func Parse(text []byte) []Mention {
	s := string(text)
	pos := 0
	for pos <= len(s) {
		end := lineEnd(s, pos)
		line := strings.TrimSpace(s[pos:end])
		switch {
		case line == "" || strings.HasPrefix(line, "%%"):
		case line == "---":
			pos = skipFrontmatter(s, pos)
			continue
		default:
			return dispatch(s, pos, end)
		}
		if end >= len(s) {
			break
		}
		pos = end + 1
	}
	return nil
}

func lineEnd(s string, pos int) int {
	if i := strings.IndexByte(s[pos:], '\n'); i >= 0 {
		return pos + i
	}
	return len(s)
}

func skipFrontmatter(s string, pos int) int {
	p := lineEnd(s, pos) + 1
	for p < len(s) {
		e := lineEnd(s, p)
		if strings.TrimSpace(s[p:e]) == "---" {
			return e + 1
		}
		p = e + 1
	}
	return len(s) + 1
}

// dispatch reads the header line at [pos,end) and parses the body after it.
func dispatch(s string, pos, end int) []Mention {
	header := strings.TrimSpace(s[pos:end])
	word, _, _ := strings.Cut(header, " ")
	word = strings.TrimRight(word, ";")
	var b builder
	switch strings.ToLower(word) {
	case "flowchart", "flowchart-elk", "graph":
		b.flowchart(s, end+1)
	case "sequencediagram":
		b.sequence(s, end+1)
	default:
		return nil
	}
	return b.out
}

type builder struct {
	out  []Mention
	seen map[string]int // role+id -> index in out
}

// add records a node or participant, once.
func (b *builder) add(role Role, id, label string, start int) {
	key := string(role) + "\x00" + id
	if b.seen == nil {
		b.seen = map[string]int{}
	}
	if i, ok := b.seen[key]; ok {
		if b.out[i].Label == "" && label != "" {
			b.out[i].Label = label
		}
		return
	}
	b.seen[key] = len(b.out)
	b.out = append(b.out, Mention{Role: role, ID: id, Label: label, Start: start, End: start + len(id)})
}

func (b *builder) edge(label string, start int) {
	if label == "" {
		return
	}
	b.out = append(b.out, Mention{Role: RoleEdge, ID: label, Label: label, Start: start, End: start + len(label)})
}

// unquote strips one pair of double quotes and surrounding space and returns
// the text with the offset delta of its first byte within the input.
func unquote(s string) (string, int) {
	lead := len(s) - len(strings.TrimLeft(s, " \t"))
	t := strings.TrimSpace(s)
	if len(t) >= 2 && t[0] == '"' && t[len(t)-1] == '"' {
		return strings.TrimSpace(t[1 : len(t)-1]), lead + 1
	}
	return t, lead
}

// ToLinks converts mentions to symbol_mention links. rng maps the text
// offsets of a mention to its range in the source file. The representation
// (see decisions/m3a-13-diagram-mentions.md): Kind symbol_mention; Destination
// the node id, participant id or edge label; Text the display label; Raw
// "diagram:<role>:<destination>", whose "diagram:" prefix is the origin.
func ToLinks(ms []Mention, section int, rng func(start, end int) doc.SourceRange) []doc.Link {
	links := make([]doc.Link, 0, len(ms))
	for _, m := range ms {
		links = append(links, doc.Link{
			Kind:           doc.LinkSymbolMention,
			SectionOrdinal: section,
			Raw:            OriginPrefix + string(m.Role) + ":" + m.ID,
			Destination:    m.ID,
			Text:           m.Label,
			Range:          rng(m.Start, m.End),
		})
	}
	return links
}

// OriginPrefix starts the Raw of every diagram mention link.
const OriginPrefix = "diagram:"
