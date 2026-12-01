package curator

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core/attribution"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/schema/cache"
)

type fixedSource []Item

func (f fixedSource) Attributions(context.Context, string) ([]Item, error) { return f, nil }

var weather = attribution.Ref{ID: "system:weather", Name: "Weather"}

func guess(kind attribution.Kind, subj, target attribution.Ref, conf, margin float64, ev ...Excerpt) Item {
	it := Item{System: weather, Guess: attribution.Attribution{Kind: kind, Subject: subj, Target: target, Confidence: conf, Margin: margin,
		Source: attribution.Heuristic}, Evidence: ev}
	for _, e := range ev {
		it.Guess.Evidence = append(it.Guess.Evidence, attribution.Evidence{Ref: e.Ref, Text: e.Text})
	}
	return it
}

// fakeModel answers each item of a batch by its subject id: verdict, target, the evidence ref it quotes and the
// quote (an empty ref means no quote at all).
type fakeModel map[string]struct{ verdict, target, ref, quote string }

func (m fakeModel) answer(t *testing.T, o intelligence.Offer) json.RawMessage {
	t.Helper()
	var p intelligence.AttributionPayload
	if err := json.Unmarshal(o.Input.Payload, &p); err != nil {
		t.Fatal(err)
	}
	var out intelligence.AttributionReview
	for i, it := range p.Items {
		a, ok := m[it.SubjectID]
		if !ok {
			continue
		}
		ans := intelligence.AttributionAnswer{Item: i, Verdict: intelligence.AttributionVerdict(a.verdict), Target: a.target, Confidence: 0.95,
			Reasoning: "fake model"}
		if a.ref != "" {
			for _, ei := range it.Evidence {
				if o.Input.Evidence[ei].Ref == a.ref {
					ans.Quotes = append(ans.Quotes, intelligence.AttributionQuote{Evidence: ei, Quote: a.quote})
				}
			}
		}
		out.Answers = append(out.Answers, ans)
	}
	b, _ := json.Marshal(out)
	return b
}

type fakeWorker struct {
	id     string
	offers <-chan intelligence.Offer
	model  fakeModel
}

