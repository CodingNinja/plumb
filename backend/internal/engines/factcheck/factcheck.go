package factcheck

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
)

// Doc is one document. Bytes are only needed for the version claims; nil skips them.
type Doc struct {
	UID, Path, ContentOID, Intent string
	Bytes                         []byte
}

// Mention is a command mention the link resolver found missing (status missing_command) in the document.
type Mention struct {
	DocUID string
	Raw    string
	Line   int
}

// Fact is one manifest fact (store.FactRecord).
type Fact struct {
	Key, Value, SourcePath string
	SourceLine             int
}

// Input is everything the engine reads.
type Input struct {
	Docs     []Doc
	Mentions []Mention
	Facts    []Fact
}

// CommandDetail is the evidence detail of a command mismatch.
type CommandDetail struct {
	Reason  string `json:"reason"`
	Command string `json:"command"`
	Tool    string `json:"tool,omitempty"`
}

// ToolchainDetail is the evidence detail of a toolchain mismatch.
type ToolchainDetail struct {
	Tool      string `json:"tool"`
	Claimed   string `json:"claimed"`
	FactKey   string `json:"fact_key"`
	FactValue string `json:"fact_value"`
	FactPath  string `json:"fact_path"`
}

var packageManagers = []string{"npm", "pnpm", "yarn", "bun", "deno", "pip", "poetry", "uv", "cargo", "bundler", "gem"}

// checked reports whether the intent is one the rules apply to.
func checked(intent string) bool {
	return intent == IntentAgentInstructions || intent == IntentGuideSetup || intent == IntentReadme
}

func severityOf(intent string) engine.Severity {
	if intent == IntentAgentInstructions {
		return engine.High
	}
	return engine.Medium
}

// Findings returns the candidates, ordered by path, rule and evidence key.
func Findings(in *Input) ([]engine.Candidate, error) {
	docs := slices.Clone(in.Docs)
	slices.SortFunc(docs, func(a, b Doc) int { return strings.Compare(a.Path, b.Path) })
	facts := slices.Clone(in.Facts)
	slices.SortFunc(facts, func(a, b Fact) int {
		if c := strings.Compare(a.Key, b.Key); c != 0 {
			return c
		}
		return strings.Compare(a.SourcePath, b.SourcePath)
	})
	byDoc := map[string][]Mention{}
	for _, m := range in.Mentions {
		byDoc[m.DocUID] = append(byDoc[m.DocUID], m)
	}
	var out []engine.Candidate
	for i := range docs {
		d := &docs[i]
		if !checked(d.Intent) {
			continue
		}
		cs, err := commandFindings(d, byDoc[d.UID], facts)
		if err != nil {
			return nil, err
		}
		out = append(out, cs...)
		ts, err := toolchainFindings(d, facts)
		if err != nil {
			return nil, err
		}
		out = append(out, ts...)
	}
	return out, nil
}

// parseMention returns the first command of a mention that names a package manager, make, just or a script, with
// its tool word, the way the link resolver reads it.
func parseMention(raw string) (line string, tool string, args []string) {
	line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "$ "))
	r := strings.NewReplacer("&&", "\x00", "||", "\x00", ";", "\x00", "|", "\x00")
	for _, seg := range strings.Split(r.Replace(line), "\x00") {
		f := strings.Fields(seg)
		for len(f) > 0 && strings.Contains(f[0], "=") && !strings.ContainsAny(f[0][:strings.IndexByte(f[0], '=')], "/-.") {
			f = f[1:]
		}
		if len(f) == 0 {
			continue
		}
		t := f[0]
		if slices.Contains(packageManagers, t) || t == "make" || t == "just" || strings.HasPrefix(t, "./") {
			return line, t, f[1:]
		}
	}
	return line, "", nil
}

func factOf(facts []Fact, key string) (Fact, bool) {
	for _, f := range facts {
		if f.Key == key {
			return f, true
		}
	}
	return Fact{}, false
}

