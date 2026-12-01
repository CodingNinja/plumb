package query

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

type errDecisions struct{ store.DecisionReader }

func (errDecisions) PriorCorpus(context.Context, store.SnapshotKey) (store.PriorCorpus, error) {
	return store.PriorCorpus{}, errors.New("boom")
}

func TestCheckPriorReaderErrorWrapped(t *testing.T) {
	_, err := checkPrior(context.Background(), errDecisions{}, store.SnapshotKey{}, "use Redis", nil)
	if err == nil || !strings.Contains(err.Error(), "prior corpus") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckPriorBlankTextSkipsReader(t *testing.T) {
	// errDecisions would fail if consulted.
	for _, s := range []string{"", "  \n\t"} {
		got, err := checkPrior(context.Background(), errDecisions{}, store.SnapshotKey{}, s, nil)
		if err != nil || got != nil {
			t.Fatalf("%q: %+v, %v", s, got, err)
		}
	}
}

func TestCheckPriorEmptyCorpus(t *testing.T) {
	got, err := checkPrior(context.Background(), fakeDecisions{}, store.SnapshotKey{}, "use Redis for rate limiting", nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestCheckPriorIdeaMatch(t *testing.T) {
	r := fakeDecisions{c: store.PriorCorpus{Ideas: []store.IdeaRecord{{
		Key: "idea:cdn", Title: "Edge caching CDN", Summary: "cache pages at the edge CDN", Status: store.IdeaAbandoned,
		WhyNot: "no CDN contract", RevisitWhen: "a CDN contract exists", SourceLine: 12,
	}}}}
	got, err := checkPrior(context.Background(), r, store.SnapshotKey{}, "edge caching CDN for pages", nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	m := got[0]
	if m.Kind != "idea" || m.Status != string(store.IdeaAbandoned) || m.Reasoning != "no CDN contract" || m.RevisitWhen != "a CDN contract exists" {
		t.Errorf("match = %+v", m)
	}
	if len(m.Sources) != 1 || m.Sources[0].Line != 12 || m.Sources[0].Commit != "" {
		t.Errorf("sources = %+v", m.Sources)
	}
	if m.MatchBasis != "lexical + semantic similarity (not an AI verdict)" {
		t.Errorf("basis %q", m.MatchBasis)
	}
}

func TestCheckPriorDecisionFields(t *testing.T) {
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	r := fakeDecisions{c: store.PriorCorpus{Decisions: []store.DecisionRecord{{
		Key: "adr:0003", Title: "Adopt GraphQL", Status: store.DecisionRejected, Rationale: "REST is simpler",
		SourcePath: "docs/adr/0003.md", SourceLine: 4, DecidedAt: when,
		Options: []store.DecisionOption{{Title: "GraphQL", Outcome: store.OptionRejected, Reason: "tooling cost"}},
	}}}}
	got, err := checkPrior(context.Background(), r, store.SnapshotKey{}, "Adopt GraphQL", nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	m := got[0]
	if m.Kind != "decision" || m.Reasoning != "REST is simpler" || m.Status != string(store.DecisionRejected) {
		t.Errorf("match = %+v", m)
	}
	if len(m.Sources) != 1 || m.Sources[0].Path != "docs/adr/0003.md" || m.Sources[0].Line != 4 || !m.Sources[0].Date.Equal(when) || m.Sources[0].Commit != "" {
		t.Errorf("sources = %+v", m.Sources)
	}
	if len(m.Alternatives) != 1 || m.Alternatives[0].Reason != "tooling cost" {
		t.Errorf("alternatives = %+v", m.Alternatives)
	}
}

func TestCheckPriorDuplicateKeysAndBound(t *testing.T) {
	var ds []store.DecisionRecord
	for _, k := range []string{"adr:5", "adr:4", "adr:3", "adr:2", "adr:1", "adr:1"} {
		ds = append(ds, store.DecisionRecord{Key: k, Title: "queue broker kafka", Status: store.DecisionRejected})
	}
	// An idea sharing a decision's key is ignored.
	r := fakeDecisions{c: store.PriorCorpus{Decisions: ds, Ideas: []store.IdeaRecord{{Key: "adr:1", Title: "queue broker kafka"}}}}
	got, err := checkPrior(context.Background(), r, store.SnapshotKey{}, "queue broker kafka", nil)
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	for i, k := range []string{"adr:1", "adr:2", "adr:3"} {
		if got[i].Key != k || got[i].Kind != "decision" {
			t.Errorf("got[%d] = %+v, want %s", i, got[i], k)
		}
	}
}

func TestCommitStrAndFirstNonEmpty(t *testing.T) {
	if commitStr(core.ObjectID{}) != "" {
		t.Error("zero commit should be empty")
	}
	if firstNonEmpty("", "", "x", "y") != "x" || firstNonEmpty() != "" {
		t.Error("firstNonEmpty")
	}
}
