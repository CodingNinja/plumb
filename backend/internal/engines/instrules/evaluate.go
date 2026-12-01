package instrules

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
)

// Evaluate returns the candidates of every rule for in, sorted by rule, subject path, line and evidence key. The
// same input gives the same output.
func Evaluate(in Input) ([]engine.Candidate, Stats, error) {
	rules := map[engine.RuleID]engine.Rule{}
	for _, r := range Rules() {
		rules[r.ID] = r
	}
	var (
		out  []engine.Candidate
		st   Stats
		errs []error
		add  = func(c engine.Candidate, err error) {
			if err != nil {
				errs = append(errs, err)
				return
			}
			out = append(out, c)
		}
		b = builder{rules: rules}
	)
	lines := map[string][]string{}
	for i := range in.Files {
		lines[in.Files[i].Path] = in.Files[i].Lines
	}
	var (
		notBuiltOrder []string
		notBuiltBy    = map[string]*notBuiltFile{}
	)
	for i := range in.Refs {
		r := &in.Refs[i]
		if r.Kind != RefMissing {
			add(b.ref(r))
			continue
		}
		if r.RenamedTo != "" || r.Gone {
			// History shows the file existed: it no longer exists, when the sentence plainly points to it.
			if claimMissing(r, lines[r.Path]) {
				add(b.ref(r))
			}
			continue
		}
		// It never existed: not built yet, when it plainly names a file of the repository; else Plumb says nothing.
		if notBuilt(r, lines[r.Path]) {
			f := notBuiltBy[r.Doc]
			if f == nil {
				f = &notBuiltFile{}
				notBuiltBy[r.Doc] = f
				notBuiltOrder = append(notBuiltOrder, r.Doc)
			}
			f.refs = append(f.refs, r)
		}
	}
	for _, doc := range notBuiltOrder {
		add(b.notBuiltCard(notBuiltBy[doc]))
	}
	agentBy := map[string][]*Directive{}
	var agentOrder []string
	for i := range in.Directives {
		d := &in.Directives[i]
		if d.IsAbsolute && d.ScopeGlob == "" && !namesScope(d.Text, linesAbove(in.Files, d)) &&
			!blockNamesScope(fileLines(in.Files, d), d.Line) {
			add(b.absolute(d))
		}
		if d.Origin == OriginAgent {
			if _, ok := agentBy[d.Doc]; !ok {
				agentOrder = append(agentOrder, d.Doc)
			}
			agentBy[d.Doc] = append(agentBy[d.Doc], d)
		}
	}
	// One card per instruction file, not one per line: in a project built by agents every line qualifies.
	for _, doc := range agentOrder {
		add(b.agentWritten(agentBy[doc]))
	}
	for _, p := range conflicts(in.Directives, &st) {
		add(b.conflict(p))
	}
	for _, p := range drifts(in.Files, &st) {
		add(b.drift(p))
	}
	for _, s := range stale(in.Directives, in.Decisions) {
		add(b.stale(s))
	}
	slices.SortFunc(out, func(x, y engine.Candidate) int {
		return cmp.Or(
			cmp.Compare(x.Rule.String(), y.Rule.String()),
			cmp.Compare(x.Subject.Path, y.Subject.Path),
			cmp.Compare(x.Subject.Line, y.Subject.Line),
			cmp.Compare(x.EvidenceKey, y.EvidenceKey),
		)
	})
	if len(errs) > 0 {
		return nil, st, fmt.Errorf("instrules: %w", joinErrs(errs))
	}
	return out, st, nil
}

func joinErrs(errs []error) error {
	var sb strings.Builder
	for i, e := range errs {
		if i > 0 {
			sb.WriteString("; ")
		}
		sb.WriteString(e.Error())
	}
	return fmt.Errorf("%s", sb.String())
}

type builder struct{ rules map[engine.RuleID]engine.Rule }

func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

