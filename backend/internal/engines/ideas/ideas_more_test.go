package ideas

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/markdown/doc"
)

// one builds a single idea section (level 2) over the whole text.
func one(heading, text string) *Doc {
	n := strings.Count(text, "\n") + 1
	return &Doc{Text: text, Sections: []doc.Section{
		{Level: 2, Heading: heading, Anchor: "a", Range: doc.SourceRange{StartLine: 1, EndLine: n}, HeadingRange: doc.SourceRange{StartLine: 1, EndLine: 1}},
	}}
}

func TestHeadingClasses(t *testing.T) {
	cases := map[string]Status{
		"Alternatives": Proposed, "Options considered": Proposed, "Ideas": Proposed,
		"Rejected": Rejected, "Not chosen": Rejected, "Options not chosen": Rejected, "Out of scope": Rejected,
		"Future work": Deferred, "Deferred": Deferred, "Later": Deferred, "Parking lot": Deferred,
		"Open questions": OpenQuestion, "3. Open Questions": OpenQuestion, "REJECTED": Rejected,
	}
	for h, want := range cases {
		got := Derive(one(h, "## "+h+"\n\n- Thing one. Some reason.\n"), time.Time{})
		if len(got) != 1 || got[0].Status != want || got[0].Line != 3 || got[0].Title != "Thing one" {
			t.Errorf("%q: want %s, got %+v", h, want, got)
		}
	}
	for _, h := range []string{"Findings", "Decision", "Laterally"} {
		if got := Derive(one(h, "## "+h+"\n\n- x\n"), time.Time{}); len(got) != 0 {
			t.Errorf("%q should give nothing: %+v", h, got)
		}
	}
}

func TestExplicitStatusWordsAndChosen(t *testing.T) {
	text := "## Alternatives\n\n" +
		"- Rejected: Redis. Too heavy.\n" +
		"- Kafka: rejected. Too big.\n" +
		"- Chosen: Postgres\n" +
		"- Sqlite: accepted. Fits.\n" +
		"- Graph db: exploring. Spike next week.\n" +
		"- Mongo: implemented.\n" +
		"- Dropped table: abandoned.\n" +
		"- Should we cache?\n" +
		"- [x] checked item\n" +
		"- [ ] unchecked item\n"
	got := Derive(one("Alternatives", text), time.Time{})
	want := map[string]Status{"Redis": Rejected, "Kafka": Rejected, "Graph db": Exploring, "Mongo": Implemented,
		"Dropped table": Abandoned, "Should we cache?": OpenQuestion, "unchecked item": Proposed}
	if len(got) != len(want) {
		t.Fatalf("got %d ideas, want %d: %+v", len(got), len(want), got)
	}
	for title, st := range want {
		if i := byTitle(got, title); i == nil || i.Status != st {
			t.Errorf("%s: %+v", title, i)
		}
	}
	if r := byTitle(got, "Redis"); r.WhyNot != "Too heavy." {
		t.Errorf("why not: %q", r.WhyNot)
	}
	if g := byTitle(got, "Graph db"); g.Reasoning == "" || g.WhyNot != "" {
		t.Errorf("exploring keeps reasoning: %+v", g)
	}
}

func TestRevisitPatterns(t *testing.T) {
	cases := map[string]string{
		"- A: deferred. Revisit when the API stabilises.": "the API stabilises",
		"- A: deferred. We should reconsider after v2.":   "v2",
		"- A: deferred. Waiting for the vendor fix.":      "the vendor fix",
		"- A: deferred. Blocked on legal review.":         "legal review",
		"- A: deferred. Not until the migration is done.": "the migration is done",
		"- A: deferred. Nothing to see here.":             "",
	}
	for line, want := range cases {
		got := Derive(one("Deferred", "## Deferred\n\n"+line+"\n"), time.Time{})
		if len(got) != 1 || got[0].RevisitCondition != want {
			t.Errorf("%q: %+v", line, got)
		}
	}
}

func TestListParsing(t *testing.T) {
	text := "## Ideas\n\n" +
		"- First [link](http://x) with **bold** and `code`\n" +
		"  continued here\n" +
		"  - nested child\n" +
		"* Second\r\n" +
		"1. Numbered\n" +
		"```\n- fenced bullet\n```\n" +
		"- After fence\n" +
		"\n" +
		"## Next\n" +
		"- not in section\n"
	d := one("Ideas", text)
	d.Sections[0].Range.EndLine = 11
	got := Derive(d, time.Time{})
	titles := []string{}
	for _, i := range got {
		titles = append(titles, i.Title)
	}
	want := []string{"First link with bold and code continued here nested child", "Second", "Numbered", "After fence"}
	if !reflect.DeepEqual(titles, want) {
		t.Errorf("titles %q, want %q", titles, want)
	}
}