func commandFindings(d *Doc, ms []Mention, facts []Fact) ([]engine.Candidate, error) {
	slices.SortFunc(ms, func(a, b Mention) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Raw, b.Raw)
	})
	seen := map[string]bool{}
	wrongPM := map[string]int{}
	var out []engine.Candidate
	for _, m := range ms {
		line, tool, args := parseMention(m.Raw)
		if line == "" {
			continue
		}
		if !manifestSeen(facts, tool) {
			continue // no Makefile, justfile or package manifest was read: nothing to compare the command with
		}
		key := strconv.Itoa(m.Line) + ":" + strings.NewReplacer("\x1f", " ", "\n", " ").Replace(line)
		if seen[key] {
			continue
		}
		seen[key] = true
		detail := CommandDetail{Reason: ReasonMissingTarget, Command: line, Tool: tool}
		hint := "Check the scripts or targets the repository defines."
		why := "this repository defines no script or target with that name"
		ev := []engine.Evidence{{
			Kind: engine.EvidenceLocation, Path: d.Path, ContentOID: d.ContentOID,
			StartLine: m.Line, EndLine: m.Line, Excerpt: excerpt(line),
		}}
		if pm, ok := factOf(facts, "package_manager"); ok && slices.Contains(packageManagers, tool) && pm.Value != tool {
			// One finding per wrong package manager and document ("says npm, the repository uses pnpm"); its
			// later mentions are more evidence for the same finding, not new findings.
			if i, dup := wrongPM[tool]; dup {
				out[i].Evidence = append(out[i].Evidence, ev[0])
				continue
			}
			wrongPM[tool] = len(out)
			detail.Reason = ReasonWrongPackageManager
			hint = "This repository uses " + pm.Value + " (" + pm.SourcePath + ")."
			why = "this repository uses " + pm.Value + " (" + pm.SourcePath + "), not " + tool
			ev = append(ev, factEvidence(pm))
		} else if tool != "" && len(args) > 0 {
			if pm, ok := factOf(facts, "package_manager"); ok && slices.Contains(packageManagers, tool) {
				ev = append(ev, factEvidence(pm))
			}
		}
		raw, err := json.Marshal(detail)
		if err != nil {
			return nil, err
		}
		ev[0].Detail = raw
		v := map[string]string{
			"doc_path": d.Path, "doc_name": engine.DocName(d.Path), "line": strconv.Itoa(m.Line), "command": excerpt(line),
			"reason": detail.Reason, "hint": hint, "why": why,
		}
		t, sum, f, err := render(cmdTitle, cmdSummary, cmdFix, v)
		if err != nil {
			return nil, err
		}
		out = append(out, engine.Candidate{
			Rule: RuleCommandMismatch, Subject: engine.Subject{Kind: engine.NodeDoc, ID: d.UID, Path: d.Path, Line: m.Line},
			SubjectKey: d.UID, EvidenceKey: key, Evidence: ev, Severity: severityOf(d.Intent), Basis: engine.Observed,
			Title: t, Explanation: engine.Explanation{Summary: sum}, FixPrompt: f,
		})
	}
	return out, nil
}

// manifestSeen reports whether the repository has the manifest a command of tool is checked against: a Makefile
// (make:* facts), a justfile (just:*) or a package manifest (package_manager, script:*). A repository without one
// gives the rule no observation to stand on, so its commands are not reported (decisions/m5-35-fixture-fixes.md).
func manifestSeen(facts []Fact, tool string) bool {
	var prefixes []string
	switch {
	case tool == "make", tool == "just":
		prefixes = []string{tool + ":"}
	case slices.Contains(packageManagers, tool):
		prefixes = []string{"package_manager", "script:"}
	default:
		return true
	}
	return slices.ContainsFunc(facts, func(f Fact) bool {
		return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(f.Key, p) })
	})
}

func factEvidence(f Fact) engine.Evidence {
	return engine.Evidence{
		Kind: engine.EvidenceFact, Path: f.SourcePath, StartLine: f.SourceLine, EndLine: f.SourceLine,
		Excerpt: excerpt(f.Key + "=" + f.Value),
	}
}

func excerpt(s string) string {
	if len(s) > 200 {
		n := 200
		for n > 0 && !utf8.RuneStart(s[n]) { // cut before the rune that straddles the limit
			n--
		}
		s = s[:n]
	}
	return s
}

func render(tt, st, ft string, v map[string]string) (title, summary, fix string, err error) {
	if title, err = engine.RenderTemplate(tt, v); err != nil {
		return "", "", "", err
	}
	if summary, err = engine.RenderTemplate(st, v); err != nil {
		return "", "", "", err
	}
	fix, err = engine.RenderTemplate(ft, v)
	return title, summary, fix, err
}

// toolchain describes how a tool's version is claimed in prose and which facts speak for it.
type toolchain struct {
	name  string
	re    *regexp.Regexp
	facts []string
}

var toolchains = []toolchain{
	{"Node", regexp.MustCompile(`(?i)\b(?:node(?:\.js)?|nodejs|nvm (?:use|install))\s+(?:v|version\s+|>=\s*|≥\s*)?(\d+(?:\.\d+){0,2})\b`), []string{"node.version", "engines.node"}},
	{"Go", regexp.MustCompile(`(?i)\bgo\s+(?:version\s+|>=\s*|≥\s*)?(1\.\d+(?:\.\d+)?)\b`), []string{"go.version", "go.toolchain"}},
	{"Swift", regexp.MustCompile(`(?i)\bswift(?:\s+tools)?\s+(?:version\s+|>=\s*|≥\s*)?(\d+\.\d+(?:\.\d+)?)\b`), []string{"swift.tools"}},
	{"Python", regexp.MustCompile(`(?i)\bpython\s*(?:version\s+|>=\s*|≥\s*)?(3(?:\.\d+){0,2})\b`), []string{"python.version", "python.requires"}},
}

