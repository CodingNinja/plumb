package main

import (
	"encoding/json/v2"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
)

const (
	weightObserved   = 90
	weightInferred   = 60
	weightHypothesis = 30
)

func weightOf(basis string) int {
	switch basis {
	case world.BasisObserved:
		return weightObserved
	case world.BasisInferred:
		return weightInferred
	}
	return weightHypothesis
}

func basisRank(basis string) int {
	switch basis {
	case world.BasisObserved:
		return 3
	case world.BasisInferred:
		return 2
	}
	return 1
}

func str(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func (rc *repoCtx) lineText(dc *docCtx, line int) string {
	if line < 1 || line > len(dc.p.Lines) {
		return ""
	}
	return strings.TrimSpace(dc.p.Lines[line-1])
}

// explain returns the title, summary, suggestion and evidence a real engine would state for a finding.
func (rc *repoCtx) explain(e *expFinding, dc *docCtx) (title, summary, suggestion string, ev []world.Evidence) {
	obs := func(text, p string, line int) world.Evidence {
		return world.Evidence{Text: text, Basis: e.Basis, Weight: weightOf(e.Basis), Kind: "file", Path: p, Line: line}
	}
	where := fmt.Sprintf("%s:%d", e.Path, e.Line)
	target := str(e.Details, "target")
	switch e.Rule {
	case "integrity.broken_link@1":
		title = path1(e.Path) + " links to a file that doesn't exist: " + target
		summary = fmt.Sprintf("Line %d links to `%s`, but there is no such file. Anyone who follows the link, a person or an AI agent, hits a dead end.\nPoint the link at the right file, or remove it. This card closes by itself.", e.Line, target)
		suggestion = "Did you mean " + str(e.Details, "suggestion") + "?"
		ev = append(ev, obs(target+" points to a file that is not there", e.Path, e.Line))
	case "integrity.broken_anchor@1":
		title = path1(e.Path) + " links to a section that doesn't exist: " + target
		summary = fmt.Sprintf("Line %d links to `%s`, but that document has no section with that name, so the link lands in the wrong place.\nPoint the link at a section that exists, or drop the section part. This card closes by itself.", e.Line, target)
		suggestion = "Use " + str(e.Details, "suggestion")
		ev = append(ev, obs("the file exists, but it points to a heading that is not there", e.Path, e.Line))
	case "integrity.case_mismatch@1":
		title = path1(e.Path) + " links to " + target + " with the wrong capital letters"
		summary = fmt.Sprintf("Line %d writes `%s`, but the file is called `%s`. The link works on a Mac and breaks on GitHub and Linux, where capital letters matter.\nSpell it exactly as `%s`. This card closes by itself.", e.Line, target, str(e.Details, "suggestion"), str(e.Details, "suggestion"))
		suggestion = "Use " + str(e.Details, "suggestion")
		ev = append(ev, obs("only a file with different capital letters exists", e.Path, e.Line))
	case "integrity.link_to_renamed@1":
		title = path1(e.Path) + " links to a file that was renamed: " + target
		summary = fmt.Sprintf("Line %d links to `%s`, which has been renamed to `%s`. The old link is a dead end for anyone who follows it, a person or an AI agent.\nChange the link to `%s`. This card closes by itself.", e.Line, target, str(e.Details, "suggestion"), str(e.Details, "suggestion"))
		suggestion = "Update the link to " + str(e.Details, "suggestion")
		ev = append(ev, obs("the file history shows it was renamed", e.Path, e.Line))
	case "integrity.missing_reference@1":
		title = path1(e.Path) + " mentions a file that was deleted: " + target
		summary = fmt.Sprintf("Line %d mentions `%s`, which was deleted. Anyone following the mention, a person or an AI agent, hits a dead end.\nUpdate or remove the mention. This card closes by itself.", e.Line, target)
		suggestion = "Remove or update the reference."
		ev = append(ev, obs(target+" "+linkProblem(str(e.Details, "resolution")), e.Path, e.Line))
	case "instructions.dead_reference@2", "instructions.command_mismatch@1", "instructions.absolute_unscoped@1",
		"instructions.agent_written_unreviewed@2", "instructions.duplicate_drift@1", "instructions.stale_vs_decision@1":
		title = humanizeRule(e.Rule) + ": " + truncate(str(e.Details, "note"), 90)
		summary = fmt.Sprintf("%s: %s", where, str(e.Details, "note"))
		suggestion = "Fix the instruction so an agent reading it is not misled."
		ev = append(ev, obs(str(e.Details, "note"), e.Path, e.Line))
	case "instructions.conflict@1":
		title, summary = "Instruction conflict: Combine is required here and banned in CLAUDE.md", fmt.Sprintf("%s says to use Combine for state; %s", where, str(e.Details, "note"))
		suggestion = "Decide which rule stands and delete the other."
		ev = append(ev, obs("CLAUDE.md:14 bans Combine", "CLAUDE.md", 14), obs("the rule at "+where+" requires it", e.Path, e.Line))
	case "consistency.claim_value_conflict@1":
		other := str(e.Details, "conflicts_with")
		title = fmt.Sprintf("%s says %s for CAN id %s; %s disagrees", path1(e.Path), str(e.Details, "value"), str(e.Details, "can_id"), path1(other))
		summary = fmt.Sprintf("%s gives %s for CAN id %s and %s gives a different rate.", e.Path, str(e.Details, "value"), str(e.Details, "can_id"), other)
		suggestion = "Check the decoder source and fix the document that is wrong."
		ev = append(ev, obs(fmt.Sprintf("%s says %s", e.Path, str(e.Details, "value")), e.Path, e.Line), obs("a different value is stated in "+other, other, e.Line))
	case "provenance.claim_lost_evidence@1":
		title = "A verified claim lost its evidence: " + str(e.Details, "literal") + " is gone"
		summary = fmt.Sprintf("%s was verified, then %s was removed from %s.", e.Path, str(e.Details, "literal"), str(e.Details, "lost_in"))
		suggestion = "Re-check the claim against the code and verify the document again."
		ev = append(ev, world.Evidence{Text: "verified by a human; its literal dependency " + str(e.Details, "literal") + " was later removed", Basis: e.Basis, Weight: weightOf(e.Basis), Kind: "ledger"},
			obs(str(e.Details, "literal")+" no longer appears in "+str(e.Details, "lost_in"), str(e.Details, "lost_in"), 0))
	case "agent.source_without_docs@1":
		title = fmt.Sprintf("%d source files changed without updating %s", lenOf(e.Details["source_files"]), path1(e.Path))
		summary = fmt.Sprintf("%s references %d of them and was not touched in the same range (gate: %s).", e.Path, lenOf(e.Details["referenced_source_files"]), str(e.Details, "gate"))
		suggestion = "Update the document, or record Docs-Not-Needed: in the commit."
		ev = append(ev, world.Evidence{Text: fmt.Sprintf("commit range %s touches %d EngineTrim files", shortRange(str(e.Details, "range")), lenOf(e.Details["source_files"])), Basis: e.Basis, Weight: weightOf(e.Basis), Kind: "commit"})
	case "orphan.no_inbound@1", "orphan.unreachable@1", "orphan.island@1":
		title = map[string]string{"orphan.no_inbound@1": path1(e.Path) + " isn't linked from anywhere", "orphan.unreachable@1": path1(e.Path) + " is hard to find from the README", "orphan.island@1": "Some documents only link to each other"}[e.Rule]
		summary = map[string]string{
			"orphan.no_inbound@1":  fmt.Sprintf("No document, instruction file or code comment points to %s, so readers will not find it and AI agents will not know it exists.\nLink it from the page that should lead to it, or archive it if nothing needs it. This card closes by itself.", e.Path),
			"orphan.unreachable@1": fmt.Sprintf("Starting from the README, the docs index or the navigation, %s takes more than 3 links to reach. Readers and AI agents are unlikely to get there.\nLink it from a page closer to the README, or archive it. This card closes by itself.", e.Path),
			"orphan.island@1":      "These documents link only to each other. Nothing else in the repository links to them, so readers and AI agents are unlikely to find them.\nLink the group from a page reachable from the README, or archive them together. This card closes by itself.",
		}[e.Rule]
		suggestion = "Link it from an index, or archive it if it is dead."
		ev = append(ev, obs("no inbound link from any document, code comment or instruction file", e.Path, 0))
	case "duplication.near@2", "duplication.exact@1":
		title = path1(e.Path) + " repeats another document"
		summary = fmt.Sprintf("%s says much the same as another document. Once they say different things, readers and AI agents cannot tell which one is right.\nMerge them, or keep one and link to it from the other. This card closes by itself.", e.Path)
		suggestion = "SUGGESTED (never automatic): merge the copy into the original."
		ev = append(ev, obs("overlap measured over the two files", e.Path, 0))
	default:
		note := str(e.Details, "note")
		title = humanizeRule(e.Rule) + " · " + path1(e.Path)
		if note != "" {
			title = humanizeRule(e.Rule) + ": " + truncate(note, 90)
		}
		summary = fmt.Sprintf("%s: %s", where, firstNonEmpty(note, title))
		if note != "" {
			ev = append(ev, obs(note, e.Path, e.Line))
		}
		for _, k := range sortedKeys(e.Details) {
			if v, ok := e.Details[k].(string); ok && k != "note" && len(ev) < 3 {
				ev = append(ev, obs(k+": "+truncate(v, 100), e.Path, e.Line))
			}
		}
		if len(ev) == 0 {
			ev = append(ev, obs("rule "+e.Rule+" matched", e.Path, e.Line))
		}
	}
	if l := rc.lineText(dc, e.Line); l != "" {
		ev = append(ev, world.Evidence{Text: "line " + strconv.Itoa(e.Line) + ": " + truncate(l, 120), Basis: world.BasisObserved, Weight: weightObserved, Kind: "file", Path: e.Path, Line: e.Line})
	}
	return title, summary, suggestion, ev
}

func lenOf(v any) int {
	if l, ok := v.([]any); ok {
		return len(l)
	}
	return 0
}

func shortRange(r string) string {
	from, to, ok := strings.Cut(r, "..")
	if !ok {
		return r
	}
	return shortHash(from) + ".." + shortHash(to)
}

func firstNonNil(vs ...any) any {
	for _, v := range vs {
		if v != nil {
			return v
		}
	}
	return "similar content"
}

func humanizeRule(rule string) string {
	name := rule
	if i := strings.Index(name, "@"); i >= 0 {
		name = name[:i]
	}
	if i := strings.Index(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return capital(strings.ReplaceAll(name, "_", " "))
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func (rc *repoCtx) newFinding(e *expFinding, dc *docCtx) world.Finding {
	title, summary, suggestion, ev := rc.explain(e, dc)
	rule := e.Rule
	cat := rule
	if i := strings.Index(rule, "."); i > 0 {
		cat = rule[:i]
	}
	fp := hashHex(32, rule, e.Path, strconv.Itoa(e.Line), str(e.Details, "target"), e.Scenario)
	dj, _ := json.Marshal(e.Details, json.Deterministic(true))
	f := world.Finding{
		ID: "f_" + hashHex(12, rc.id, fp), RepoID: rc.id, Fingerprint: fp, Rule: rule, Category: cat, Severity: e.Severity, Basis: e.Basis,
		DefaultState: e.DefaultState, State: e.DefaultState, SubjectKind: "doc", SubjectID: dc.d.ID, SubjectPath: dc.raw.Path, SubjectLine: e.Line,
		Title: title, Summary: summary, Evidence: ev, Suggestion: suggestion,
		FixPrompt:    fmt.Sprintf("In %s at line %d: %s. Change only what the finding names and keep the rest of the document as written.", e.Path, e.Line, summary),
		EvidenceHash: hashHex(32, rule, string(dj)), DetectedAt: dc.d.LastChange.At, FirstSeen: dc.d.LastChange.Commit, Scenario: e.Scenario,
	}
	sort.SliceStable(f.Evidence, func(i, j int) bool { return basisRank(f.Evidence[i].Basis) > basisRank(f.Evidence[j].Basis) })
	return f
}

// extraSpec is a deterministic low-severity finding derived from simple rules.
type extraSpec struct {
	rule, severity, basis string
	path                  string
	line                  int
	note                  string
	detail                map[string]any
}

// buildFindings creates the planted findings from expectations.json (for docs in this repo) plus extras.
func (rc *repoCtx) buildFindings(b *builder) []world.Finding {
	var out []world.Finding
	have := map[string]bool{}
	key := func(rule, p string, line int) string { return rule + "|" + p + "|" + strconv.Itoa(line) }
	for _, e := range b.fx.exp.Findings {
		dc := rc.byPath[e.Path]
		if dc == nil {
			continue
		}
		out = append(out, rc.newFinding(e, dc))
		have[key(e.Rule, e.Path, e.Line)] = true
		have[e.Rule+"|"+e.Path] = true
	}
	for _, x := range rc.extras(b, have) {
		dc := rc.byPath[x.path]
		e := &expFinding{
			Scenario: "demo:" + x.rule, Rule: x.rule, Path: x.path, Line: x.line, Severity: x.severity, Basis: x.basis,
			DefaultState: defaultState(x.basis), Details: x.detail,
		}
		if e.Details == nil {
			e.Details = map[string]any{}
		}
		e.Details["note"] = x.note
		f := rc.newFinding(e, dc)
		f.Summary = x.note
		f.Title = x.note
		if i := strings.Index(f.Title, ". "); i > 0 {
			f.Title = f.Title[:i]
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SubjectPath != out[j].SubjectPath {
			return out[i].SubjectPath < out[j].SubjectPath
		}
		if out[i].Rule != out[j].Rule {
			return out[i].Rule < out[j].Rule
		}
		return out[i].Fingerprint < out[j].Fingerprint
	})
	return out
}

func defaultState(basis string) string {
	if basis == world.BasisObserved {
		return world.StateConfirmed
	}
	return world.StateSuspected
}

func exemptFromOrphan(dc *docCtx) bool {
	switch dc.d.Intent.Value {
	case "changelog", "agent_instructions", "readme", "generated_reference", "lfs_pointer":
		return true
	}
	return strings.HasPrefix(dc.raw.Path, "docs/decisions/") || dc.d.Demo || dc.raw.Deleted || dc.raw.Branch != dc.d.Branch
}

func (rc *repoCtx) extras(b *builder, have map[string]bool) []extraSpec {
	var out []extraSpec
	add := func(x extraSpec) {
		if have[x.rule+"|"+x.path] {
			return
		}
		have[x.rule+"|"+x.path] = true
		out = append(out, x)
	}
	// Reachability from the roots within 3 hops (APP_DESIGN 10.5).
	reach := map[string]int{}
	var queue []string
	for _, dc := range rc.docs {
		base := path.Base(dc.raw.Path)
		if strings.HasPrefix(strings.ToLower(base), "readme") || dc.raw.Path == "docs/index.md" || dc.d.Intent.Value == "agent_instructions" || strings.HasPrefix(dc.raw.Path, "docs/decisions/") {
			reach[dc.raw.Path] = 0
			queue = append(queue, dc.raw.Path)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if reach[cur] >= 3 {
			continue
		}
		for _, o := range rc.byPath[cur].outDocs {
			if _, ok := reach[o]; !ok {
				reach[o] = reach[cur] + 1
				queue = append(queue, o)
			}
		}
	}
	for _, dc := range rc.docs {
		p := dc.raw.Path
		if exemptFromOrphan(dc) {
			continue
		}
		switch {
		case len(dc.inbound) == 0:
			add(extraSpec{
				rule: "orphan.no_inbound@1", severity: world.SevLow, basis: world.BasisObserved, path: p, line: 1,
				note: fmt.Sprintf("Nothing links to %s. No document, code comment or instruction file points at it.", path.Base(p)),
			})
		default:
			if _, ok := reach[p]; !ok {
				add(extraSpec{
					rule: "orphan.unreachable@1", severity: world.SevInfo, basis: world.BasisObserved, path: p, line: 1,
					note: path.Base(p) + " cannot be reached from a README or index within 3 links.",
				})
			}
		}
	}
	for _, dc := range rc.docs {
		p := dc.raw.Path
		days := int(b.asOf.Sub(dc.d.LastChange.At).Hours() / 24)
		if days >= 120 && dc.d.Freshness.Band != world.BandExempt && dc.d.Lifecycle.Final == world.LifeActive && !dc.d.Demo && dc.d.Intent.Value != "decision" {
			add(extraSpec{
				rule: "staleness.long_unchanged@1", severity: world.SevLow, basis: world.BasisInferred, path: p, line: 1,
				note:   fmt.Sprintf("%s has not changed for %d days while %d source files it relates to did.", path.Base(p), days, len(dc.deps)),
				detail: map[string]any{"days_unchanged": days},
			})
		}
		if dc.d.Demo || dc.raw.Deleted {
			continue
		}
		if dc.d.Words > 0 && dc.d.Words < 110 {
			add(extraSpec{
				rule: "quality.thin_document@1", severity: world.SevInfo, basis: world.BasisObserved, path: p, line: 1,
				note: fmt.Sprintf("%s has only %d words.", path.Base(p), dc.d.Words), detail: map[string]any{"words": dc.d.Words},
			})
		}
		if dc.d.Words >= 40 && len(dc.p.Headings) < 2 {
			add(extraSpec{
				rule: "quality.no_sections@1", severity: world.SevInfo, basis: world.BasisObserved, path: p, line: 1,
				note: fmt.Sprintf("%s has %d words and no sections to navigate by.", path.Base(p), dc.d.Words),
			})
		}
		if dc.d.Intent.Basis == "ai_hypothesis" {
			add(extraSpec{
				rule: "classification.intent_unconfirmed@1", severity: world.SevInfo, basis: world.BasisHypothesis, path: p, line: 1,
				note: fmt.Sprintf("Plumb is guessing what %s is for (%s). Confirm or correct it.", path.Base(p), intentPhrase(dc.d.Intent.Value)),
			})
		}
		switch {
		case (dc.d.Intent.Value == "session_notes" || dc.d.Intent.Value == "investigation") && days >= 30 && !rc.cl.burst[p]:
			add(extraSpec{
				rule: "lifecycle.temporary_never_finalised@1", severity: world.SevLow, basis: world.BasisInferred, path: p, line: 1,
				note: fmt.Sprintf("%s looks like working notes and nothing has finalised them in %d days.", path.Base(p), days),
			})
		case dc.d.Intent.Value == "design_proposal" && days >= 60:
			add(extraSpec{
				rule: "lifecycle.proposal_not_decided@1", severity: world.SevLow, basis: world.BasisInferred, path: p, line: 1,
				note: fmt.Sprintf("%s proposes a design and no decision record followed in %d days.", path.Base(p), days),
			})
		}
	}
	// Missing references and broken links that the planted scenarios do not cover.
	for i := range rc.links {
		l := &rc.links[i]
		dc := rc.byPath[l.FromPath]
		if dc == nil || dc.d.Demo {
			continue
		}
		var rule, sev, note string
		switch l.Status {
		case world.LinkMissingFile:
			if l.Kind == world.LinkKindLink {
				rule, sev, note = "integrity.broken_link@1", world.SevMedium, fmt.Sprintf("Link to %s is broken.", l.Target)
			} else {
				rule, sev, note = "integrity.missing_reference@1", world.SevMedium, fmt.Sprintf("%s mentions %s, which no longer exists.", path.Base(l.FromPath), l.Target)
			}
		case world.LinkMissingSymbol:
			rule, sev, note = "integrity.missing_reference@1", world.SevMedium, fmt.Sprintf("%s mentions %s(), which no source file defines.", path.Base(l.FromPath), l.Target)
		default:
			continue
		}
		if have[rule+"|"+l.FromPath+"|"+strconv.Itoa(l.Line)] || have[rule+"|"+l.FromPath] {
			continue
		}
		switch dc.d.Intent.Value {
		case "architecture", "specification", "api_reference", "agent_instructions":
			sev = world.SevHigh
		}
		add(extraSpec{
			rule: rule, severity: sev, basis: world.BasisObserved, path: l.FromPath, line: l.Line, note: note,
			detail: map[string]any{"target": l.Target, "resolution": l.Status},
		})
	}
	out = append(out, rc.sameTopic(have)...)
	return out
}

// sameTopic proposes AI-adjudicated "same topic" pairs: hypotheses only, never observed.
func (rc *repoCtx) sameTopic(have map[string]bool) []extraSpec {
	type pair struct {
		a, b string
		j    float64
	}
	var pairs []pair
	words := map[string]map[string]bool{}
	for _, dc := range rc.docs {
		set := map[string]bool{}
		for w := range strings.FieldsSeq(strings.ToLower(dc.d.Title)) {
			if len(w) > 3 {
				set[w] = true
			}
		}
		words[dc.raw.Path] = set
	}
	for i, x := range rc.docs {
		for _, y := range rc.docs[i+1:] {
			if x.d.Demo || y.d.Demo || path.Dir(x.raw.Path) == path.Dir(y.raw.Path) && strings.HasPrefix(x.raw.Path, "docs/meetings/") {
				continue
			}
			a, c := words[x.raw.Path], words[y.raw.Path]
			inter := 0
			for w := range a {
				if c[w] {
					inter++
				}
			}
			union := len(a) + len(c) - inter
			if union >= 3 && inter >= 2 {
				pairs = append(pairs, pair{x.raw.Path, y.raw.Path, float64(inter) / float64(union)})
			}
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].j != pairs[j].j {
			return pairs[i].j > pairs[j].j
		}
		return pairs[i].a+pairs[i].b < pairs[j].a+pairs[j].b
	})
	var out []extraSpec
	for _, p := range pairs {
		if len(out) >= 14 || have["duplication.same_topic@1|"+p.a] {
			continue
		}
		have["duplication.same_topic@1|"+p.a] = true
		out = append(out, extraSpec{
			rule: "duplication.same_topic@1", severity: world.SevLow, basis: world.BasisHypothesis, path: p.a, line: 1,
			note:   fmt.Sprintf("%s and %s may cover the same topic (title overlap %.0f%%).", path.Base(p.a), path.Base(p.b), p.j*100),
			detail: map[string]any{"other_path": p.b, "title_jaccard": round1(p.j * 100)},
		})
	}
	return out
}

// aiLine builds an AI hypothesis line: basis hypothesis, with model, prompt version, input hash and date.
func (b *builder) aiLine(text, input string, minutesBefore int) *world.AIHypothesis {
	return &world.AIHypothesis{
		Text: text, Basis: world.BasisHypothesis, Model: "apple-foundation-on-device", PromptVersion: "adjudicate@3",
		InputHash: hashHex(32, input), At: b.asOf.Add(-time.Duration(minutesBefore) * time.Minute),
	}
}

// intentPhrase says in plain words what a document is, for text such as "Plumb is guessing what X is for (a plan)".
// The words follow the Swift reader's intent names (ReaderScreen.xcstrings); an unknown intent is a general note.
func intentPhrase(intent string) string {
	switch intent {
	case "readme":
		return "a README"
	case "architecture":
		return "an architecture note"
	case "design_proposal":
		return "a design proposal"
	case "decision":
		return "a decision"
	case "specification":
		return "a specification"
	case "api_reference":
		return "an API reference"
	case "guide_setup":
		return "a guide"
	case "plan":
		return "a plan"
	case "todo":
		return "a to-do list"
	case "investigation":
		return "an investigation"
	case "session_notes":
		return "session notes"
	case "agent_instructions":
		return "instructions for AI agents"
	case "changelog":
		return "a changelog"
	case "meeting_notes":
		return "meeting notes"
	case "test_docs":
		return "test documentation"
	case "research":
		return "research"
	case "policy":
		return "a policy"
	case "generated_reference":
		return "a generated reference"
	default:
		return "a general note"
	}
}

// linkProblem says in plain words what is wrong with a link or mention, from its resolution status.
func linkProblem(status string) string {
	switch status {
	case world.LinkMissingAnchor:
		return "points to a heading that is not there"
	case world.LinkMissingSymbol:
		return "is not found in the code any more"
	case world.LinkMissingCommand:
		return "is not a command that exists any more"
	default:
		return "points to a file that is not there"
	}
}

// methodPhrase says in plain words how a document was verified, from the ledger's method code.
func methodPhrase(method string) string {
	if method == "human_review" {
		return "a person read it"
	}
	return "checked by Plumb"
}
