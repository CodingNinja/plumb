package orphans_test

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/orphans"
)

const asOf = int64(1_793_000_000_000)

func ageDays(n int64) int64 { return asOf - n*orphans.MsPerDay }

func doc(path, intent string) orphans.Doc {
	return orphans.Doc{UID: "uid:" + path, Path: path, ContentOID: "oid:" + path, Intent: intent}
}

func link(from, to string) orphans.Edge {
	return orphans.Edge{Src: "uid:" + from, Dst: "uid:" + to, SrcIsDoc: true}
}

type row struct {
	rule, path string
	sev        engine.Severity
}

func run(t *testing.T, in *orphans.Input) ([]row, []engine.Candidate) {
	t.Helper()
	cands, err := orphans.Findings(in)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := engine.NewRuleSet(orphans.Rules())
	if err != nil {
		t.Fatal(err)
	}
	var rows []row
	for i := range cands {
		if _, err := engine.NewFinding(&cands[i], rules); err != nil {
			t.Fatalf("candidate %d: %v", i, err)
		}
		rows = append(rows, row{cands[i].Rule.String(), cands[i].Subject.Path, cands[i].Severity})
	}
	return rows, cands
}

func TestFindings(t *testing.T) {
	in := &orphans.Input{
		Docs: []orphans.Doc{
			doc("README.md", "readme"), doc("docs/a.md", "guide_setup"), doc("docs/b.md", "guide_setup"),
			doc("docs/c.md", "guide_setup"), doc("docs/d.md", "guide_setup"), doc("docs/e.md", "guide_setup"),
			doc("docs/lonely.md", "guide_setup"), doc("CHANGELOG.md", "changelog"), doc("CLAUDE.md", "agent_instructions"),
			doc("docs/api/x.md", "generated_reference"), doc("assets/f.md", "lfs_pointer"),
			doc("island/one.md", "guide_setup"), doc("island/two.md", "guide_setup"),
		},
		Edges: []orphans.Edge{
			link("README.md", "docs/a.md"), link("docs/a.md", "docs/b.md"), link("docs/b.md", "docs/c.md"),
			link("docs/c.md", "docs/d.md"), link("docs/d.md", "docs/e.md"),
			link("island/one.md", "island/two.md"), link("island/two.md", "island/one.md"),
			link("docs/a.md", "docs/a.md"), // a self link is no inbound link
		},
		Roots: []string{"uid:README.md", "uid:CLAUDE.md"},
		AsOf:  asOf,
	}
	got, _ := run(t, in)
	want := []row{
		{"orphan.unreachable@1", "docs/d.md", engine.Info}, // 4 hops
		{"orphan.unreachable@1", "docs/e.md", engine.Info}, // 5 hops
		{"orphan.no_inbound@1", "docs/lonely.md", engine.Low},
		{"orphan.unreachable@1", "docs/lonely.md", engine.Info},
		{"orphan.unreachable@1", "island/one.md", engine.Info},
		{"orphan.unreachable@1", "island/two.md", engine.Info},
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows\n got  %+v\n want %+v", got, want)
	}
}

func TestExactlyThreeHopsIsReachable(t *testing.T) {
	in := &orphans.Input{
		Docs:  []orphans.Doc{doc("README.md", "readme"), doc("a.md", ""), doc("b.md", ""), doc("c.md", "")},
		Edges: []orphans.Edge{link("README.md", "a.md"), link("a.md", "b.md"), link("b.md", "c.md")},
		Roots: []string{"uid:README.md"}, AsOf: asOf,
	}
	if got, _ := run(t, in); len(got) != 0 {
		t.Errorf("rows = %+v", got)
	}
}

func TestEvidenceDistance(t *testing.T) {
	in := &orphans.Input{
		Docs: []orphans.Doc{
			doc("README.md", "readme"), doc("a.md", ""), doc("b.md", ""), doc("c.md", ""), doc("d.md", ""), doc("gone.md", ""),
		},
		Edges: []orphans.Edge{link("README.md", "a.md"), link("a.md", "b.md"), link("b.md", "c.md"), link("c.md", "d.md")},
		Roots: []string{"uid:README.md"}, AsOf: asOf,
	}
	_, cands := run(t, in)
	detail := map[string]string{}
	for i := range cands {
		if cands[i].Rule == orphans.RuleUnreachable {
			detail[cands[i].Subject.Path] = string(cands[i].Evidence[0].Detail)
		}
	}
	if detail["d.md"] != `{"distance":4,"max_hops":3}` || detail["gone.md"] != `{"distance":null,"max_hops":3}` {
		t.Errorf("details = %v", detail)
	}
	for i := range cands {
		c := &cands[i]
		if c.Rule == orphans.RuleUnreachable && c.Subject.Path == "d.md" && !strings.Contains(c.FixPrompt, "4 links long") {
			t.Errorf("fix prompt %q", c.FixPrompt)
		}
		if c.Rule == orphans.RuleNoInbound && string(c.Evidence[0].Detail) != `{"in_degree":0}` {
			t.Errorf("no_inbound detail %s", c.Evidence[0].Detail)
		}
	}
}

