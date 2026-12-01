package curator

import (
	"context"
	"testing"

	"plumb.app/backend/internal/core/attribution"
	"plumb.app/backend/internal/curation"
)

type listStore []Suggestion

func (l listStore) Load(context.Context, string) ([]Suggestion, error) { return l, nil }

func TestBulkApplyAndUndo(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	ev := []attribution.Evidence{{Ref: "doc:a#S1", Quote: "Weather is the forecast service."}}
	good := Suggestion{ID: "a", Kind: attribution.DocSystem, Subject: attribution.Ref{ID: "doc:1", Name: "docs/w.md"},
		Verdict: Change, Target: &attribution.Ref{ID: "system:weather", Name: "Weather"}, Evidence: ev, Provider: "local"}
	unsure := Suggestion{ID: "b", Kind: attribution.DocSystem, Subject: attribution.Ref{ID: "doc:2", Name: "x.md"}, Verdict: NotSure}
	b := Bulk{Suggestions: listStore{good, unsure}, Labels: LabelStore{Dir: dir}, Dir: dir}
	ctx := context.Background()

	plan, err := b.Plan(ctx, "r", nil)
	if err != nil || len(plan.Accepting) != 1 || plan.NotSure != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	res, err := b.Apply(ctx, "r", root, "Sam", nil)
	if err != nil || len(res.Corrected) != 1 {
		t.Fatalf("apply = %+v, %v", res, err)
	}
	p, _ := curation.Load(root)
	e, ok := p.File.Lookup(curation.Key{Kind: curation.KindMembership, Subject: "docs/w.md"})
	if !ok || e.Answer != "weather" || e.Who != "Sam"+BulkWho {
		t.Fatalf("entry = %+v %v", e, ok)
	}
	labels, _ := LabelStore{Dir: dir}.Load(ctx, "r")
	if len(labels) != 1 || !labels[0].Bulk {
		t.Fatalf("labels = %+v", labels)
	}
	if err := b.Undo(ctx, res.Receipt); err != nil {
		t.Fatal(err)
	}
	p, _ = curation.Load(root)
	if len(p.File.Entries) != 0 {
		t.Fatalf("undo left %+v", p.File.Entries)
	}
	if b.Undo(ctx, res.Receipt) == nil {
		t.Fatal("second undo should be refused")
	}
}
