package integrity_test

import (
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/integrity"
)

func tree() *integrity.Tree {
	return &integrity.Tree{
		Files: []string{
			"docs/can-gateway.md", "docs/flashing.md", "docs/dashboard.md", "docs/hardware-support.md",
			"docs/operator-guide.md", "README.md", "src/trim/engine.go",
		},
		Anchors: map[string][]string{"docs/can-gateway.md": {"overview", "sampling-rate", "retries"}},
		// History: what the default branch's first-parent history deleted. Names not listed here never existed.
		DeletedPaths: map[string]integrity.Deletion{
			"docs/flashin.md": gone("a1b2c3d4e5f6", 3),
			"src/gone/x.go":   gone("0123456789ab", 4),
			"src/a.go":        gone("fedcba987654", 5),
			"scripts/flash.sh": {
				Commit: "5ca1ab1e0000", At: 2, Date: "2026-03-06", RenamedTo: "scripts/flash-v2.sh",
			},
		},
		DeletedSymbols: map[string]integrity.Deletion{
			"parse_packet_v1": gone("deadbeef0000", 7), "Engine.Trim": gone("cafe00000000", 8),
		},
	}
}

func gone(commit string, day int) integrity.Deletion {
	return integrity.Deletion{Commit: commit, At: int64(day), Date: fmt.Sprintf("2026-03-%02d", day)}
}

func doc(intent string, links ...integrity.Link) integrity.Doc {
	return integrity.Doc{ID: "uid-1", Path: "docs/flashing.md", ContentOID: "c0de", Intent: intent, Links: links}
}

func one(t *testing.T, d *integrity.Doc) engine.Candidate {
	t.Helper()
	got, err := integrity.Findings([]integrity.Doc{*d}, tree())
	if err != nil {
		t.Fatalf("Findings: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d candidates, want 1: %+v", len(got), got)
	}
	return got[0]
}