func TestDuplicateKeysGetSuffix(t *testing.T) {
	got := Derive(one("Ideas", "## Ideas\n\n- Same\n- Same\n- Same\n"), time.Time{})
	keys := []string{}
	for _, i := range got {
		keys = append(keys, i.Key)
	}
	if !reflect.DeepEqual(keys, []string{"idea:same", "idea:same-2", "idea:same-3"}) {
		t.Errorf("keys %q", keys)
	}
}

func TestCapAndOrderAndDeterminism(t *testing.T) {
	var b strings.Builder
	b.WriteString("## Ideas\n\n")
	for i := 0; i < MaxIdeasPerDoc+50; i++ {
		fmt.Fprintf(&b, "- Idea %d\n", i)
	}
	d := one("Ideas", b.String())
	a := Derive(d, time.Time{})
	if len(a) != MaxIdeasPerDoc {
		t.Fatalf("cap: %d", len(a))
	}
	for i := 1; i < len(a); i++ {
		if a[i-1].Line > a[i].Line {
			t.Fatalf("not sorted at %d", i)
		}
	}
	if !reflect.DeepEqual(a, Derive(d, time.Time{})) {
		t.Error("not deterministic")
	}
}

func TestLongTextIsClipped(t *testing.T) {
	long := strings.Repeat("word ", 400)
	got := Derive(one("Ideas", "## Ideas\n\n- "+long+"\n"), time.Time{})
	if len(got) != 1 || len([]rune(got[0].Title)) > MaxTitleRunes || len([]rune(got[0].Summary)) > MaxSummaryRunes {
		t.Errorf("not clipped: %d %d", len([]rune(got[0].Title)), len([]rune(got[0].Summary)))
	}
}

