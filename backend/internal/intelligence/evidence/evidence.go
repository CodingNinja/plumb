// Package evidence turns index facts into AI task inputs (APP_DESIGN §11.3, m89-01): a document into doc.summarize's
// sentence evidence, and a deterministic candidate finding into duplicate.adjudicate's or contradiction.check's
// evidence groups. It only shapes what the index already holds; it never reads history, and the text it returns is
// untrusted repository content (the worker fences it).
package evidence

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/claimrules"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/store"
)

// MaxSentence is the longest evidence text kept, in bytes; a longer sentence is cut at a word boundary.
const MaxSentence = 400

// Doc is doc.summarize's input for one document: one evidence item per sentence (headings included), Ref
// "doc:<uid>#S<n>", Hash the content oid, bounded by the task's MaxEvidence (a longer document is summarised from
// its opening; map/reduce over chunks is the worker's job). ok is false when the document has no prose at all.
func Doc(repoID, docUID, contentOID string, markdown []byte) (in *intelligence.Input, ok bool) {
	spec, _ := intelligence.Lookup(intelligence.TaskDocSummarize)
	in = &intelligence.Input{
		Task: intelligence.TaskDocSummarize, RepoID: repoID,
		Subject: intelligence.Subject{Kind: "doc", ID: docUID},
	}
	for i, s := range Sentences(markdown) {
		if i >= spec.MaxEvidence {
			break
		}
		in.Evidence = append(in.Evidence, intelligence.Evidence{
			Ref: fmt.Sprintf("doc:%s#S%d", docUID, i), Hash: contentOID, Text: s,
		})
	}
	return in, len(in.Evidence) > 0
}

// TaskFor is the AI task that adjudicates a finding of the rule, if any: the duplicate rules go to
// duplicate.adjudicate, the claim value conflict to contradiction.check.
func TaskFor(rule string) (intelligence.TaskID, bool) {
	switch rule {
	case dups.RuleExact.String(), dups.RuleNear.String():
		return intelligence.TaskDuplicateAdjudicate, true
	case claimrules.RuleValueConflict.String():
		return intelligence.TaskContradictionCheck, true
	}
	return "", false
}

// CandidateRules are the rule ids TaskFor maps, as stored (for a store.FindingFilter).
func CandidateRules() []string {
	return []string{dups.RuleExact.String(), dups.RuleNear.String(), claimrules.RuleValueConflict.String()}
}

// Finding is the adjudication input of a candidate finding: its evidence excerpts grouped by the document they come
// from. duplicate.adjudicate gets roles "0", "1", … (one per candidate document, payload {candidates}); a
// contradiction gets roles "a" and "b" (the first two documents, or the first excerpt against the rest when both
// sides are in one document). ok is false for a rule with no AI task or a finding without two sides.
func Finding(repoID string, f *store.FindingRecord) (in *intelligence.Input, ok bool) {
	task, ok := TaskFor(f.Rule.String())
	if !ok {
		return nil, false
	}
	spec, _ := intelligence.Lookup(task)
	in = &intelligence.Input{Task: task, RepoID: repoID, Subject: intelligence.Subject{Kind: "finding", ID: f.Fingerprint}}
	group := map[string]int{}
	var order []string
	for i := range f.Evidence {
		e := &f.Evidence[i]
		text := clip(collapse(e.Excerpt))
		if text == "" {
			continue
		}
		g, seen := group[e.Path]
		if !seen {
			g = len(order)
			group[e.Path] = g
			order = append(order, e.Path)
		}
		if len(in.Evidence) >= spec.MaxEvidence {
			break
		}
		in.Evidence = append(in.Evidence, intelligence.Evidence{
			Ref: fmt.Sprintf("file:%s#L%d-%d", e.Path, e.StartLine, e.EndLine), Hash: e.ContentOID, Text: text,
			Role: fmt.Sprint(g),
		})
	}
	if len(in.Evidence) < 2 {
		return nil, false
	}
	switch task {
	case intelligence.TaskDuplicateAdjudicate:
		if len(order) < 2 {
			return nil, false
		}
		in.Payload, _ = json.Marshal(intelligence.DuplicatePayload{Candidates: len(order)})
	case intelligence.TaskContradictionCheck:
		for i := range in.Evidence {
			switch {
			case len(order) == 1 && i == 0, len(order) > 1 && in.Evidence[i].Role == "0":
				in.Evidence[i].Role = "a"
			case len(order) == 1, in.Evidence[i].Role == "1":
				in.Evidence[i].Role = "b"
			default:
				in.Evidence[i].Role = "" // a third document: context, not a side
			}
		}
		in.Evidence = dropContext(in.Evidence)
	}
	return in, true
}

