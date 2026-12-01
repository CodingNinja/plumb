// Package codecomments extracts knowledge from source comments
// (APP_DESIGN §10.4 "code-comments", §10.10): DECISION:, ADR: and WHY:
// comments become decision candidates, TODO, FIXME and HACK comments become
// ideas (open_question or deferred), and doc comments are returned with the
// symbol they document. It is a library: the source and tests adapters call it
// as their comment pass, so its rules are folded into their versions
// (decisions/m3a-01-adapter-contract.md; see Refs).
package codecomments

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/slug"
	srccontract "plumb.app/backend/internal/source/contract"
)

// Rule ids (the records' Extractor values and the Output.Extractors refs).
const (
	RuleDecision = "rule:decision-comment@1"
	RuleTodo     = "rule:todo-comment@1"
	RuleDocs     = "rule:doc-comment@1"
	// RuleWhy marks the WHY: candidates, which are inferred.
	RuleWhy = "rule:why-comment@1"
)

// Refs lists the rules this package embeds, sorted, for the embedding
// adapters' manifest.
func Refs() []contract.Ref {
	var refs []contract.Ref
	for _, id := range []string{RuleDecision, RuleDocs, RuleTodo, RuleWhy} {
		r, _ := contract.ParseRef(id)
		refs = append(refs, r)
	}
	return refs
}

// DocComment is a doc comment and the symbol it documents.
type DocComment struct {
	// Symbol is the qualified name of the documented symbol.
	Symbol string
	Text   string
	Range  doc.SourceRange
}

// Result is what the rules found in one file.
type Result struct {
	Decisions []contract.DecisionRecord
	Ideas     []contract.IdeaRecord
	Docs      []DocComment
}

// Rules lists the ids of the rules that produced decisions or ideas in r,
// sorted; the doc-comment rule is reported by whoever applies Docs.
func (r Result) Rules() []string {
	var out []string
	for i := range r.Decisions {
		if !slices.Contains(out, r.Decisions[i].Extractor) {
			out = append(out, r.Decisions[i].Extractor)
		}
	}
	if len(r.Ideas) > 0 {
		out = append(out, RuleTodo)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var (
	decisionMarker = regexp.MustCompile(`^(DECISION|ADR|WHY)(?:\([^)]*\))?\s*:\s*(.*)$`)
	ideaMarker     = regexp.MustCompile(`^(TODO|FIXME|HACK)\b(?:\([^)]*\))?\s*(?::|-)?\s*(.*)$`)
	because        = regexp.MustCompile(`(?i)\b(?:because|since|so that|due to)\b.*$`)
	revisit        = regexp.MustCompile(`(?i)\b(?:revisit (?:when|if|once)\b.*|until\b.*|blocked on\b.*|once\b.*\bis available\b.*|when\b.*\bsupports\b.*)$`)
	listLead       = regexp.MustCompile(`^[-*]\s+`)
)

// Extract applies the rules to the comments of the file at path. Ranges of the
// result are the comments' ranges, with the line numbers narrowed to the
// marker block when the comment text still lines up with the source lines.
// The result is in source order and deterministic.
func Extract(path core.RepoPath, comments []srccontract.Comment) Result {
	r := Result{Decisions: []contract.DecisionRecord{}, Ideas: []contract.IdeaRecord{}}
	keys := map[string]int{}
	unique := func(prefix, title string) string {
		s := slug.Slug(title)
		if rs := []rune(s); len(rs) > 60 {
			s = strings.TrimRight(string(rs[:60]), "-")
		}
		k := prefix + path.String() + "#" + s
		keys[k]++
		if n := keys[k]; n > 1 {
			k += "-" + strconv.Itoa(n)
		}
		return k
	}
	for i := range comments {
		c := &comments[i]
		if c.Kind == srccontract.CommentDoc && c.Documents != "" {
			r.Docs = append(r.Docs, DocComment{Symbol: c.Documents, Text: strings.TrimSpace(c.Text), Range: c.Range})
		}
		for _, b := range blocks(c) {
			switch b.marker {
			case "DECISION", "ADR", "WHY":
				r.Decisions = append(r.Decisions, decision(unique("comment:", b.title()), b))
			default:
				r.Ideas = append(r.Ideas, idea(unique("todo:", b.title()), b))
			}
		}
	}
	return r
}

// block is one marker paragraph of a comment.
type block struct {
	marker string
	text   string
	rng    doc.SourceRange
}

func (b block) title() string {
	t, _, _ := strings.Cut(b.text, "\n")
	return strings.TrimSpace(t)
}

// blocks splits a comment into its marker paragraphs: a marker at the start of
// a line (after list bullets) runs until a blank line or the next marker.
func blocks(c *srccontract.Comment) []block {
	lines := strings.Split(c.Text, "\n")
	aligned := c.Range.EndLine-c.Range.StartLine+1 == len(lines)
	var out []block
	var cur *block
	var curStart, curEnd int
	flush := func() {
		if cur == nil {
			return
		}
		cur.text = strings.TrimSpace(cur.text)
		cur.rng = c.Range
		if aligned {
			cur.rng.StartLine, cur.rng.EndLine = c.Range.StartLine+curStart, c.Range.StartLine+curEnd
		}
		if cur.text != "" {
			out = append(out, *cur)
		}
		cur = nil
	}
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			flush()
			continue
		}
		head := listLead.ReplaceAllString(t, "")
		if m := decisionMarker.FindStringSubmatch(head); m != nil {
			flush()
			cur, curStart, curEnd = &block{marker: m[1], text: m[2]}, i, i
			continue
		}
		if m := ideaMarker.FindStringSubmatch(head); m != nil {
			flush()
			cur, curStart, curEnd = &block{marker: m[1], text: m[2]}, i, i
			continue
		}
		if cur != nil {
			cur.text += "\n" + t
			curEnd = i
		}
	}
	flush()
	return out
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func decision(key string, b block) contract.DecisionRecord {
	full := oneLine(b.text)
	d := contract.DecisionRecord{
		Key: key, Title: b.title(), DecisionText: full, SourceKind: contract.DecisionFromCodeComment,
		SourceRange: b.rng, Options: []contract.DecisionOption{},
	}
	if m := because.FindString(full); m != "" {
		d.RationaleQuote = m
	}
	if b.marker == "WHY" {
		// A WHY: comment states a reason, not a choice: the decision it
		// belongs to is only a candidate.
		d.Status, d.Basis, d.Extractor = contract.DecisionUnknown, doc.BasisInferred, RuleWhy
		d.RationaleQuote = full
		return d
	}
	d.Status, d.Basis, d.Extractor = contract.DecisionAccepted, doc.BasisObserved, RuleDecision
	return d
}

func idea(key string, b block) contract.IdeaRecord {
	full := oneLine(b.text)
	status := contract.IdeaDeferred
	if b.marker == "FIXME" || strings.Contains(full, "?") {
		status = contract.IdeaOpenQuestion
	}
	i := contract.IdeaRecord{
		Key: key, Title: b.title(), Summary: full, Status: status, SourceRange: b.rng,
		RelatedPaths: []core.RepoPath{}, Extractor: RuleTodo, Basis: doc.BasisObserved,
	}
	if m := revisit.FindString(full); m != "" {
		i.RevisitCondition = m
	}
	return i
}
