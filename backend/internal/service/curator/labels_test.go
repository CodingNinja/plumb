package curator

import (
	"context"
	"testing"
	"time"

	"plumb.app/backend/internal/core/attribution"
)

func TestLabelsKeptAndRated(t *testing.T) {
	ctx := context.Background()
	st := LabelStore{Dir: t.TempDir()}
	a, b := attribution.Ref{ID: "doc:a"}, attribution.Ref{ID: "doc:b"}
	mk := func(guess, ai *attribution.Ref, ans Answer, chosen *attribution.Ref) Label {
		l, err := LabelFromSuggestion(Suggestion{Kind: attribution.SystemSummary, Subject: weather, Guess: guess, Target: ai}, ans, chosen, false, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	if err := st.Add(ctx, "r", mk(&a, &a, Accepted, nil), mk(&a, &b, Accepted, nil), mk(&a, &b, NotThis, nil)); err != nil {
		t.Fatal(err)
	}
	if err := st.Add(ctx, "r", mk(&a, &b, Edited, &a)); err != nil {
		t.Fatal(err)
	}
	got, err := st.Load(ctx, "r")
	if err != nil || len(got) != 4 {
		t.Fatalf("load: %v %d", err, len(got))
	}
	r := Rates(got)[0]
	if r.AIRight != 2 || r.AIAnswered != 4 || r.PlumbChecked != 3 || r.PlumbRight != 2 {
		t.Fatalf("rates: %+v", r)
	}
	if _, err := LabelFromSuggestion(Suggestion{}, Edited, nil, false, time.Now()); err == nil {
		t.Fatal("edit without an answer must fail")
	}
}