func dropContext(ev []intelligence.Evidence) []intelligence.Evidence {
	out := ev[:0]
	for _, e := range ev {
		if e.Role != "" {
			out = append(out, e)
		}
	}
	return out
}

var (
	reFence   = regexp.MustCompile("(?ms)^\\s*(```|~~~).*?^\\s*(```|~~~)[^\\n]*$")
	reComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reMarker  = regexp.MustCompile(`^\s*(#{1,6}\s+|>\s*|[-*+]\s+(\[[ xX]\]\s+)?|\d+[.)]\s+)`)
	reLink    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	reTable   = regexp.MustCompile(`^\s*\|?\s*:?-{3,}`)
)

// Sentences splits Markdown prose into sentences, in document order: front matter, fenced code, HTML comments and
// table rules are left out, list and heading markers stripped, links reduced to their text. A heading is a sentence
// of its own.
func Sentences(markdown []byte) []string {
	all := parse(markdown)
	out := make([]string, len(all))
	for i := range all {
		out[i] = all[i].text
	}
	return out
}

// sentence is one sentence of a document with the position of its section's heading (-1 before the first one).
type sentence struct {
	text    string
	heading int
	isHead  bool
}

// parse is Sentences with each sentence's section.
func parse(markdown []byte) []sentence {
	text := string(markdown)
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "")
	}
	text = stripFrontMatter(strings.ReplaceAll(text, "\r\n", "\n"))
	text = reFence.ReplaceAllString(text, "\n")
	text = reComment.ReplaceAllString(text, "")
	var out []sentence
	var para []string
	head := -1
	flush := func(isHead bool) {
		if len(para) > 0 {
			ts := split(strings.Join(para, " "))
			if isHead && len(ts) > 0 {
				head = len(out) // the heading's first sentence
			}
			for _, t := range ts {
				out = append(out, sentence{text: t, heading: head, isHead: isHead})
			}
			para = para[:0]
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" || reTable.MatchString(line) {
			flush(false)
			continue
		}
		heading := strings.HasPrefix(strings.TrimSpace(line), "#")
		item := reMarker.MatchString(line) && !heading
		line = reLink.ReplaceAllString(reMarker.ReplaceAllString(line, ""), "$1")
		line = strings.Trim(strings.TrimSpace(line), "|")
		if heading || item {
			flush(false)
		}
		para = append(para, strings.TrimSpace(line))
		if heading {
			flush(true)
		}
	}
	flush(false)
	return out
}

func stripFrontMatter(s string) string {
	if !strings.HasPrefix(s, "---\n") {
		return s
	}
	if end := strings.Index(s[4:], "\n---"); end >= 0 {
		rest := s[4+end+4:]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			return rest[nl+1:]
		}
		return ""
	}
	return s
}

// split cuts a paragraph after ".", "!" or "?" followed by a space and an upper-case letter, a digit or a quote.
func split(p string) []string {
	p = collapse(p)
	var out []string
	start := 0
	rs := []rune(p)
	for i := 0; i < len(rs)-2; i++ {
		if (rs[i] == '.' || rs[i] == '!' || rs[i] == '?') && rs[i+1] == ' ' {
			n := rs[i+2]
			if unicode.IsUpper(n) || unicode.IsDigit(n) || n == '"' || n == '“' || n == '`' {
				out = appendSentence(out, string(rs[start:i+1]))
				start = i + 2
			}
		}
	}
	return appendSentence(out, string(rs[start:]))
}