func TestInboundFromNonDocCountsButDoesNotReach(t *testing.T) {
	in := &orphans.Input{
		Docs:  []orphans.Doc{doc("README.md", "readme"), doc("a.md", "")},
		Edges: []orphans.Edge{{Src: "src/main.go", Dst: "uid:a.md"}},
		Roots: []string{"uid:README.md"}, AsOf: asOf,
	}
	got, _ := run(t, in)
	want := []row{{"orphan.unreachable@1", "a.md", engine.Info}}
	if !slices.Equal(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
}

func TestTemporaryNeverFinalised(t *testing.T) {
	mk := func(path, intent string, days int64) orphans.Doc {
		d := doc(path, intent)
		d.LastChangedMs = ageDays(days)
		return d
	}
	in := &orphans.Input{
		Docs: []orphans.Doc{
			mk("README.md", "readme", 1),
			mk("notes/old.md", "session_notes", 31), mk("notes/new.md", "session_notes", 20),
			mk("notes/edge.md", "investigation", 30), mk("notes/linked.md", "investigation", 90),
			mk("notes/inv.md", "investigation", 45), mk("guide.md", "guide_setup", 400),
			mk("notes/unknown.md", "session_notes", 0),
		},
		Edges: []orphans.Edge{link("README.md", "notes/linked.md")},
		Roots: []string{"uid:README.md"}, AsOf: asOf,
	}
	got, _ := run(t, in)
	var temp []string
	for _, r := range got {
		if r.rule == "lifecycle.temporary_never_finalised@1" {
			temp = append(temp, r.path)
		}
	}
	if want := []string{"notes/inv.md", "notes/old.md"}; !slices.Equal(temp, want) {
		t.Errorf("temporary = %v, want %v", temp, want)
	}
}

func TestDeterministicAndOrderIndependent(t *testing.T) {
	in := &orphans.Input{
		Docs:  []orphans.Doc{doc("README.md", "readme"), doc("z.md", ""), doc("a.md", ""), doc("m.md", "")},
		Edges: []orphans.Edge{link("README.md", "m.md")},
		Roots: []string{"uid:README.md"}, AsOf: asOf,
	}
	a, _ := run(t, in)
	slices.Reverse(in.Docs)
	b, _ := run(t, in)
	if !slices.Equal(a, b) || len(a) != 4 {
		t.Errorf("a = %+v\nb = %+v", a, b)
	}
}

func TestRulesCatalogue(t *testing.T) {
	if _, err := engine.NewRuleSet(orphans.Rules()); err != nil {
		t.Fatal(err)
	}
}

// Session notes and investigations are exempt (their own rule is temporary_never_finalised); documents already
// superseded, archived or historical, and exact copies, are covered by other findings (m4-32).
func TestExemptAndCoveredDocumentsAreNoOrphans(t *testing.T) {
	copyA, copyB := doc("docs/copy-a.md", "other"), doc("docs/copy-b.md", "other")
	copyA.ContentOID, copyB.ContentOID = "oid:same", "oid:same"
	superseded, archived, historical := doc("docs/old.md", "other"), doc("docs/arch.md", "other"), doc("docs/hist.md", "other")
	superseded.Lifecycle, archived.Lifecycle, historical.Lifecycle = "superseded", "archived", "historical"
	current := doc("docs/current.md", "other")
	current.Lifecycle = "current"
	in := &orphans.Input{
		Docs: []orphans.Doc{
			doc("README.md", "readme"), doc("SESSION_SUMMARY_X.md", "session_notes"), doc("docs/why.md", "investigation"),
			copyA, copyB, superseded, archived, historical, current,
		},
		Roots: []string{"uid:README.md"}, AsOf: asOf,
	}
	got, _ := run(t, in)
	want := []row{
		{"orphan.no_inbound@1", "docs/current.md", engine.Low},
		{"orphan.unreachable@1", "docs/current.md", engine.Info},
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows\n got  %+v\n want %+v", got, want)
	}
}

func TestLogAndHandoffTypesAreNeverOrphans(t *testing.T) {
	typed := func(p, typ string) orphans.Doc { d := doc(p, "guide_setup"); d.DocType = typ; return d }
	in := &orphans.Input{
		Docs: []orphans.Doc{
			doc("README.md", "readme"), typed("handoffs/fq-04.md", orphans.DocTypeHandoff),
			typed("marathon-log.md", orphans.DocTypeLog), typed("design/spec.md", orphans.DocTypeSpec),
		},
		Roots: []string{"uid:README.md"},
		AsOf:  asOf,
	}
	rows, _ := run(t, in)
	for _, r := range rows {
		if r.path == "handoffs/fq-04.md" || r.path == "marathon-log.md" {
			t.Errorf("%s reported by %s", r.path, r.rule)
		}
	}
	var spec []string
	for _, r := range rows {
		if r.path == "design/spec.md" {
			spec = append(spec, r.rule)
		}
	}
	for _, want := range []string{"orphan.no_inbound@1", "orphan.unreachable@1"} {
		if !slices.Contains(spec, want) {
			t.Errorf("spec lost %s: %v", want, spec)
		}
	}
}
