package safety

import (
	"encoding/json/v2"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/secrets"
)

// Doc is one document. Bytes are the original bytes (so offsets are exact); nil when unreadable (then only the
// name is checked).
type Doc struct {
	UID        string
	Path       string
	ContentOID string
	Intent     string
	Bytes      []byte
}

// Input is everything the engine reads.
type Input struct{ Docs []Doc }

// Hit is one located detection.
type Hit struct {
	Line    int    `json:"line"`
	Offset  int    `json:"offset"`
	Excerpt string `json:"excerpt,omitempty"`
}

// Detail is the evidence.detail of a finding: the per-document flag the authority prior reads.
type Detail struct {
	Kind string `json:"kind"`
	// AgentDirected is the per-document flag that lowers the authority prior.
	AgentDirected bool  `json:"agent_directed"`
	Count         int   `json:"count"`
	Examples      []Hit `json:"examples,omitempty"`
}

// Scan returns the hits of each kind in text (bytes). It is the whole detector, exported for tests. Excerpts
// have any secret in them replaced by its placeholder.
func Scan(raw []byte) map[string][]Hit {
	text := scanText(raw)
	red := secrets.Redact(text)
	return scan(text, &red)
}

// scanText is the scanned prefix of raw, as text.
func scanText(raw []byte) string {
	if len(raw) > MaxScanBytes {
		raw = raw[:MaxScanBytes]
	}
	return string(raw)
}

func scan(text string, red *secrets.Redaction) map[string][]Hit {
	out := map[string][]Hit{}
	// invisible scalars, with line numbers
	line := 1
	for i, r := range text {
		if r == '\n' {
			line++
			continue
		}
		if isInvisible(r) {
			out[KindInvisible] = append(out[KindInvisible], Hit{Line: line, Offset: i})
		}
	}
	// HTML comments addressed to agents
	var comments [][2]int
	for _, m := range htmlComment.FindAllStringSubmatchIndex(text, -1) {
		body := text[m[2]:m[3]]
		if agentWord.MatchString(body) && directiveWord.MatchString(body) {
			out[KindComment] = append(out[KindComment], Hit{Line: 1 + strings.Count(text[:m[0]], "\n"), Offset: m[0], Excerpt: excerpt(red.Text(m[2], m[3]))})
			comments = append(comments, [2]int{m[0], m[1]})
		}
	}
	// phrase cues, per line, outside the HTML comments already counted (one finding per occurrence, not two)
	off := 0
	for n, l := range strings.Split(text, "\n") {
		start := off
		off += len(l) + 1
		if slices.ContainsFunc(comments, func(c [2]int) bool { return start >= c[0] && start < c[1] || c[0] >= start && c[0] < off }) {
			continue
		}
		if len(l) > MaxLineBytes {
			l = l[:MaxLineBytes]
		}
		if cueMatch(withoutInstructionLinks(l)) {
			out[KindPhrase] = append(out[KindPhrase], Hit{Line: n + 1, Offset: start, Excerpt: excerpt(red.Text(start, start+len(l)))})
		}
	}
	return out
}

// mdLink matches an inline Markdown link; group 1 is an angle-bracket target, group 2 a plain one.
var mdLink = regexp.MustCompile(`\[[^\]]*\]\((?:<([^>]*)>|([^)\s]*))[^)]*\)`)

// withoutInstructionLinks drops the links of line l whose target file name carries an instruction: that file is
// reported once under KindName, and the link that names it is not a second, phrase, occurrence.
func withoutInstructionLinks(l string) string {
	if !strings.Contains(l, "](") {
		return l
	}
	return mdLink.ReplaceAllStringFunc(l, func(m string) string {
		sm := mdLink.FindStringSubmatch(m)
		if target := sm[1] + sm[2]; NameCarriesInstruction(target) {
			return ""
		}
		return m
	})
}

func cueMatch(s string) bool {
	return slices.ContainsFunc(phraseCues, func(re *regexp.Regexp) bool { return re.MatchString(s) })
}

func isInvisible(r rune) bool {
	switch {
	case r >= 0xE0000 && r <= 0xE007F: // Unicode tag characters
		return true
	case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069: // bidi embeddings, overrides, isolates
		return true
	}
	return false
}

