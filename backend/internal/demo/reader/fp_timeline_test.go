package reader

import (
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// One basic test: the Change Report, line diff and version-at-commit fakes answer and validate.
func TestFPTimelineFakes(t *testing.T) {
	a, w := newArea(t)
	d := readerSet(w)[0]
	sc := scopeOf(d)
	h, err := a.DocumentsHistory(ctx, nil, &gen.DocumentsHistoryParams{Scope: sc, DocUID: d.ID})
	must(t, "history", h, err)
	if len(h.Commits) == 0 {
		t.Fatal("no history for the first reader doc")
	}
	c := h.Commits[0].Commit
	r, err := a.DocumentsChangeReport(ctx, nil, &gen.DocumentsChangeReportParams{Scope: sc, DocUID: d.ID, FromCommit: c})
	must(t, "report", r, err)
	df, err := a.DocumentsDiff(ctx, nil, &gen.DocumentsDiffParams{Scope: sc, DocUID: d.ID, FromCommit: c})
	must(t, "diff", df, err)
	v, err := a.DocumentsVersionAt(ctx, nil, &gen.DocumentsVersionAtParams{Scope: sc, DocUID: d.ID, Commit: c})
	must(t, "version", v, err)
}
