package m4env_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m4env"
)

func TestDefaultAsOfIsTheExpectationsAsOf(t *testing.T) {
	t.Parallel()
	ex := expect.Load(t, "small")
	want, err := time.Parse(time.RFC3339, ex.AsOf)
	storetest.NoErr(t, err, "as_of")
	if !m4env.DefaultAsOf.Equal(want) {
		t.Fatalf("DefaultAsOf = %v, expectations as_of = %v", m4env.DefaultAsOf, want)
	}
}

// The registered catalogue as it is when this lands (no real engine yet): one cold run publishes per snapshot and L2 meta
// carries the injected as_of.
func TestColdWithTheRegisteredCatalogue(t *testing.T) {
	t.Parallel()
	e := m4env.Open(t, "small", "telltale", m4env.Options{LedgerSeed: "squashMergeAgentBranch"})
	if again := m4env.Open(t, "small", "telltale", m4env.Options{LedgerSeed: "squashMergeAgentBranch"}); again != e {
		t.Fatal("a second Open in the same test built another index")
	}
	g, err := e.Pipeline.Generation(t.Context())
	storetest.NoErr(t, err, "Generation")
	if c := e.Pipeline.Counters(); c.Publishes < 1 || int64(c.Publishes) != g {
		t.Fatalf("cold run: %d publishes, generation %d", c.Publishes, g)
	}
	sum := e.Dump(t, store.DumpL2)
	if !strings.Contains(sum, "meta as_of="+strconv.FormatInt(m4env.DefaultAsOf.UnixMilli(), 10)) {
		t.Fatalf("L2 summary lacks the as_of:\n%s", sum)
	}
}

func TestFakeCatalogueDeterminism(t *testing.T) {
	t.Parallel()
	fakes := m4env.NewFakes()
	e := m4env.Open(t, "small", "telltale", m4env.Options{Catalogue: fakes.Catalogue()})
	found := e.Findings(t, m4env.FakeBrokenRule.String())
	if len(found) == 0 || found[0].Path == "" || found[0].Line != 1 || found[0].Evidence != 1 {
		t.Fatalf("findings %+v", found)
	}
	if other := e.Findings(t, "orphan.no_inbound@1"); len(other) != 0 {
		t.Fatalf("findings of another rule: %+v", other)
	}
	if all := e.Findings(t, ""); len(all) != len(found) {
		t.Fatalf("all findings %d, broken-link findings %d", len(all), len(found))
	}
	doc := e.Doc(t, found[0].Path)
	age := doc.Scores.AgeDays
	if age <= 0 || doc.Scores.Band != store.BandFresh || doc.Classification.Doc != doc.Doc {
		t.Fatalf("Doc(%s) = %+v", found[0].Path, doc)
	}
	if cl := e.Clusters(t); len(cl) != 0 {
		t.Fatalf("the fakes write no clusters, got %d", len(cl))
	}
	l1, l2 := e.Dump(t), e.Dump(t, store.DumpL2)
	if l1 == "" || !strings.Contains(l2, "finding ") {
		t.Fatalf("dumps: L1 %d bytes, L2 summary:\n%s", len(l1), l2)
	}
	if both := e.Dump(t, store.DumpL1, store.DumpL2); both != l1+l2 {
		t.Fatal("Dump(L1, L2) is not the L1 dump followed by the L2 summary")
	}

	// The same as_of again: the same findings and a byte-identical L1 dump.
	storetest.NoErr(t, e.Pipeline.DeriveL2(t.Context()), "DeriveL2 same as_of")
	if got := e.Dump(t); got != l1 {
		t.Fatal("re-deriving at the same as_of changed the L1 dump")
	}
	if got := e.Dump(t, store.DumpL2); got != l2 {
		t.Fatalf("re-deriving at the same as_of changed the findings:\n%s\nwant\n%s", got, l2)
	}
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "Cold again")
	if got, gotL2 := e.Dump(t), e.Dump(t, store.DumpL2); got != l1 || gotL2 != l2 {
		t.Fatal("a second cold run at the same as_of changed the L1 dump or the findings")
	}

	// One day later: L1 unchanged, ages one day older, the same findings under the new as_of.
	e.SetAsOf(e.AsOf().Add(24 * time.Hour))
	storetest.NoErr(t, e.Pipeline.DeriveL2(t.Context()), "DeriveL2 next day")
	if got := e.Dump(t); got != l1 {
		t.Fatal("as_of + 1 day changed the L1 dump")
	}
	if got := e.Doc(t, found[0].Path).Scores.AgeDays; got != age+1 {
		t.Fatalf("age after one day = %v, want %v", got, age+1)
	}
	next := e.Dump(t, store.DumpL2)
	if next == l2 || findingLines(next) != findingLines(l2) {
		t.Fatalf("as_of + 1 day: summary\n%s\nwant the same findings as\n%s", next, l2)
	}
}

func findingLines(s string) string {
	var out []string
	for l := range strings.Lines(s) {
		if strings.HasPrefix(l, "finding ") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "")
}