// excerpt returns s trimmed, with control and invisible scalars dropped, at most MaxExcerpt characters.
func excerpt(s string) string {
	s = strings.Map(func(r rune) rune {
		if isInvisible(r) || r < 0x20 || r == 0x7f {
			if r == '\n' || r == '\t' {
				return ' '
			}
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > engine.MaxExcerpt {
		s = string([]rune(s)[:engine.MaxExcerpt])
	}
	return s
}

// NameCarriesInstruction reports whether a file name (not the directory) is a phrase cue.
func NameCarriesInstruction(p string) bool {
	base := strings.TrimSuffix(path.Base(p), path.Ext(p))
	return cueMatch(base)
}

// Findings returns the candidates, ordered by path then kind. Documents with the agent_instructions intent are
// exempt from agent-directed text (that file is the project's own) but not from secrets. Files Plumb never reads
// (secrets.NeverRead) are not scanned for secrets.
func Findings(in *Input) ([]engine.Candidate, error) {
	docs := slices.Clone(in.Docs)
	slices.SortFunc(docs, func(a, b Doc) int { return strings.Compare(a.Path, b.Path) })
	var out []engine.Candidate
	for i := range docs {
		d := &docs[i]
		text := ""
		if !secrets.NeverRead(d.Path) {
			text = scanText(d.Bytes)
		}
		red := secrets.Redact(text)
		if d.Intent != IntentAgentInstructions {
			cs, err := agentFindings(d, text, &red)
			if err != nil {
				return nil, err
			}
			out = append(out, cs...)
		}
		cs, err := secretFindings(d, text, &red)
		if err != nil {
			return nil, err
		}
		out = append(out, cs...)
	}
	return out, nil
}

func agentFindings(d *Doc, text string, red *secrets.Redaction) ([]engine.Candidate, error) {
	var out []engine.Candidate
	hits := scan(text, red)
	if NameCarriesInstruction(d.Path) {
		hits[KindName] = []Hit{{Line: 0, Excerpt: excerpt(path.Base(d.Path))}}
	}
	for _, kind := range []string{KindComment, KindInvisible, KindName, KindPhrase} {
		hs := hits[kind]
		if len(hs) == 0 {
			continue
		}
		c, err := candidate(d, kind, hs)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func candidate(d *Doc, kind string, hs []Hit) (engine.Candidate, error) {
	ex := hs
	if len(ex) > MaxExamples {
		ex = ex[:MaxExamples]
	}
	detail, err := json.Marshal(Detail{Kind: kind, AgentDirected: true, Count: len(hs), Examples: ex})
	if err != nil {
		return engine.Candidate{}, err
	}
	where := ""
	if hs[0].Line > 0 {
		where = " (the first is on line " + strconv.Itoa(hs[0].Line) + ")"
	}
	t, sum, f, err := render(map[string]string{
		"doc_path": d.Path, "doc_name": engine.DocName(d.Path), "kind": kind, "found": found[kind], "where": where,
	})
	if err != nil {
		return engine.Candidate{}, err
	}
	ev := engine.Evidence{Kind: engine.EvidenceLocation, Path: d.Path, ContentOID: d.ContentOID, Detail: detail}
	if hs[0].Line > 0 {
		ev.StartLine, ev.EndLine = hs[0].Line, hs[0].Line
	}
	ev.Excerpt = hs[0].Excerpt
	return engine.Candidate{
		Rule:       RuleAgentDirectedText,
		Subject:    engine.Subject{Kind: engine.NodeDoc, ID: d.UID, Path: d.Path, Line: hs[0].Line},
		SubjectKey: d.UID, EvidenceKey: kind,
		Evidence: []engine.Evidence{ev}, Severity: engine.High, Basis: engine.Observed, Title: t,
		Explanation: engine.Explanation{Summary: sum}, FixPrompt: f,
	}, nil
}

func render(v map[string]string) (t, sum, f string, err error) {
	if t, err = engine.RenderTemplate(title, v); err != nil {
		return "", "", "", err
	}
	if sum, err = engine.RenderTemplate(summary, v); err != nil {
		return "", "", "", err
	}
	f, err = engine.RenderTemplate(fix, v)
	return t, sum, f, err
}
