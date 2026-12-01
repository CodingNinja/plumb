package adr_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/adapters/adr"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/markdown"
)

// one extracts path and returns its single decision, failing when there is
// not exactly one.
func one(t *testing.T, path string, src []byte) contract.DecisionRecord {
	t.Helper()
	out := extract(t, path, src)
	if len(out.Decisions) != 1 {
		t.Fatalf("%s: %d decisions, want 1", path, len(out.Decisions))
	}
	return out.Decisions[0]
}

func TestRootDecisionsMatch(t *testing.T) {
	adrHead := []byte("# ADR-0001: Title\n\nStatus: Accepted\n")
	cases := []struct {
		path  string
		sniff []byte
		score int
		ok    bool
	}{
		{"decisions/ui-02-mark-legend.md", nil, adr.RootScore, true},
		{"decisions/README.md", nil, adr.RootScore, true},
		{"Decisions/lead-56-plain-folders.markdown", nil, adr.RootScore, true},
		{"decisions/0001-x.md", adrHead, adr.NameScore, true},
		{"decisions/verify/V1.md", nil, 0, false},
		{"packages/api/decisions/x.md", nil, 0, false},
		{"decisions/b2-10-stale-snapshots.txt", nil, 0, false},
		{"notes/decisions.md", nil, 0, false},
	}
	for _, c := range cases {
		score, ok := (adr.Adapter{}).Match(repoPath(t, c.path), c.sniff)
		if score != c.score || ok != c.ok {
			t.Errorf("Match(%s) = %d, %v; want %d, %v", c.path, score, ok, c.score, c.ok)
		}
	}
	if adr.RootScore >= adr.NameScore || adr.RootScore >= adr.DirScore || adr.RootScore <= markdown.MatchScore {
		t.Errorf("root score %d must sit below the ADR scores and above markdown %d", adr.RootScore, markdown.MatchScore)
	}
}

// TestRootDecisionsRealFiles reads copies of three of this repository's own
// decisions/ files: an H1 led by the task id with Context / Decision / Why
// sections, the swairm kit's "id · date · milestone · title (PROPOSED)"
// heading with labelled paragraphs, and a "Status:" line without a Decision.
func TestRootDecisionsRealFiles(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "decisions", name)) //nolint:gosec // testdata
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	d := one(t, "decisions/ui-02-mark-legend.md", read("ui-02-mark-legend.md"))
	if d.Key != "decision:ui-02-mark-legend" || d.Title != `the "What the marks mean" key` ||
		d.Status != contract.DecisionUnknown || !d.DecidedAt.IsZero() || d.SourceKind != contract.DecisionFromADR ||
		d.Extractor != adr.RuleDecision || d.Basis != "observed" || d.SourceAnchor == "" {
		t.Errorf("ui-02: %+v", d)
	}
	if !strings.HasPrefix(d.Context, "The PO asked for an icon legend") ||
		!strings.HasPrefix(d.DecisionText, "- **One line in the page header**") ||
		strings.Contains(d.DecisionText, "## When it shows") || d.RationaleQuote == "" {
		t.Errorf("ui-02 sections: context %.60q decision %.60q why %.60q", d.Context, d.DecisionText, d.RationaleQuote)
	}

	d = one(t, "decisions/am1-go-core.md", read("am1-go-core.md"))
	if d.Key != "decision:am1-go-core" || d.Title != "Go core daemon, one WebSocket protocol, delegated identity" ||
		d.Status != contract.DecisionProposed || !d.DecidedAt.Equal(time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("am1: %+v", d)
	}
	if !strings.HasPrefix(d.Context, "The PO wants the core to run") || strings.Contains(d.Context, "Decision:") ||
		!strings.HasPrefix(d.DecisionText, "Proposed in design/amendments/AM1-go-core.md.") || strings.Contains(d.DecisionText, "Why:") ||
		!strings.HasPrefix(d.RationaleQuote, "Go cross-compiles") || strings.Contains(d.RationaleQuote, "Revisit if") {
		t.Errorf("am1 labelled paragraphs: context %.60q decision %.60q why %.60q", d.Context, d.DecisionText, d.RationaleQuote)
	}

	d = one(t, "decisions/m5-01-package-layout.md", read("m5-01-package-layout.md"))
	if d.Key != "decision:m5-01-package-layout" || d.Title != "package layout for M5" || d.Status != contract.DecisionAccepted ||
		d.DecisionText != "" || len(d.Options) != 0 {
		t.Errorf("m5-01: %+v", d)
	}
}