var historical = regexp.MustCompile(`(?i)\b(previously|used to|formerly|legacy|deprecated|no longer|older|before)\b`)

func toolchainFindings(d *Doc, facts []Fact) ([]engine.Candidate, error) {
	if len(d.Bytes) == 0 || len(facts) == 0 {
		return nil, nil
	}
	body := d.Bytes
	if len(body) > MaxScanBytes {
		body = body[:MaxScanBytes]
	}
	seen := map[string]bool{}
	var out []engine.Candidate
	for n, ln := range bytes.Split(body, []byte("\n")) {
		if len(ln) > MaxLineBytes {
			ln = ln[:MaxLineBytes]
		}
		line := string(ln)
		if historical.MatchString(line) {
			continue
		}
		for _, tc := range toolchains {
			for _, m := range tc.re.FindAllStringSubmatch(line, -1) {
				claimed := m[1]
				var known []Fact
				for _, f := range facts {
					if slices.Contains(tc.facts, f.Key) {
						known = append(known, f)
					}
				}
				if len(known) == 0 {
					continue
				}
				verdict, comparable := false, false
				for _, f := range known {
					ok, cmp := compatible(claimed, f.Value)
					comparable = comparable || cmp
					verdict = verdict || (cmp && ok)
				}
				if !comparable || verdict {
					continue
				}
				key := tc.name + ":" + claimed
				if seen[key] {
					continue
				}
				seen[key] = true
				if len(seen) > MaxClaimsPerDoc {
					return out, nil
				}
				c, err := toolchainCandidate(d, tc.name, claimed, n+1, line, known[0])
				if err != nil {
					return nil, err
				}
				out = append(out, c)
			}
		}
	}
	return out, nil
}

func toolchainCandidate(d *Doc, tool, claimed string, line int, text string, f Fact) (engine.Candidate, error) {
	raw, err := json.Marshal(ToolchainDetail{Tool: tool, Claimed: claimed, FactKey: f.Key, FactValue: f.Value, FactPath: f.SourcePath})
	if err != nil {
		return engine.Candidate{}, err
	}
	v := map[string]string{
		"doc_path": d.Path, "doc_name": engine.DocName(d.Path), "line": strconv.Itoa(line), "tool": tool, "claimed": claimed,
		"fact_path": f.SourcePath, "fact_value": f.Value, "fact_key": f.Key,
	}
	t, sum, fx, err := render(tcTitle, tcSummary, tcFix, v)
	if err != nil {
		return engine.Candidate{}, err
	}
	return engine.Candidate{
		Rule: RuleToolchainMismatch, Subject: engine.Subject{Kind: engine.NodeDoc, ID: d.UID, Path: d.Path, Line: line},
		SubjectKey: d.UID, EvidenceKey: tool + ":" + claimed,
		Evidence: []engine.Evidence{
			{Kind: engine.EvidenceLocation, Path: d.Path, ContentOID: d.ContentOID, StartLine: line, EndLine: line, Excerpt: excerpt(strings.TrimSpace(text)), Detail: raw},
			factEvidence(f),
		},
		Severity: severityOf(d.Intent), Basis: engine.Observed, Title: t,
		Explanation: engine.Explanation{Summary: sum},
		FixPrompt:   fx,
	}, nil
}

// compatible reports whether the claimed version agrees with the fact's value, and whether the two could be
// compared at all (a value like "lts/*" cannot).
func compatible(claimed, value string) (ok, comparable bool) {
	value = strings.TrimSpace(value)
	op := ""
	for _, p := range []string{">=", "^", "~>", "~", ">", "="} {
		if strings.HasPrefix(value, p) {
			op, value = p, strings.TrimSpace(strings.TrimPrefix(value, p))
			break
		}
	}
	value = strings.TrimPrefix(value, "v")
	if i := strings.IndexAny(value, " ,|<"); i >= 0 { // a range of several bounds is not compared
		return false, false
	}
	cv, cok := nums(claimed)
	fv, fok := nums(value)
	if !cok || !fok {
		return false, false
	}
	switch op {
	case ">=", ">":
		return compare(cv, fv) >= 0, true
	case "^", "~>", "~":
		return len(cv) > 0 && cv[0] == fv[0] && compare(cv, fv) >= 0, true
	}
	n := min(len(cv), len(fv))
	return slices.Equal(cv[:n], fv[:n]), true
}

// nums parses "22", "3.10", "20.x" to numbers; ok is false for anything else.
func nums(s string) ([]int, bool) {
	var out []int
	for p := range strings.SplitSeq(s, ".") {
		if p == "x" || p == "*" {
			break
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, len(out) > 0
}

func compare(a, b []int) int {
	for i := range max(len(a), len(b)) {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x - y
		}
	}
	return 0
}