func TestMappings(t *testing.T) {
	tests := []struct {
		name     string
		intent   string
		label    string
		link     integrity.Link
		rule     engine.RuleID
		severity engine.Severity
		suggest  string
		inFix    []string
	}{
		{
			name: "broken link with a typo suggests the closest file", rule: integrity.RuleBrokenLink, severity: engine.Medium,
			link: integrity.Link{
				Ordinal: 3, Kind: "inline", Raw: "[gw](can-gatewy.md)", Written: "can-gatewy.md", Status: "missing_file",
				TargetFile: "docs/can-gatewy.md", Line: 11, StartByte: 100, EndByte: 119,
			},
			suggest: "docs/can-gateway.md", inFix: []string{"docs/flashing.md:11", "bytes 100-119", "`docs/can-gateway.md`"},
		},
		{
			name: "broken link to a file named unlike any other has no suggestion", rule: integrity.RuleBrokenLink, severity: engine.Medium,
			link: integrity.Link{
				Kind: "reference", Raw: "[x][1]", Status: "missing_file", TargetFile: "docs/zzzzzzzzzzzzzz.md", Line: 4,
			},
			inFix: []string{"No close match exists"},
		},
		{
			name: "far name in the same directory is not suggested", rule: integrity.RuleBrokenLink, severity: engine.Medium,
			link: integrity.Link{Kind: "inline", Raw: "[x](a.md)", Status: "missing_file", TargetFile: "docs/a.md", Line: 4},
		},
		{
			name: "name in another directory is not suggested", rule: integrity.RuleBrokenLink, severity: engine.Medium,
			link: integrity.Link{Kind: "inline", Raw: "[x](other/can-gateway.md)", Status: "missing_file", TargetFile: "other/can-gateway.md", Line: 4},
		},
		{
			name: "hardware matrix is near hardware support", rule: integrity.RuleBrokenLink, severity: engine.Medium,
			link: integrity.Link{
				Kind: "html", Raw: `<a href="hardware-matrix.md">`, Status: "missing_file", TargetFile: "docs/hardware-matrix.md", Line: 9,
			},
			suggest: "docs/hardware-support.md",
		},
		{
			name: "wikilink missing suggests the closest stem", rule: integrity.RuleBrokenLink, severity: engine.Medium,
			link:    integrity.Link{Kind: "wikilink", Raw: "[[dashbord]]", Written: "dashbord", Status: "missing_file", Line: 2},
			suggest: "docs/dashboard.md",
		},
		{
			name: "missing anchor suggests the closest heading", rule: integrity.RuleBrokenAnchor, severity: engine.Low,
			link: integrity.Link{
				Kind: "inline", Raw: "[r](can-gateway.md#sampling-rte)", Anchor: "sampling-rte", Status: "missing_anchor",
				TargetFile: "docs/can-gateway.md", Line: 9,
			},
			suggest: "docs/can-gateway.md#sampling-rate",
		},
		{
			name: "missing anchor with nothing close has no suggestion", rule: integrity.RuleBrokenAnchor, severity: engine.Low,
			link: integrity.Link{
				Kind: "inline", Raw: "[r](can-gateway.md#zzzzzzzzzzzzzzzz)", Anchor: "zzzzzzzzzzzzzzzz", Status: "missing_anchor",
				TargetFile: "docs/can-gateway.md", Line: 9,
			},
		},
		{
			name: "case mismatch names the exact-case path", rule: integrity.RuleCaseMismatch, severity: engine.Medium,
			link: integrity.Link{
				Kind: "inline", Raw: "[d](Dashboard.md)", Written: "Dashboard.md", Status: "case_mismatch",
				TargetFile: "docs/dashboard.md", Line: 9,
			},
			suggest: "docs/dashboard.md", inFix: []string{"`docs/dashboard.md`"},
		},
		{
			name: "missing file with a rename is the exact fix", rule: integrity.RuleLinkToRenamed, severity: engine.Medium,
			link: integrity.Link{
				Kind: "inline", Raw: "[o](old.md)", Status: "missing_file", TargetFile: "docs/old.md", RenamedTo: "docs/new.md", Line: 5,
			},
			suggest: "docs/new.md", inFix: []string{"It now lives at `docs/new.md`"},
		},
		{
			name: "path mention missing in a plain doc is medium", rule: integrity.RuleMissingReference, severity: engine.Medium,
			link: integrity.Link{
				Kind: "path_mention", Raw: "`docs/flashin.md`", Written: "docs/flashin.md", Status: "missing_file",
				TargetFile: "docs/flashin.md", Line: 7,
			},
			// docs/flashing.md is a similar name, not evidence of what replaced the deleted file: none is claimed.
			inFix: []string{"No replacement was found.", "deleted in a1b2c3d (2026-03-03)"},
		},
		{
			name: "path mention missing in an architecture doc is high", rule: integrity.RuleMissingReference, severity: engine.High,
			intent: "architecture",
			link: integrity.Link{
				Kind: "path_mention", Raw: "`src/gone/x.go`", Status: "missing_file", TargetFile: "src/gone/x.go", Line: 7,
			},
			inFix: []string{"No replacement was found.", "deleted in 0123456 (2026-03-04)"},
		},
		{
			name: "symbol mention missing in a source of truth is high", rule: integrity.RuleMissingReference, severity: engine.High,
			label: "source_of_truth",
			link:  integrity.Link{Kind: "symbol_mention", Raw: "`Engine.Trim`", Status: "missing_symbol", Line: 3},
		},
		{
			name: "mention with a rename says where it lives", rule: integrity.RuleMissingReference, severity: engine.Medium,
			link: integrity.Link{
				Kind: "path_mention", Raw: "`src/a.go`", Status: "missing_file", TargetFile: "src/a.go", RenamedTo: "src/b.go", Line: 7,
			},
			suggest: "src/b.go", inFix: []string{"It now lives at `src/b.go`."},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := doc(tc.intent, tc.link)
			d.AuthorityLabel = tc.label
			c := one(t, &d)
			if c.Rule != tc.rule || c.Severity != tc.severity {
				t.Errorf("rule %s severity %s, want %s %s", c.Rule, c.Severity, tc.rule, tc.severity)
			}
			if c.Explanation.Suggestion != tc.suggest {
				t.Errorf("suggestion %q, want %q", c.Explanation.Suggestion, tc.suggest)
			}
			for _, s := range tc.inFix {
				if !strings.Contains(c.FixPrompt, s) {
					t.Errorf("fix prompt %q lacks %q", c.FixPrompt, s)
				}
			}
			if c.Basis != engine.Observed || c.SubjectKey != "uid-1" || len(c.Evidence) != 1 {
				t.Errorf("basis %s subject key %q evidence %d", c.Basis, c.SubjectKey, len(c.Evidence))
			}
			want := "c0de:" + itoa(tc.link.Ordinal)
			if tc.rule == integrity.RuleMissingReference {
				want = firstNonEmpty(tc.link.TargetFile, tc.link.Raw) // one finding per document and target
			}
			if c.EvidenceKey != want {
				t.Errorf("evidence key %q, want %q", c.EvidenceKey, want)
			}
			ev := c.Evidence[0]
			if ev.Path != "docs/flashing.md" || ev.StartLine != tc.link.Line || ev.ContentOID != "c0de" || ev.Excerpt != tc.link.Raw {
				t.Errorf("evidence %+v", ev)
			}
			if !strings.Contains(string(ev.Detail), `"start_byte":`+itoa(tc.link.StartByte)) {
				t.Errorf("detail %s lacks the byte range", ev.Detail)
			}
			rules, err := engine.NewRuleSet(integrity.Rules())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := engine.NewFinding(&c, rules); err != nil {
				t.Errorf("NewFinding: %v", err)
			}
		})
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestNothingToReport(t *testing.T) {
	for _, status := range []string{"ok", "ok_not_checked_out", "ambiguous", "outside_repo", "ignored_target", "external_unchecked", "external_ok", "external_broken", "missing_command"} {
		got, err := integrity.Findings([]integrity.Doc{doc("guide", integrity.Link{Kind: "inline", Raw: "[x](y)", Status: status, Line: 1})}, tree())
		if err != nil || len(got) != 0 {
			t.Errorf("status %s: got %v, %v", status, got, err)
		}
	}
	for _, kind := range []string{"url_mention", "command_mention"} {
		got, _ := integrity.Findings([]integrity.Doc{doc("guide", integrity.Link{Kind: kind, Raw: "x", Status: "missing_file", Line: 1})}, tree())
		if len(got) != 0 {
			t.Errorf("kind %s: got %v", kind, got)
		}
	}
	// A path mention is a reference, never a link, and a symbol mention only reports a missing symbol.
	got, _ := integrity.Findings([]integrity.Doc{doc("guide",
		integrity.Link{Kind: "path_mention", Raw: "x", Status: "missing_anchor", Line: 1},
		integrity.Link{Kind: "symbol_mention", Raw: "x", Status: "missing_file", Line: 1},
		integrity.Link{Kind: "inline", Raw: "x", Status: "missing_symbol", Line: 1},
	)}, tree())
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestAgentInstructionsAreSkipped(t *testing.T) {
	d := doc("agent_instructions",
		integrity.Link{Kind: "inline", Raw: "[x](y.md)", Status: "missing_file", TargetFile: "y.md", Line: 1},
		integrity.Link{Kind: "path_mention", Raw: "`z`", Status: "missing_file", TargetFile: "z", Line: 2})
	got, err := integrity.Findings([]integrity.Doc{d}, tree())
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestMissingReferenceSeverity(t *testing.T) {
	tests := []struct {
		intent, label string
		want          engine.Severity
	}{
		{"architecture", "", engine.High},
		{"specification", "", engine.High},
		{"api_reference", "", engine.High},
		{"agent_instructions", "", engine.High},
		{"guide", "source_of_truth", engine.High},
		{"guide", "current", engine.Medium},
		{"plan", "", engine.Medium},
		{"", "", engine.Medium},
	}
	for _, tc := range tests {
		if got := integrity.MissingReferenceSeverity(&integrity.Doc{Intent: tc.intent, AuthorityLabel: tc.label}); got != tc.want {
			t.Errorf("intent %q label %q: %s, want %s", tc.intent, tc.label, got, tc.want)
		}
	}
}

func TestFingerprintStableAcrossUnrelatedEdits(t *testing.T) {
	l := integrity.Link{Ordinal: 2, Kind: "inline", Raw: "[x](y.md)", Status: "missing_file", TargetFile: "docs/y.md", Line: 5, StartByte: 10, EndByte: 19}
	da := doc("guide", l)
	a := one(t, &da)
	l.Line, l.StartByte, l.EndByte = 40, 400, 409 // the text above grew: same content oid, same ordinal
	db := doc("guide", l)
	b := one(t, &db)
	fa := engine.Fingerprint(a.Rule, a.SubjectKey, a.EvidenceKey)
	fb := engine.Fingerprint(b.Rule, b.SubjectKey, b.EvidenceKey)
	if fa != fb {
		t.Errorf("fingerprint moved with the line: %s vs %s", fa, fb)
	}
}

func TestDeterministicAndOrdered(t *testing.T) {
	d := doc("guide",
		integrity.Link{Ordinal: 0, Kind: "inline", Raw: "[a](a1.md)", Status: "missing_file", TargetFile: "docs/a1.md", Line: 1},
		integrity.Link{Ordinal: 1, Kind: "inline", Raw: "[b](b1.md)", Status: "missing_file", TargetFile: "docs/b1.md", Line: 2})
	x, _ := integrity.Findings([]integrity.Doc{d}, nil)
	y, _ := integrity.Findings([]integrity.Doc{d}, nil)
	if len(x) != 2 || x[0].Evidence[0].StartLine != 1 || x[1].Evidence[0].StartLine != 2 || x[0].Title != y[0].Title {
		t.Errorf("x = %+v", x)
	}
}

func TestRulesCatalogue(t *testing.T) {
	if err := engine.ValidateRules(integrity.Rules()); err != nil {
		t.Fatal(err)
	}
	want := map[string]engine.Severity{
		"integrity.broken_link@1": engine.Medium, "integrity.broken_anchor@1": engine.Low,
		"integrity.case_mismatch@1": engine.Medium, "integrity.link_to_renamed@1": engine.Medium,
		"integrity.missing_reference@1": engine.Medium,
	}
	for _, r := range integrity.Rules() {
		if want[r.ID.String()] != r.DefaultSeverity || r.Basis != engine.Observed || r.Category != engine.CategoryIntegrity {
			t.Errorf("rule %+v", r)
		}
		delete(want, r.ID.String())
		if err := engine.CheckTemplate(r.TitleTemplate); err != nil {
			t.Errorf("%s title: %v", r.ID, err)
		}
		if err := engine.CheckTemplate(r.FixPromptTemplate); err != nil {
			t.Errorf("%s fix: %v", r.ID, err)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing rules %v", want)
	}
}

// A bare file name and the node of a diagram are not claims that something exists (m4-32); a path with a directory
// and a code symbol are.
func TestMissingReferenceNeedsADefiniteMention(t *testing.T) {
	for _, l := range []integrity.Link{
		{Kind: "path_mention", Raw: "`run.log`", Written: "run.log", Status: "missing_file", TargetFile: "run.log", Line: 3},
		{Kind: "symbol_mention", Raw: "diagram:Gateway", Status: "missing_symbol", Line: 4},
	} {
		got, err := integrity.Findings([]integrity.Doc{doc("guide", l)}, tree())
		if err != nil || len(got) != 0 {
			t.Errorf("%s: got %v, %v", l.Raw, got, err)
		}
	}
	for _, l := range []integrity.Link{
		{Kind: "path_mention", Raw: "`src/gone/`", Written: "src/gone/", Status: "missing_file", TargetFile: "src/gone", Line: 3}, // a deleted directory
		{Kind: "path_mention", Raw: "`src/gone/x.go`", Written: "src/gone/x.go", Status: "missing_file", TargetFile: "src/gone/x.go", Line: 3},
		{Kind: "symbol_mention", Raw: "`parse_packet_v1()`", Status: "missing_symbol", Line: 4},
	} {
		d := doc("guide", l)
		if c := one(t, &d); c.Rule != integrity.RuleMissingReference {
			t.Errorf("%s: rule %s", l.Raw, c.Rule)
		}
	}
}

func findings(t *testing.T, d *integrity.Doc) []engine.Candidate {
	t.Helper()
	got, err := integrity.Findings([]integrity.Doc{*d}, tree())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func mention(ord, line int, target string) integrity.Link {
	return integrity.Link{
		Ordinal: ord, Kind: "path_mention", Raw: "`" + target + "`", Written: target, Status: "missing_file",
		TargetFile: target, Line: line, StartByte: line * 10, EndByte: line*10 + len(target),
	}
}

// The bug (lead-82): a name that never existed in the repository (a file the product writes at runtime, described by
// its spec) is not a reference to something deleted.
func TestNeverExistedGivesNoMissingReference(t *testing.T) {
	d := doc("specification",
		mention(0, 4, "workbench/bridge.jsonl"), mention(1, 9, "workbench/bridge.jsonl"),
		integrity.Link{Ordinal: 2, Kind: "symbol_mention", Raw: "`never_was()`", Status: "missing_symbol", Line: 12})
	if got := findings(t, &d); len(got) != 0 {
		t.Errorf("got %d findings for names history never saw: %+v", len(got), got)
	}
	// With no history at all (an index that has not walked it) nothing is claimed either.
	got, err := integrity.Findings([]integrity.Doc{doc("specification", mention(0, 4, "src/gone/x.go"))}, &integrity.Tree{})
	if err != nil || len(got) != 0 {
		t.Errorf("no history: got %v, %v", got, err)
	}
}

func TestDeletedFileNamesTheDeletingCommit(t *testing.T) {
	d := doc("architecture", mention(0, 7, "src/gone/x.go"))
	got := findings(t, &d)
	if len(got) != 1 {
		t.Fatalf("got %d findings, want 1", len(got))
	}
	c := got[0]
	if c.Rule != integrity.RuleMissingReference || c.Severity != engine.High {
		t.Errorf("rule %s severity %s", c.Rule, c.Severity)
	}
	if want := "references `src/gone/x.go`, which was deleted in 0123456 (2026-03-04)."; !strings.Contains(c.FixPrompt, want) {
		t.Errorf("fix prompt %q lacks %q", c.FixPrompt, want)
	}
}

// The card reads as plain English (design/copy/finding-cards.md): the title says what is wrong, subject first; the
// summary says where and why, then the done line; the two differ.
func TestMissingReferenceCardCopy(t *testing.T) {
	d := doc("guide", mention(0, 7, "src/gone/x.go"))
	c := findings(t, &d)[0]
	if !strings.HasSuffix(c.Title, " mentions a file that was deleted: src/gone/x.go") || strings.Contains(c.Title, "/mentions") {
		t.Errorf("title %q", c.Title)
	}
	for _, want := range []string{"Line 7 mentions `src/gone/x.go`, which was removed from git on 2026-03-04 (commit 0123456).", "a person or an AI agent", "\nUpdate or remove the mention. This card closes by itself."} {
		if !strings.Contains(c.Explanation.Summary, want) {
			t.Errorf("summary %q lacks %q", c.Explanation.Summary, want)
		}
	}
	if c.Explanation.Summary == c.Title || strings.HasPrefix(c.Explanation.Summary, c.Title) {
		t.Errorf("the summary repeats the title: %q", c.Explanation.Summary)
	}
	sym := doc("guide", integrity.Link{Ordinal: 0, Kind: "symbol_mention", Raw: "`parse_packet_v1()`", Status: "missing_symbol", Line: 8})
	if got := findings(t, &sym)[0].Title; !strings.Contains(got, "mentions a code name that was deleted: ") {
		t.Errorf("symbol title %q", got)
	}
}

func TestDeletedSymbolNamesTheDeletingCommit(t *testing.T) {
	d := doc("guide", integrity.Link{Ordinal: 0, Kind: "symbol_mention", Raw: "`parse_packet_v1()`", Status: "missing_symbol", Line: 8})
	got := findings(t, &d)
	if len(got) != 1 || !strings.Contains(got[0].FixPrompt, "which was deleted in deadbee (2026-03-07).") {
		t.Fatalf("got %+v", got)
	}
}

// A file the history moved away says where it went, from the link's lineage or from the deleting commit.
func TestRenamedFileSaysWhereItWent(t *testing.T) {
	l := mention(0, 3, "scripts/flash.sh")
	got := findings(t, new(doc("guide", l)))
	if len(got) != 1 {
		t.Fatalf("got %d findings", len(got))
	}
	for _, s := range []string{"deleted in 5ca1ab1 (2026-03-06).", "It now lives at `scripts/flash-v2.sh`."} {
		if !strings.Contains(got[0].FixPrompt, s) {
			t.Errorf("fix prompt %q lacks %q", got[0].FixPrompt, s)
		}
	}
	if got[0].Explanation.Suggestion != "scripts/flash-v2.sh" || strings.Contains(got[0].FixPrompt, "No replacement") {
		t.Errorf("suggestion %q, fix %q", got[0].Explanation.Suggestion, got[0].FixPrompt)
	}
	// The lineage of the link wins over the commit's rename.
	l.RenamedTo = "tools/flash.sh"
	if got := findings(t, new(doc("guide", l))); got[0].Explanation.Suggestion != "tools/flash.sh" {
		t.Errorf("suggestion %q, want the link's lineage", got[0].Explanation.Suggestion)
	}
}

// One finding per document and target: three mentions are one finding with three evidence lines, the first mention
// is its line, and the fingerprint does not depend on how many mentions or where they are.
func TestMentionsOfOneTargetMakeOneFinding(t *testing.T) {
	d := doc("specification",
		mention(0, 5, "src/gone/x.go"), mention(1, 20, "src/a.go"), mention(2, 31, "src/gone/x.go"), mention(3, 44, "src/gone/x.go"))
	got := findings(t, &d)
	if len(got) != 2 {
		t.Fatalf("got %d findings, want 2 (one per target): %+v", len(got), got)
	}
	x, a := got[0], got[1]
	if x.Subject.Line != 5 || len(x.Evidence) != 3 || a.Subject.Line != 20 || len(a.Evidence) != 1 {
		t.Fatalf("x line %d evidence %d, a line %d evidence %d", x.Subject.Line, len(x.Evidence), a.Subject.Line, len(a.Evidence))
	}
	for i, line := range []int{5, 31, 44} {
		if x.Evidence[i].StartLine != line || x.Evidence[i].EndLine != line {
			t.Errorf("evidence %d at %d-%d, want line %d", i, x.Evidence[i].StartLine, x.Evidence[i].EndLine, line)
		}
	}
	if !strings.Contains(x.FixPrompt, "It is also mentioned on lines 31, 44.") || !strings.Contains(x.FixPrompt, "docs/flashing.md:5 ") {
		t.Errorf("fix prompt %q", x.FixPrompt)
	}
	if strings.Contains(a.FixPrompt, "also mentioned") {
		t.Errorf("single mention says it is mentioned again: %q", a.FixPrompt)
	}
	if x.EvidenceKey == a.EvidenceKey {
		t.Errorf("both targets share the evidence key %q", x.EvidenceKey)
	}
	// The same target mentioned once, moved and in a document edited since (new content oid): the same fingerprint.
	d2 := doc("specification", mention(0, 90, "src/gone/x.go"))
	d2.ContentOID = "beef"
	y := findings(t, &d2)[0]
	if engine.Fingerprint(x.Rule, x.SubjectKey, x.EvidenceKey) != engine.Fingerprint(y.Rule, y.SubjectKey, y.EvidenceKey) {
		t.Errorf("fingerprint moved with the mentions or the content: %q vs %q", x.EvidenceKey, y.EvidenceKey)
	}
	rules, err := engine.NewRuleSet(integrity.Rules())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.NewFinding(&x, rules); err != nil {
		t.Errorf("NewFinding with three evidence: %v", err)
	}
}

// Two documents mentioning the same deleted target are two findings (the group is per document).
func TestSameTargetInTwoDocumentsIsTwoFindings(t *testing.T) {
	a := doc("guide", mention(0, 1, "src/gone/x.go"))
	b := doc("guide", mention(0, 1, "src/gone/x.go"))
	b.ID, b.Path = "uid-2", "docs/other.md"
	got, err := integrity.Findings([]integrity.Doc{a, b}, tree())
	if err != nil || len(got) != 2 || got[0].SubjectKey == got[1].SubjectKey {
		t.Fatalf("got %v, %v", got, err)
	}
}

// Deleted is history's answer for any unresolved path or symbol; Gone adds the definite-mention test every engine
// uses before it calls a mention broken (greenfield report, D2).
func TestDeletedAndGone(t *testing.T) {
	tr := tree()
	cases := []struct {
		name          string
		l             integrity.Link
		deleted, gone bool
		commit        string
	}{
		{"deleted path with a folder", mention(0, 1, "src/gone/x.go"), true, true, "0123456789ab"},
		{"folder of a deleted file", mention(0, 1, "src/gone/"), true, true, "0123456789ab"},
		{"planned path never existed", mention(0, 1, "core/units.py"), false, false, ""},
		{"deleted bare file name", integrity.Link{Kind: "path_mention", Written: "flashin.md", Status: "missing_file"}, false, false, ""},
		{"deleted bare name at the root", mention(0, 1, "docs/flashin.md"), true, true, "a1b2c3d4e5f6"},
		{"deleted symbol", integrity.Link{Kind: "symbol_mention", Raw: "`parse_packet_v1()`", Status: "missing_symbol"}, true, true, "deadbeef0000"},
		{"method of a deleted type", integrity.Link{Kind: "symbol_mention", Raw: "`Engine.Trim`", Status: "missing_symbol"}, true, true, "cafe00000000"},
		{"symbol never existed", integrity.Link{Kind: "symbol_mention", Raw: "`convert(value, unit)`", Status: "missing_symbol"}, false, false, ""},
		{"diagram node is a concept", integrity.Link{Kind: "symbol_mention", Raw: "diagram:parse_packet_v1", Written: "parse_packet_v1", Status: "missing_symbol"}, true, false, "deadbeef0000"},
		{"markdown link to a deleted file", integrity.Link{Kind: "inline", Written: "../src/gone/x.go", TargetFile: "src/gone/x.go", Status: "missing_file"}, true, true, "0123456789ab"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, ok := integrity.Deleted(&c.l, tr)
			if ok != c.deleted || (ok && d.Commit != c.commit) {
				t.Errorf("Deleted = %+v, %v; want deleted %v by %s", d, ok, c.deleted, c.commit)
			}
			if _, ok := integrity.Gone(&c.l, tr); ok != c.gone {
				t.Errorf("Gone = %v, want %v", ok, c.gone)
			}
		})
	}
	// A bare file name that history deleted is Deleted (the instruction-file rule's question) but never Gone.
	bare := integrity.Link{Kind: "path_mention", Written: "PLAN.md", TargetFile: "PLAN.md", Status: "missing_file"}
	withPlan := &integrity.Tree{DeletedPaths: map[string]integrity.Deletion{"PLAN.md": gone("beef00000000", 1)}}
	if _, ok := integrity.Deleted(&bare, withPlan); !ok {
		t.Error("a deleted PLAN.md is not Deleted")
	}
	if _, ok := integrity.Gone(&bare, withPlan); ok {
		t.Error("a bare PLAN.md mention is Gone; want only a path with a folder")
	}
	if _, ok := integrity.Deleted(&bare, nil); ok {
		t.Error("a nil tree knows history")
	}
}

type fakeDisk map[string]integrity.DiskState

func (f fakeDisk) Lookup(p string) integrity.DiskState { return f[p] }

// A link to, or a mention of, a file that is on the disk but kept out of git raises nothing; one that is truly
// absent still says so and names the closest file.
func TestDiskFactsBeforeMissing(t *testing.T) {
	tr := tree()
	tr.DeletedPaths["docs/plans/marathon-log.md"] = gone("61dfdd1aaaaa", 6)
	tr.Disk = fakeDisk{"docs/plans/marathon-log.md": "ignored", "docs/notes.md": "untracked"}
	link := func(kind, target string) integrity.Link {
		return integrity.Link{Kind: kind, Raw: target, Written: target, TargetFile: target, Line: 3, Status: "missing_file"}
	}
	d := doc("", link("path_mention", "docs/plans/marathon-log.md"), link("markdown_link", "docs/notes.md"), link("markdown_link", "docs/flashin.md"))
	got, err := integrity.Findings([]integrity.Doc{d}, tr)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d findings, want only the truly missing link: %+v", len(got), got)
	}
	if got[0].Rule != integrity.RuleBrokenLink || got[0].Explanation.Suggestion != "docs/flashing.md" {
		t.Fatalf("want broken_link naming docs/flashing.md, got %v %q", got[0].Rule, got[0].Explanation.Suggestion)
	}
}