func TestUnnumberedDecisionFields(t *testing.T) {
	src := []byte(`---
status: accepted
date: 2026-01-02
---
# Use SQLite for the index

## Context

One writer, many readers, a file per repository.

## Decision

We use SQLite in WAL mode.

## Considered Options

- SQLite (chosen)
- PostgreSQL. Rejected: needs a server process.
`)
	d := one(t, "decisions/use-sqlite.md", src)
	if d.Key != "decision:use-sqlite" || d.Title != "Use SQLite for the index" || d.Status != contract.DecisionAccepted ||
		!d.DecidedAt.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) ||
		d.Context != "One writer, many readers, a file per repository." || d.DecisionText != "We use SQLite in WAL mode." {
		t.Errorf("fields: %+v", d)
	}
	if len(d.Options) != 2 || d.Options[0].Title != "SQLite" || d.Options[0].Outcome != contract.OptionChosen ||
		d.Options[1].Title != "PostgreSQL" || d.Options[1].Outcome != contract.OptionRejected {
		t.Errorf("options: %+v", d.Options)
	}

	// A Status: line under the title; a heading that says more than "Decisions".
	d = one(t, "decisions/qa-03-today.md", []byte("# qa-03 Today: the audit items\n\nStatus: Accepted\n\n## Decisions (by convention; PO may overrule)\n\nKeep the list.\n\n## Spec delta\n\nNone.\n"))
	if d.Status != contract.DecisionAccepted || d.DecisionText != "Keep the list." || d.Title != "qa-03 Today: the audit items" {
		t.Errorf("status line: %+v", d)
	}

	// A status-like word in brackets that is not a status stays in the title.
	d = one(t, "decisions/ag-03-hooks.md", []byte("# ag-03: hooks and receipts (MVP)\n\n## Decision\n\nShip it.\n"))
	if d.Title != "hooks and receipts (MVP)" || d.Status != contract.DecisionUnknown {
		t.Errorf("MVP title: %+v", d)
	}

	// A file filed directly in a decisions folder is a decision even when it
	// uses headings of its own; "templates" (plural) is not a template.
	// The title loses the id only when the file name starts with that id.
	titles := map[string]string{"decisions/sys-nav.md": "going into a system", "decisions/m4-03-templates.md": "sys-nav: going into a system"}
	for p, want := range titles {
		d = one(t, p, []byte("# sys-nav: going into a system\n\n## What it does\n\nOpens the system.\n"))
		if d.DecisionText != "" || d.Status != contract.DecisionUnknown || d.Title != want {
			t.Errorf("%s: %+v", p, d)
		}
	}
}

// TestDatePrefixKeys: the T1 bug, where 2026-11-27-x.md and 2026-11-28-y.md
// both became adr:2026. A leading date is a date, not a number.
func TestDatePrefixKeys(t *testing.T) {
	src := []byte("# X\n\nStatus: Accepted\n\n## Decision\n\nDo it.\n")
	keys := map[string]string{}
	for _, p := range []string{
		"docs/adr/2026-11-27-x.md", "docs/adr/2026-11-28-y.md", "decisions/2026-11-27-x.md", "notes/2026-11-29-z.md",
	} {
		if _, ok := (adr.Adapter{}).Match(repoPath(t, p), src); !ok {
			t.Errorf("%s not matched", p)
			continue
		}
		d := one(t, p, src)
		if prev, dup := keys[d.Key]; dup && filepath.Base(prev) != filepath.Base(p) {
			t.Errorf("%s and %s share key %s", prev, p, d.Key)
		}
		keys[d.Key] = p
		if strings.HasPrefix(d.Key, "adr:") {
			t.Errorf("%s: dated file keyed as a number: %s", p, d.Key)
		}
	}
	d := one(t, "docs/adr/2026-11-27-x.md", src)
	if d.Key != "decision:2026-11-27-x" || !d.DecidedAt.Equal(time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("dated: %+v", d)
	}
	// A date written in the file wins over the file name's.
	d = one(t, "docs/adr/2026-11-28-y.md", []byte("# Y\n\nDate: 2026-12-01\n\n## Decision\n\nDo it.\n"))
	if d.Key != "decision:2026-11-28-y" || !d.DecidedAt.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("dated with Date line: %+v", d)
	}
	// A dated file whose title carries an ADR number keeps the number.
	if d = one(t, "docs/adr/2026-11-27-x.md", []byte("# ADR-5: X\n\n## Decision\n\nDo it.\n")); d.Key != "adr:5" {
		t.Errorf("dated with ADR title: %s", d.Key)
	}
}