func (b builder) make(id engine.RuleID, subj engine.Subject, subjectKey, evidenceKey string, ev []engine.Evidence,
	values map[string]string, suggestion string,
) (engine.Candidate, error) {
	rule := b.rules[id]
	values["doc_name"] = engine.DocName(values["path"])
	if other, ok := values["other"]; ok {
		values["doc_name"], values["other_name"] = engine.DocNames(values["path"], other)
	}
	summary, err := engine.RenderTemplate(rule.SummaryTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	title, err := engine.RenderTemplate(rule.TitleTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(rule.FixPromptTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	return engine.Candidate{
		Rule: id, Subject: subj, SubjectKey: subjectKey, EvidenceKey: evidenceKey, Evidence: ev,
		Severity: rule.DefaultSeverity, Basis: rule.Basis, Title: title,
		Explanation: engine.Explanation{Summary: summary, Suggestion: suggestion}, FixPrompt: fix,
	}, nil
}

func docSubject(doc, path string, line int) engine.Subject {
	return engine.Subject{Kind: engine.NodeDoc, ID: doc, Path: path, Line: line}
}

func lineOf(path, oid string, line int, excerpt string, kind engine.EvidenceKind) engine.Evidence {
	return engine.Evidence{Kind: kind, Path: path, ContentOID: oid, StartLine: line, Excerpt: truncate(excerpt, engine.MaxExcerpt)}
}

func (b builder) ref(r *Ref) (engine.Candidate, error) {
	line := strconv.Itoa(r.Line)
	ev := []engine.Evidence{lineOf(r.Path, r.ContentOID, r.Line, cmp.Or(r.Excerpt, r.Target), engine.EvidenceLink)}
	values := map[string]string{"path": r.Path, "line": line, "target": r.Target}
	switch r.Kind {
	case RefMissing:
		values["renamed"] = r.RenamedTo
		return b.make(RuleDeadReference, docSubject(r.Doc, r.Path, r.Line), r.Doc, r.Target, ev, values,
			"Update or remove the reference.")
	case RefSuperseded:
		values["successor"] = r.Successor
		return b.make(RulePointsToSuperseded, docSubject(r.Doc, r.Path, r.Line), r.Doc, r.Target, ev, values,
			"Point the instruction at the current document.")
	}
	return engine.Candidate{}, fmt.Errorf("unknown reference kind %q", r.Kind)
}

func (b builder) absolute(d *Directive) (engine.Candidate, error) {
	ev := []engine.Evidence{lineOf(d.Path, d.ContentOID, d.Line, d.Text, engine.EvidenceLocation)}
	return b.make(RuleAbsoluteUnscoped, docSubject(d.Doc, d.Path, d.Line), d.Doc, d.Key, ev,
		map[string]string{"path": d.Path, "line": strconv.Itoa(d.Line)},
		"Say where or when the rule applies.")
}

// MaxAgentWrittenLines is how many line numbers the card's text names (the rest is "and N more");
// MaxAgentWrittenEvidence caps its evidence rows.
const (
	MaxAgentWrittenLines    = 10
	MaxAgentWrittenEvidence = 20
)

// agentWritten is the one card of an instruction file whose lines an agent wrote last: the lines sorted, one evidence
// row per line (capped), keyed by the file's content so the card changes when the file does. A line that holds
// several sentences is one line: it is counted, listed and shown once.
func (b builder) agentWritten(ds []*Directive) (engine.Candidate, error) {
	ds = slices.Clone(ds)
	slices.SortStableFunc(ds, func(x, y *Directive) int { return cmp.Compare(x.Line, y.Line) })
	ds = slices.CompactFunc(ds, func(x, y *Directive) bool { return x.Line == y.Line })
	first := ds[0]
	var ev []engine.Evidence
	var lines []string
	for _, d := range ds {
		if len(lines) < MaxAgentWrittenLines {
			lines = append(lines, strconv.Itoa(d.Line))
		}
		if len(ev) < MaxAgentWrittenEvidence {
			e := lineOf(d.Path, d.ContentOID, d.Line, d.Text, engine.EvidenceLocation)
			if d.OriginCommit != "" {
				e.CommitOID = d.OriginCommit
			}
			ev = append(ev, e)
		}
	}
	shown := strings.Join(lines, ", ")
	if more := len(ds) - len(lines); more > 0 {
		shown += " and " + strconv.Itoa(more) + " more"
	}
	values := map[string]string{
		"path": first.Path, "line": strconv.Itoa(first.Line), "count": strconv.Itoa(len(ds)), "lines": shown,
		"one": "",
	}
	if len(ds) == 1 {
		values["one"] = "yes"
	}
	return b.make(RuleAgentWrittenUnreviewed, docSubject(first.Doc, first.Path, first.Line), first.Doc, first.ContentOID, ev,
		values, "Review the instructions.")
}

// fileLines returns every line of the directive's file (nil when the file is not known).
func fileLines(files []File, d *Directive) []string {
	for i := range files {
		if files[i].Doc == d.Doc {
			return files[i].Lines
		}
	}
	return nil
}

// linesAbove returns the lines of the directive's file before its line (nil when the file is not known).
func linesAbove(files []File, d *Directive) []string {
	for i := range files {
		if files[i].Doc == d.Doc && d.Line > 1 && d.Line-1 <= len(files[i].Lines) {
			return files[i].Lines[:d.Line-1]
		}
	}
	return nil
}