func TestEmptyAndNoSections(t *testing.T) {
	if got := Derive(&Doc{}, time.Time{}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	// A level-0 (preamble) section never classifies.
	d := &Doc{Text: "- x\n", Sections: []doc.Section{{Level: 0, Heading: "Ideas", Range: doc.SourceRange{StartLine: 1, EndLine: 1}}}}
	if got := Derive(d, time.Time{}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestMADROptionStatuses(t *testing.T) {
	d := &Doc{Options: []Option{
		{DecisionKey: "adr:2", Title: "Alpha", Outcome: "considered", Reason: "maybe", Anchor: "x", Line: 4},
		{DecisionKey: "adr:2", Title: "Beta", Outcome: "deferred", Reason: "later"},
		{DecisionKey: "adr:2", Title: "Gamma", Outcome: "chosen"},
		{DecisionKey: "adr:2", Title: "  ", Outcome: "rejected"},
	}}
	got := Derive(d, time.Time{})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	a, b := byTitle(got, "Alpha"), byTitle(got, "Beta")
	if a.Status != Proposed || a.Reasoning != "maybe" || a.Key != "idea:adr-2:alpha" || a.Line != 4 || a.Anchor != "x" {
		t.Errorf("alpha %+v", a)
	}
	if b.Status != Deferred || b.WhyNot != "later" {
		t.Errorf("beta %+v", b)
	}
}

func TestMADRMergeUpgradesProposed(t *testing.T) {
	d := one("Alternatives", "## Alternatives\n\n- Redis\n")
	d.Options = []Option{{DecisionKey: "adr:3", Title: "redis", Outcome: "rejected", Reason: "too heavy"}}
	got := Derive(d, time.Time{})
	if len(got) != 1 || got[0].Status != Rejected || got[0].WhyNot != "too heavy" || got[0].RelatedDecisionKey != "adr:3" {
		t.Errorf("%+v", got)
	}
}

func TestAbandonedBoundaryAndExtracted(t *testing.T) {
	tip := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	ex := []Idea{{Key: "todo:a", Title: "a", Status: Proposed, Line: 1}, {Key: "todo:b", Title: "b", Status: Implemented, Line: 2}}
	run := func(last, tip time.Time) []Idea {
		return Derive(&Doc{Extracted: append([]Idea(nil), ex...), LastChange: last}, tip)
	}
	// Exactly 90 days is not "more than".
	if g := run(tip.Add(-AbandonedAfter), tip); g[0].Status != Proposed {
		t.Errorf("boundary: %s", g[0].Status)
	}
	g := run(tip.Add(-AbandonedAfter-time.Second), tip)
	if g[0].Status != Abandoned || g[0].Reasoning == "" || g[1].Status != Implemented {
		t.Errorf("old: %+v", g)
	}
	if g := run(tip.AddDate(-5, 0, 0), time.Time{}); g[0].Status != Proposed {
		t.Error("zero tip switches the rule off")
	}
	if g := run(time.Time{}, tip); g[0].Status != Proposed {
		t.Error("unknown last change switches the rule off")
	}
}

func TestCompletedPlanTasksInSectionNotDuplicated(t *testing.T) {
	text := "## Ideas\n\n- [ ] Section task\n\n## Tasks\n\n- [ ] Plain task\n- [ ] Plain task\n"
	d := one("Ideas", text)
	d.Sections[0].Range.EndLine = 4
	d.Lifecycle = "completed"
	got := Derive(d, time.Time{})
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	st := byTitle(got, "Section task")
	if st.Extractor != ExtractorSection {
		t.Errorf("section idea claimed the line: %+v", st)
	}
	if p := byTitle(got, "Plain task"); p.Extractor != ExtractorTask || p.Status != Abandoned || p.Key != "idea:task:plain-task" {
		t.Errorf("%+v", p)
	}
}

func TestWantsText(t *testing.T) {
	plain := []doc.Section{{Level: 2, Heading: "Findings"}}
	idea := []doc.Section{{Level: 2, Heading: "Future work"}}
	if WantsText(plain, false) || !WantsText(plain, true) || !WantsText(idea, false) || WantsText(nil, false) {
		t.Error("WantsText")
	}
	if WantsText([]doc.Section{{Level: 0, Heading: "Ideas"}}, false) {
		t.Error("level 0")
	}
}

func TestOptionMarkerForms(t *testing.T) {
	text := "## Alternatives\n\n" +
		"- Wired Ethernet. Rejected: Wi-Fi is unreliable here.\n" +
		"- SQLite. Chosen: it is enough for one machine.\n" +
		"- Dagster; Deferred, we have no scheduler yet.\n" +
		"- Redis. Rejected.\n" +
		"- Use Postgres. Later we may add Redis.\n"
	got := Derive(one("Alternatives", text), time.Time{})
	if len(got) != 4 {
		t.Fatalf("want 4 ideas (the chosen option is none), got %+v", got)
	}
	if i := byTitle(got, "SQLite"); i != nil {
		t.Errorf("a chosen option is not an idea: %+v", i)
	}
	if i := byTitle(got, "Wired Ethernet"); i == nil || i.Status != Rejected || i.WhyNot != "Wi-Fi is unreliable here." {
		t.Errorf("Wired Ethernet: %+v", i)
	}
	if i := byTitle(got, "Dagster"); i == nil || i.Status != Deferred || i.WhyNot != "we have no scheduler yet." {
		t.Errorf("Dagster: %+v", i)
	}
	if i := byTitle(got, "Redis"); i == nil || i.Status != Rejected {
		t.Errorf("Redis: %+v", i)
	}
	if i := byTitle(got, "Use Postgres"); i == nil {
		t.Errorf("counter-example must stay one idea titled Use Postgres: %+v", got)
	}
	if _, _, _, ok := splitMarker("Use Postgres. Later we may add Redis."); ok {
		t.Error("\"Later we may\" is a sentence, not a marker")
	}
	for _, i := range got {
		if strings.HasSuffix(i.Title, "Rejected") || strings.HasSuffix(i.Title, "Deferred") {
			t.Errorf("polluted title %q", i.Title)
		}
	}
}

func TestOptionMarkerMergesWithMADR(t *testing.T) {
	d := one("Alternatives", "## Alternatives\n\n- Redis. Rejected: too heavy.\n")
	d.Options = []Option{{DecisionKey: "adr:3", Title: "Redis", Outcome: "rejected", Reason: "too heavy"}}
	got := Derive(d, time.Time{})
	if len(got) != 1 || got[0].RelatedDecisionKey != "adr:3" || got[0].Status != Rejected {
		t.Errorf("one idea expected: %+v", got)
	}
}