func register(t *testing.T, r *intelligence.Router, provider string, onDevice bool, task intelligence.TaskID, m fakeModel) *fakeWorker {
	t.Helper()
	id, err := r.Register(t.Context(), intelligence.WorkerInfo{Provider: provider, Model: provider + "-model", Generation: "g1", OnDevice: onDevice,
		Tasks: []intelligence.TaskID{task}, Conditions: intelligence.Conditions{Ready: true}})
	if err != nil {
		t.Fatal(err)
	}
	offers, _, err := r.Attach(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeWorker{id: id, offers: offers, model: m}
}

// work runs the one job the worker should have been offered.
func (w *fakeWorker) work(t *testing.T, r *intelligence.Router) {
	t.Helper()
	select {
	case o := <-w.offers:
		if _, err := r.Claim(t.Context(), w.id, o.JobID); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Complete(t.Context(), w.id, o.JobID, intelligence.Completion{Status: intelligence.StatusOK, Output: w.model.answer(t, o)}); err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the worker was offered no job")
	}
}

func testRouter(t *testing.T) *intelligence.Router {
	t.Helper()
	dir := t.TempDir()
	clk := clock.System{}
	c, err := infra.OpenDB(t.Context(), filepath.Join(dir, "cache.sqlite"), infra.KindCache, infra.OpenOptions{Clock: clk, Migrations: cache.Migrations()})
	if err != nil {
		t.Fatal(err)
	}
	a, err := infra.OpenDB(t.Context(), filepath.Join(dir, "activity.sqlite"), infra.KindActivity, infra.OpenOptions{Clock: clk, Migrations: activity.Migrations()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(); _ = a.Close() })
	s, err := intelligence.NewStore(c, a)
	if err != nil {
		t.Fatal(err)
	}
	pol := func(context.Context, string) intelligence.Policy {
		return intelligence.Policy{Enabled: true, WhenUnavailable: intelligence.FallbackQueue} // the stronger tier runs off-device
	}
	return intelligence.NewRouter(s, clk, pol, nil)
}

// TestCuratorTwoTiersWithFakeModel: the on-device pass settles what it can with quoted evidence, the stronger pass
// gets only the rest, "not sure" stays not sure, a suggestion whose quote is not in the document (or that quotes
// nothing) is dropped, and a "none" answer is flagged.
func TestCuratorTwoTiersWithFakeModel(t *testing.T) {
	r := testRouter(t)
	sources := Excerpt{Ref: "doc:sources#S0", Text: "This document lists the data sources."}
	overview := Excerpt{Ref: "doc:overview#S0", Text: "Weather is the forecast service for the app."}
	src := fixedSource{
		// A: the Weather summary quotes the wrong document.
		func() Item {
			it := guess(attribution.SystemSummary, weather, attribution.Ref{ID: "doc:sources", Name: "data-sources.md"}, 0.5, 0.1, sources, overview)
			it.Candidates = []attribution.Ref{{ID: "doc:overview", Name: "overview.md"}}
			return it
		}(),
		// B: nobody can tell which system the notes belong to.
		guess(attribution.DocSystem, attribution.Ref{ID: "doc:notes", Name: "notes.md"}, weather, 0.6, 0.6,
			Excerpt{Ref: "doc:notes#S0", Text: "Notes from the planning meeting."}),
		// C: both passes answer without real evidence.
		func() Item {
			it := guess(attribution.DocKind, attribution.Ref{ID: "doc:x", Name: "x.md"}, attribution.Ref{ID: "kind:guide", Name: "guide"}, 0.5, 0.5,
				Excerpt{Ref: "doc:x#S0", Text: "Section 1 defines the wire format."})
			it.Candidates = []attribution.Ref{{ID: "kind:spec", Name: "spec"}}
			return it
		}(),
		// D: the fix is "belongs to no system".
		guess(attribution.DocSystem, attribution.Ref{ID: "doc:old", Name: "old.md"}, weather, 0.55, 0.55,
			Excerpt{Ref: "doc:old#S0", Text: "This page is no longer part of Weather; it moved to the archive."}),
		// Not shaky: a confident guess, and a person's choice.
		guess(attribution.DocSystem, attribution.Ref{ID: "doc:readme", Name: "README.md"}, weather, 0.95, 0.9,
			Excerpt{Ref: "doc:readme#S0", Text: "Weather forecasts."}),
		func() Item {
			it := guess(attribution.DocKind, attribution.Ref{ID: "doc:y", Name: "y.md"}, attribution.Ref{ID: "kind:guide"}, 0, 0,
				Excerpt{Ref: "doc:y#S0", Text: "A guide."})
			it.Guess.Source = attribution.Person
			return it
		}(),
	}
	local := register(t, r, "fake-on-device", true, intelligence.TaskAttributionTriage, fakeModel{
		"system:weather": {"change", "doc:overview", "doc:overview#S0", "Weather is the forecast service"},
		"doc:notes":      {"escalate", "", "", ""},
		"doc:x":          {"change", "kind:spec", "doc:x#S0", "this is a formal spec"}, // not in the text
		"doc:old":        {"change", "", "doc:old#S0", "no longer part of Weather"},
	})
	strong := register(t, r, "fake-hosted", false, intelligence.TaskAttributionReview, fakeModel{
		"doc:notes": {"not_sure", "", "", ""},
		"doc:x":     {"change", "kind:spec", "", ""}, // quotes nothing
	})
	store := FileStore{Dir: t.TempDir()}
	c := New(src, r, store, nil)

	rep, err := c.Run(t.Context(), "r1")
	if err != nil || rep.Items != 4 || rep.Pending != 4 {
		t.Fatalf("first run: %+v %v", rep, err)
	}
	local.work(t, r)
	rep, err = c.Run(t.Context(), "r1")
	if err != nil || rep.Escalated != 2 || rep.Pending != 2 || rep.Suggestions != 2 {
		t.Fatalf("after the on-device pass: %+v %v", rep, err)
	}
	strong.work(t, r)
	rep, err = c.Run(t.Context(), "r1")
	if err != nil || rep.Pending != 0 || rep.Suggestions != 2 || rep.NotSure != 1 || rep.Dropped != 2 || rep.Flagged != 1 {
		t.Fatalf("after the stronger pass: %+v %v", rep, err)
	}

	got, err := store.Load(t.Context(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Suggestion{}
	for _, s := range got {
		byID[s.ID] = s
	}
	if len(got) != 3 {
		t.Fatalf("want 3 stored answers, got %+v", got)
	}
	a := byID["system.summary|system:weather"]
	if a.Verdict != Change || a.Target == nil || a.Target.ID != "doc:overview" || a.Task != intelligence.TaskAttributionTriage ||
		!a.OnDevice || len(a.Evidence) != 1 || a.Evidence[0].Quote != "Weather is the forecast service" || a.Shows != "Not sure which document describes Weather." {
		t.Errorf("summary suggestion: %+v", a)
	}
	if b := byID["doc.system|doc:notes"]; b.Verdict != NotSure || b.Target != nil || b.Task != intelligence.TaskAttributionReview || b.OnDevice {
		t.Errorf("not sure must stay not sure: %+v", b)
	}
	if _, ok := byID["doc.kind|doc:x"]; ok {
		t.Errorf("a suggestion without a real quote was kept: %+v", byID["doc.kind|doc:x"])
	}
	if d := byID["doc.system|doc:old"]; d.Verdict != Change || d.Target != nil || !slices.Contains(d.Flags, FlagRemoves) || d.Note == "" {
		t.Errorf("a removal must be flagged: %+v", d)
	}
}