// TestKeyNumberedUnchanged: numbered ADRs keep adr:<number> exactly as before
// fp-20, including numbered files in a root decisions/ folder.
func TestKeyNumberedUnchanged(t *testing.T) {
	src := []byte("# Title\n\n## Decision\n\nDo it.\n")
	cases := map[string]string{
		"docs/adr/0001-x.md":              "adr:0001",
		"docs/adr/ADR-12-x.md":            "adr:12",
		"docs/adr/adr_7_x.md":             "adr:7",
		"decisions/0004-finish-plan.md":   "adr:0004",
		"architecture/decisions/0042.md":  "adr:0042",
		"docs/decisions/20261127-plan.md": "adr:20261127",
	}
	for p, want := range cases {
		if d := one(t, p, src); d.Key != want {
			t.Errorf("%s: key %s, want %s", p, d.Key, want)
		}
	}
	if d := one(t, "docs/adr/use-x.md", []byte("# 7. Use X\n\n## Decision\n\nDo it.\n")); d.Key != "adr:7" || d.Title != "Use X" {
		t.Errorf("heading number: %+v", d)
	}
}

// TestKeyFromStemOnly: the unnumbered key depends on the file name alone, in
// lower case with odd characters folded, so editing the content or the title
// never re-keys a decision.
func TestKeyFromStemOnly(t *testing.T) {
	cases := map[string]string{
		"decisions/ui-02-mark-legend.md":    "decision:ui-02-mark-legend",
		"decisions/UI-02-Mark-Legend.md":    "decision:ui-02-mark-legend",
		"decisions/My Decision (v2).md":     "decision:my-decision-v2",
		"decisions/m2-go-11-index.units.md": "decision:m2-go-11-index.units",
		"docs/decisions/école-choix.md":     "decision:école-choix",
	}
	for p, want := range cases {
		for _, src := range []string{"# One\n\n## Decision\n\nA.\n", "# ADR about something else\n\nStatus: Rejected\n\n## Context\n\nB.\n"} {
			if d := one(t, p, []byte(src)); d.Key != want {
				t.Errorf("%s: key %s, want %s", p, d.Key, want)
			}
		}
	}
}

// TestNoDecisionVerifyLedger: verification ledger entries kept in a subfolder
// of a decisions folder have no decision shape and get the markdown Output
// only; the root rule does not claim the subfolder at all.
func TestNoDecisionVerifyLedger(t *testing.T) {
	src := []byte("### V1 · 2026-11-25 · M6b (m6b-27)\nResult: two of the names exist and work.\nNot checked here: the rest.\nEvidence: the target builds.\nFallback used: no.\n")
	if _, ok := (adr.Adapter{}).Match(repoPath(t, "decisions/verify/V1.md"), src); ok {
		t.Error("decisions/verify/V1.md claimed")
	}
	for _, p := range []string{"decisions/verify/V1.md", "docs/decisions/verify/V12.md"} {
		out := extract(t, p, src)
		if len(out.Decisions) != 0 || len(out.Edges) != 0 {
			t.Errorf("%s: %+v", p, out.Decisions)
		}
		if out.Content.Title == "" || len(out.Sections) == 0 {
			t.Errorf("%s: markdown output missing", p)
		}
	}
}

// TestReadmeAndTemplateMarkdownOnly: a decisions folder's README and
// templates keep their markdown Output and get no decision.
func TestReadmeAndTemplateMarkdownOnly(t *testing.T) {
	src := []byte("# Decisions\n\nStatus: Accepted\n\n## Context\n\nHow we write decisions.\n\n## Decision\n\nOne file each.\n")
	for _, p := range []string{"decisions/README.md", "decisions/readme.markdown", "decisions/template.md", "decisions/decision-template.md", "docs/adr/adr_template.md", "docs/decisions/index.md"} {
		out := extract(t, p, src)
		if len(out.Decisions) != 0 {
			t.Errorf("%s: %+v", p, out.Decisions)
		}
		if out.Content.Title != "Decisions" || len(out.Sections) == 0 {
			t.Errorf("%s: markdown output missing: %+v", p, out.Content)
		}
	}
}
