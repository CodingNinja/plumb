package integrity

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// Link is one link or mention of a document with the result of resolving it in the snapshot.
type Link struct {
	// Ordinal is the link's position in its content; with the content oid it is the evidence key.
	Ordinal int
	Kind    string
	Raw     string
	// Written is the target as written (links.target_path), Anchor its fragment.
	Written string
	Anchor  string
	Line    int
	// StartByte and EndByte are the link's byte range in the original file.
	StartByte, EndByte int
	// Status is link_resolutions.status.
	Status string
	// TargetFile is the resolved or normalised target path ("" when none): for a missing file the path that does
	// not exist, for a case mismatch the exact-case path, for a missing anchor the document that lacks it.
	TargetFile string
	// RenamedTo is the path lineage says a missing file now has ("" for none).
	RenamedTo string
	// Sentence is the sentence the mention is written in ("" when the adapter did not read it): Narrated reads it.
	Sentence string
}

// Doc is one document of the snapshot with its links and the facts the severity rule reads.
type Doc struct {
	ID, Path, ContentOID string
	Intent               string
	// AuthorityLabel is snapshot_documents.authority_label ("" when none).
	AuthorityLabel string
	Links          []Link
}

// Findings returns the candidates of the five integrity rules for docs, in the order of docs then of links. A
// candidate is observed (so confirmed by default) and carries the link as its evidence. Documents of intent
// agent_instructions yield none (M5 owns them), and links that resolved, were not checked out, are external or
// ambiguous yield none. A missing reference is a path or symbol that history says was deleted (tree.DeletedPaths and
// DeletedSymbols; a name that never existed gives none), and all mentions of one target in one document make one
// candidate whose evidence is every mention, the first mention being its line.
func Findings(docs []Doc, tree *Tree) ([]engine.Candidate, error) {
	if tree == nil {
		tree = &Tree{}
	}
	var out []engine.Candidate
	for i := range docs {
		d := &docs[i]
		if d.Intent == IntentAgentInstructions {
			continue
		}
		var items []*item
		byTarget := map[string]*item{}
		for j := range d.Links {
			l := &d.Links[j]
			v, ok := classify(d, l, tree)
			if !ok {
				continue
			}
			if v.rule == RuleMissingReference {
				if it, dup := byTarget[v.target]; dup {
					it.links = append(it.links, l)
					continue
				}
				it := &item{v: v, links: []*Link{l}}
				byTarget[v.target] = it
				items = append(items, it)
				continue
			}
			items = append(items, &item{v: v, links: []*Link{l}})
		}
		// A document that both links and mentions one missing file states one fact: the link's finding says it.
		linked := map[string]bool{}
		for _, it := range items {
			if it.v.rule == RuleBrokenLink || it.v.rule == RuleLinkToRenamed {
				linked[strings.Trim(it.v.target, "/")] = true
			}
		}
		for _, it := range items {
			if it.v.rule == RuleMissingReference && linked[strings.Trim(it.v.target, "/")] {
				continue
			}
			c, err := candidate(d, it)
			if err != nil {
				return nil, fmt.Errorf("integrity: %s:%d: %w", d.Path, it.links[0].Line, err)
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// item is one finding in the making: a verdict and the links (mentions) that raise it, in document order.
type item struct {
	v     verdict
	links []*Link
}

// MissingReferenceSeverity is the severity of a missing reference in d: high when the intent is architecture,
// specification, api_reference or agent_instructions, or the document is a source of truth, else medium (§10.5).
func MissingReferenceSeverity(d *Doc) engine.Severity {
	switch d.Intent {
	case IntentArchitecture, IntentSpecification, IntentAPIReference, IntentAgentInstructions:
		return engine.High
	}
	if d.AuthorityLabel == AuthoritySourceOfTruth {
		return engine.High
	}
	return engine.Medium
}

// verdict is what a link's status maps to.
type verdict struct {
	rule                engine.RuleID
	severity            engine.Severity
	title, summary, fix string
	target              string
	suggestion          string
	renamedTo           string
	candidate           string
	// deleted is the history of a missing reference's target.
	deleted Deletion
}

func candidate(d *Doc, it *item) (engine.Candidate, error) {
	v, l := &it.v, it.links[0]
	values := map[string]string{
		"doc_path": d.Path, "doc_name": path.Base(d.Path), "thing": "file", "line": strconv.Itoa(l.Line), "start_byte": strconv.Itoa(l.StartByte),
		"end_byte": strconv.Itoa(l.EndByte), "raw": truncate(l.Raw, MaxRawChars), "target": v.target,
		"suggestion": v.suggestion, "renamed_to": v.renamedTo, "candidate": v.candidate, "no_replacement": "",
		"commit": v.deleted.short(), "date": v.deleted.Date, "more": "", "lines": "",
	}
	if v.rule == RuleMissingReference {
		if l.Kind == KindSymbolMention {
			values["thing"] = "code name"
		}
		if v.renamedTo == "" && v.candidate == "" {
			values["no_replacement"] = "yes"
		}
		if len(it.links) > 1 {
			lines := make([]string, 0, len(it.links)-1)
			for _, m := range it.links[1:] {
				lines = append(lines, strconv.Itoa(m.Line))
			}
			values["more"], values["lines"] = "yes", "line "+strings.Join(lines, ", ")
			if len(lines) > 1 {
				values["lines"] = "lines " + strings.Join(lines, ", ")
			}
		}
	}
	title, err := engine.RenderTemplate(v.title, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	summary, err := engine.RenderTemplate(v.summary, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(v.fix, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	evidence := make([]engine.Evidence, 0, len(it.links))
	for _, m := range it.links {
		detail, err := evidenceDetail(m, v)
		if err != nil {
			return engine.Candidate{}, err
		}
		kind := engine.EvidenceLink
		if m.Kind == KindPathMention || m.Kind == KindSymbolMention {
			kind = engine.EvidencePathMention
			if m.Kind == KindSymbolMention {
				kind = engine.EvidenceSymbolMatch
			}
		}
		evidence = append(evidence, engine.Evidence{
			Kind: kind, Path: d.Path, ContentOID: d.ContentOID, StartLine: m.Line, EndLine: m.Line,
			Excerpt: truncate(m.Raw, engine.MaxExcerpt), Detail: detail,
		})
	}
	sugg := firstNonEmpty(v.suggestion, v.renamedTo, v.candidate)
	// The document uid and the link's content oid and ordinal: the finding follows the document across renames
	// and keeps its fingerprint while the link is untouched. A missing reference is one finding per document and
	// target, so it is keyed by the target alone and survives any edit of the document that leaves it deleted.
	evidenceKey := d.ContentOID + ":" + strconv.Itoa(l.Ordinal)
	if v.rule == RuleMissingReference {
		evidenceKey = v.target
	}
	return engine.Candidate{
		Rule:       v.rule,
		Subject:    engine.Subject{Kind: engine.NodeDoc, ID: d.ID, Path: d.Path, Line: l.Line},
		SubjectKey: d.ID, EvidenceKey: evidenceKey,
		Evidence: evidence,
		Severity: v.severity, Basis: engine.Observed, Title: title,
		Explanation: engine.Explanation{Summary: summary, Suggestion: sugg}, FixPrompt: fix,
	}, nil
}

// classify maps a link's status to its rule, severity and suggestion.
func classify(d *Doc, l *Link, tree *Tree) (verdict, bool) {
	shown := firstNonEmpty(l.TargetFile, l.Written, l.Raw)
	switch l.Kind {
	case KindPathMention, KindSymbolMention:
		if (l.Kind == KindPathMention && l.Status != StatusMissingFile) ||
			(l.Kind == KindSymbolMention && l.Status != StatusMissingSymbol) {
			return verdict{}, false
		}
		v := verdict{
			rule: RuleMissingReference, severity: MissingReferenceSeverity(d), title: missingReferenceTitle, summary: missingReferenceSummary,
			fix: missingReferenceFix, target: shown,
		}
		if l.Kind == KindPathMention && tree.onDisk(shown) {
			// The file is on the disk (kept out of git): it is not deleted.
			return verdict{}, false
		}
		if Narrated(l) {
			// The sentence itself says the thing is gone: it records history and is right because it is gone.
			return verdict{}, false
		}
		var ok bool
		if v.deleted, ok = Gone(l, tree); !ok {
			// History has no deletion of it: the name never existed in the repository (a file the product writes at
			// runtime, a plan, a typo) and is not a reference to something that is gone.
			return verdict{}, false
		}
		v.renamedTo = firstNonEmpty(l.RenamedTo, v.deleted.RenamedTo)
		if l.Kind == KindPathMention && v.renamedTo == "" {
			// A deleted file has a replacement only on evidence: git recorded a rename (above), or a file of exactly
			// the same name now lives in another folder. A merely similar name ("run-log.md", "run-brief.md") is a
			// spelling hint for a link that never worked, not what replaced a file someone deleted.
			v.candidate = tree.SameNameElsewhere(shown)
		}
		return v, true
	case "url_mention", "command_mention":
		return verdict{}, false
	}
	switch l.Status {
	case StatusMissingFile:
		if tree.onDisk(firstNonEmpty(l.TargetFile, strings.TrimSuffix(l.Written, "/"))) {
			// The file exists on the disk although git does not track it: the link is not broken.
			return verdict{}, false
		}
		if l.RenamedTo != "" {
			return verdict{
				rule: RuleLinkToRenamed, severity: engine.Medium, title: linkToRenamedTitle, summary: linkToRenamedSummary, fix: linkToRenamedFix,
				target: shown, suggestion: l.RenamedTo,
			}, true
		}
		return verdict{
			rule: RuleBrokenLink, severity: engine.Medium, title: brokenLinkTitle, summary: brokenLinkSummary, fix: brokenLinkFix, target: shown,
			suggestion: tree.SuggestPath(firstNonEmpty(l.TargetFile, strings.TrimSuffix(l.Written, "/"))),
		}, true
	case StatusMissingAnchor:
		target := firstNonEmpty(l.TargetFile, d.Path)
		return verdict{
			rule: RuleBrokenAnchor, severity: engine.Low, title: brokenAnchorTitle, summary: brokenAnchorSummary, fix: brokenAnchorFix,
			target: target + "#" + l.Anchor, suggestion: anchorSuggestion(tree, target, l.Anchor),
		}, true
	case StatusCaseMismatch:
		if l.TargetFile == "" {
			return verdict{}, false
		}
		return verdict{
			rule: RuleCaseMismatch, severity: engine.Medium, title: caseMismatchTitle, summary: caseMismatchSummary, fix: caseMismatchFix,
			target: firstNonEmpty(l.Written, l.Raw), suggestion: l.TargetFile,
		}, true
	}
	return verdict{}, false
}

// Deleted reports whether history shows that the target of an unresolved path or symbol mention (or of a link whose
// file is missing) was deleted or renamed away. False means: not in the repository, and as far as the index knows it
// never was. A path is looked up as shown (the resolved target, else as written), a symbol mention by the names the
// link resolver reads it under. A nil tree knows no history.
func Deleted(l *Link, t *Tree) (Deletion, bool) {
	if t == nil {
		return Deletion{}, false
	}
	if l.Kind == KindSymbolMention {
		return deletedSymbol(l, t)
	}
	shown := firstNonEmpty(l.TargetFile, l.Written, l.Raw)
	if t.onDisk(shown) {
		// The file is in the working copy although git no longer tracks it (removed from git and kept, or ignored):
		// history's "deleted" is true of git's list only, and nobody following the mention here hits a dead end.
		return Deletion{}, false
	}
	return t.DeletedPath(shown)
}

// Gone is Deleted for a mention that is a claim that something exists (definiteMention): the test every engine
// uses before it calls a mention broken (decision D2 of the greenfield report: a mention of something that never
// existed is "not built yet", not broken).
func Gone(l *Link, t *Tree) (Deletion, bool) {
	if !definiteMention(l) {
		return Deletion{}, false
	}
	return Deleted(l, t)
}

// narratedRe matches a sentence that says something was removed, renamed or moved away: the words of documents that
// narrate change (handovers, migration notes, changelogs, briefs with "delete X" instructions that were carried out).
// Words that only call a thing outdated ("old", "deprecated", "the new job replaces it") are not in it: they do not
// say the file is gone, so a reader may still go looking for it.
var narratedRe = regexp.MustCompile(`(?i)\b(?:delet(?:e|es|ed|ing|ion)|remov(?:e|es|ed|ing|al)|retired|gone|dropped|` +
	`no longer|used to|formerly|renamed|moved|replaced (?:by|with)|merged into|folded into|got rid of|archived)\b`)

// Narrated reports whether the sentence a mention is written in says its target is gone ("delete `x/y.md`", "`x/y/`
// (since removed)", "`a/`, `b/` and the scripts are gone", "`old.py` was renamed to …"). Such a sentence is not a
// pointer a reader follows into a dead end: it is a record of the change, correct because the thing is gone, and
// "update or remove the mention" would delete history. The target's own words are ignored ("removed/", "old-moves.md"
// say nothing about the sentence). False when the adapter gave no sentence.
func Narrated(l *Link) bool {
	s := l.Sentence
	if s == "" {
		return false
	}
	for _, t := range []string{l.TargetFile, l.Written, strings.Trim(l.Raw, "`")} {
		if t = strings.Trim(t, "/"); t != "" {
			s = strings.ReplaceAll(s, t, " ")
		}
	}
	return narratedRe.MatchString(s)
}

// diagramPrefix starts the raw text of a symbol mention that is a node of a diagram (a mermaid box).
const diagramPrefix = "diagram:"

// definiteMention reports whether a path or symbol mention is a claim that something exists, so that its absence is
// a finding (m4-32): a bare file name ("run.log", "trim_legacy.cpp") is prose about a runtime output or a place that
// cannot be told from a directory-relative path, and the node of a diagram is a concept, not a code symbol; neither
// raises missing_reference, only a path with a directory or a code symbol does.
func definiteMention(l *Link) bool {
	if l.Kind == KindSymbolMention {
		return !strings.HasPrefix(l.Raw, diagramPrefix)
	}
	return strings.Contains(strings.Trim(firstNonEmpty(l.TargetFile, l.Written, l.Raw), "/"), "/")
}

// deletedSymbol looks a symbol mention up in the history of deleted symbols the way the link resolver reads its
// name: the written name without backticks and call parentheses, then (for "Type.method") the part after the last
// joint.
func deletedSymbol(l *Link, tree *Tree) (Deletion, bool) {
	for _, name := range symbolNames(l) {
		if d, ok := tree.DeletedSymbol(name); ok {
			return d, true
		}
	}
	return Deletion{}, false
}

// symbolNames are the names deletedSymbol looks l up by, in order.
func symbolNames(l *Link) []string {
	name := strings.Trim(strings.TrimSpace(firstNonEmpty(l.Written, l.Raw)), "`")
	if i := strings.IndexByte(name, '('); i >= 0 {
		name = name[:i]
	}
	names := []string{name}
	if i := strings.LastIndexAny(name, ".:#"); i >= 0 && i < len(name)-1 {
		names = append(names, name[i+1:])
	}
	return names
}

// WantedSymbols returns the names under which Findings looks l up in Tree.DeletedSymbols (the written name without
// backticks and call parentheses, then the part after the last joint of "Type.method"), or nil when l cannot raise
// missing_reference as a symbol (not a definite mention of a missing symbol). The adapter searches history for
// these names only.
func WantedSymbols(l *Link) []string {
	if l.Kind != KindSymbolMention || l.Status != StatusMissingSymbol || !definiteMention(l) {
		return nil
	}
	return symbolNames(l)
}

func anchorSuggestion(tree *Tree, target, anchor string) string {
	if a := tree.SuggestAnchor(target, anchor); a != "" {
		return target + "#" + a
	}
	return ""
}

// evidenceDetail is the evidence.detail of a link: the byte range in the original file and what was written.
func evidenceDetail(l *Link, v *verdict) (jsontext.Value, error) {
	b, err := json.Marshal(struct {
		Ordinal   int    `json:"ordinal"`
		Kind      string `json:"kind"`
		Raw       string `json:"raw"`
		Target    string `json:"target"`
		Status    string `json:"status"`
		StartByte int    `json:"start_byte"`
		EndByte   int    `json:"end_byte"`
	}{l.Ordinal, l.Kind, l.Raw, v.target, l.Status, l.StartByte, l.EndByte})
	return b, err
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// truncate shortens s to at most n characters, marking the cut with an ellipsis.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