func appendSentence(out []string, s string) []string {
	s = strings.TrimSpace(s)
	if !strings.ContainsFunc(s, unicode.IsLetter) {
		return out
	}
	return append(out, clip(s))
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func clip(s string) string {
	if len(s) <= MaxSentence {
		return s
	}
	cut := strings.LastIndexByte(s[:MaxSentence], ' ')
	if cut <= 0 {
		cut = MaxSentence
		for !utf8.RuneStart(s[cut]) {
			cut--
		}
	}
	return s[:cut] + "…"
}

// FixPrompt is fix.prompt.draft's input for a finding: the finding itself first (Ref "finding:<fingerprint>", its
// title and plain summary), then its evidence excerpts. Any finding can have one; ok is false only when it has no
// words at all.
func FixPrompt(repoID string, f *store.FindingRecord) (in *intelligence.Input, ok bool) {
	spec, _ := intelligence.Lookup(intelligence.TaskFixPromptDraft)
	in = &intelligence.Input{Task: intelligence.TaskFixPromptDraft, RepoID: repoID, Subject: intelligence.Subject{Kind: "finding", ID: f.Fingerprint}}
	var expl struct {
		Summary    string `json:"summary"`
		Suggestion string `json:"suggestion"`
	}
	_ = json.Unmarshal([]byte(f.Explanation), &expl) // a finding without an explanation still has its title
	head := strings.TrimSpace(strings.Join(slices.DeleteFunc([]string{f.Title, expl.Summary, expl.Suggestion}, func(s string) bool { return strings.TrimSpace(s) == "" }), " "))
	if head = clip(collapse(head)); head != "" {
		in.Evidence = append(in.Evidence, intelligence.Evidence{Ref: "finding:" + f.Fingerprint, Hash: f.EvidenceHash, Text: head})
	}
	for i := range f.Evidence {
		e := &f.Evidence[i]
		if len(in.Evidence) >= spec.MaxEvidence {
			break
		}
		if text := clip(collapse(e.Excerpt)); text != "" {
			in.Evidence = append(in.Evidence, intelligence.Evidence{
				Ref: fmt.Sprintf("file:%s#L%d-%d", e.Path, e.StartLine, e.EndLine), Hash: e.ContentOID, Text: text,
			})
		}
	}
	return in, len(in.Evidence) > 0
}

// DocText is one document's text for an area answer.
type DocText struct {
	UID, ContentOID string
	Markdown        []byte
}

// PerDocument is how many opening sentences of each document an area answer sees.
const PerDocument = 4

// Area is answer.cite's input for "How does this folder work?" (explain_area; a question makes it an Ask answer): the
// opening sentences of each document, document by document, bounded by the task's MaxEvidence. ok is false when no
// document has prose.
func Area(repoID, folder, question string, docs []DocText) (in *intelligence.Input, ok bool) {
	spec, _ := intelligence.Lookup(intelligence.TaskAnswerCite)
	p := intelligence.AnswerPayload{Mode: intelligence.AnswerExplainArea, Question: strings.TrimSpace(question)}
	if p.Question == "" {
		p.Question = "How does " + folder + " work?"
	} else {
		p.Mode = intelligence.AnswerAsk
	}
	in = &intelligence.Input{Task: intelligence.TaskAnswerCite, RepoID: repoID, Subject: intelligence.Subject{Kind: "area", ID: folder}}
	in.Payload, _ = json.Marshal(p)
	for _, d := range docs {
		for i, s := range Sentences(d.Markdown) {
			if i >= PerDocument || len(in.Evidence) >= spec.MaxEvidence {
				break
			}
			in.Evidence = append(in.Evidence, intelligence.Evidence{Ref: fmt.Sprintf("doc:%s#S%d", d.UID, i), Hash: d.ContentOID, Text: s})
		}
	}
	return in, len(in.Evidence) > 0
}
