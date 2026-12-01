package knowledge

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

func cdoc(t *testing.T, p, title string, headings ...string) corpusDoc {
	t.Helper()
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		t.Fatal(err)
	}
	return corpusDoc{rec: store.SnapshotDocumentRecord{Path: rp}, title: title, headings: headings}
}

// scoreAll scores every document of an invented repository against one proposal.
func scoreAll(t *testing.T, docs []corpusDoc, title, summary string) []createMatch {
	t.Helper()
	b := newNameBook(docs)
	tw := words(title)
	sw := words(summary)
	var sum []string
	for _, w := range sw {
		if !strings.Contains(" "+strings.Join(tw, " ")+" ", " "+w+" ") {
			sum = append(sum, w)
		}
	}
	out := make([]createMatch, len(docs))
	for i := range docs {
		out[i] = b.match(&b.docs[i], tw, sum)
	}
	return out
}

var unitDocs = func(t *testing.T) []corpusDoc {
	return []corpusDoc{
		cdoc(t, "docs/specs/cache-checks.md", "Cache checks", "Cache checks", "What is verified"),
		cdoc(t, "docs/notes/cache-format-trial.md", "Trial of the cache format check on staging", "Trial of the cache format check on staging", "What we saw"),
		cdoc(t, "contracts/widgets/README.md", "widgets", "widgets", "Widgets and labels", "Resizing"),
		cdoc(t, "docs/guides/onboarding.md", "Onboarding", "Onboarding", "First day"),
		cdoc(t, "docs/guides/release-process.md", "Release process", "Release process", "Cutting a release"),
		cdoc(t, "docs/specs/billing.md", "Billing", "Billing", "Invoices"),
	}
}

func TestCreateOverlapSameTitleBeatsLongSummary(t *testing.T) {
	m := scoreAll(t, unitDocs(t), "Cache checks", "What the cache check verifies on every layer of the staging cluster")
	if !m[0].sameName || m[0].score != 1 {
		t.Fatalf("same title = %+v", m[0])
	}
	if m[1].score >= createOverlap || m[1].sameName {
		t.Errorf("a note sharing two words ranks as a cover: %+v", m[1])
	}
	if !strings.HasPrefix(m[0].why(&unitDocs(t)[0]), "Same title") {
		t.Errorf("why = %q", m[0].why(&unitDocs(t)[0]))
	}
}

func TestCreateOverlapFindsFolderReadmeByHeadingsAndPath(t *testing.T) {
	docs := unitDocs(t)
	m := scoreAll(t, docs, "Widget resizing", "How widgets are resized and labelled")
	if m[2].score < createOverlap {
		t.Fatalf("readme score %.2f below the bar: %+v", m[2].score, m[2])
	}
	why := m[2].why(&docs[2])
	if !strings.Contains(why, "'Resizing'") {
		t.Errorf("why = %q", why)
	}
	for i, x := range m {
		if i != 2 && x.score >= createListed {
			t.Errorf("%s listed at %.2f", docs[i].rec.Path, x.score)
		}
	}
}

func TestCreateOverlapUnrelatedAndOneCommonWordStayBelowTheBar(t *testing.T) {
	docs := unitDocs(t)
	for _, c := range [][2]string{
		{"Tidal gauge calibration", "Which offset each harbour gauge uses"},
		{"Cache sizing", "How large the cache may grow on the staging cluster"},
		{"Release invoices", "How a release is billed"},
	} {
		for i, x := range scoreAll(t, docs, c[0], c[1]) {
			if x.score >= createOverlap {
				t.Errorf("%q blocked by %s at %.2f", c[0], docs[i].rec.Path, x.score)
			}
		}
	}
}

func TestFoldWordJoinsPlurals(t *testing.T) {
	for _, p := range [][2]string{{"categories", "category"}, {"boxes", "box"}, {"classes", "class"}, {"units", "unit"}, {"branches", "branch"}} {
		a, b := words(p[0]), words(p[1])
		if len(a) != 1 || len(b) != 1 || a[0] != b[0] {
			t.Errorf("%q -> %v, %q -> %v", p[0], a, p[1], b)
		}
	}
}

// The document with the proposed title is named first: a decision record whose long title (and file name, which
// says the title again) happens to hold the same two ordinary words does not score with it.
func TestCreateOverlapSameTitleIsAlone(t *testing.T) {
	docs := []corpusDoc{
		cdoc(t, "docs/decisions/0007-readers-never-skip-a-stock-count-to-pass-a-check.md", "Readers never skip a stock count to pass a check"),
		cdoc(t, "docs/specs/stock-checks.md", "Stock checks"),
		cdoc(t, "docs/notes/first-stock-check-of-the-year.md", "First stock check of the year"),
	}
	book := newNameBook(docs)
	title := words("Stock checks")
	summary := words("What the count verifies on every shelf")
	var same, others []float64
	for i := range docs {
		m := book.match(&book.docs[i], title, summary)
		if m.sameName {
			same = append(same, m.score)
		} else {
			others = append(others, m.score)
		}
	}
	if len(same) != 1 || same[0] != 1 {
		t.Fatalf("same-title scores %v, want exactly one document at 1", same)
	}
	for _, s := range others {
		if s >= createOverlap {
			t.Errorf("a document that only shares two words of a long title scored %.2f, at or above the bar %.2f", s, createOverlap)
		}
	}
}
