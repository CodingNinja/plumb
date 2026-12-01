package judge

import (
	"context"
	"strings"
	"testing"
	"time"
)

type fakeStale struct {
	calls int
	out   []Contradiction
}

func (f *fakeStale) ID() string     { return "fake" }
func (f *fakeStale) OnDevice() bool { return true }
func (f *fakeStale) Contradictions(context.Context, string, string, []ChangedCode) ([]Contradiction, error) {
	f.calls++
	return f.out, nil
}

type memStale struct{ m map[string]StaleVerdict }

func (s *memStale) Get(_ context.Context, h string) (StaleVerdict, bool, error) {
	v, ok := s.m[h]
	return v, ok, nil
}
func (s *memStale) Put(_ context.Context, v StaleVerdict) error {
	if s.m == nil {
		s.m = map[string]StaleVerdict{}
	}
	s.m[v.Hash] = v
	return nil
}

const staleDoc = "# Sync\nThe timeout is 30 seconds. Retries are logged."

var staleChanged = []ChangedCode{{Path: "sync.go", Diff: "-const timeout = 30\n+const timeout = 60"}}

func TestStaleNamesSentenceCodeAndFix(t *testing.T) {
	m := &fakeStale{out: []Contradiction{{Sentence: "The timeout is 30 seconds.", Code: "const timeout = 60", Path: "sync.go", Fix: "Say 60 seconds."}}}
	r := CheckStale(context.Background(), &memStale{}, m, false, "sync.md", staleDoc, staleChanged, time.Unix(1, 0))
	if !r.Report || len(r.Contradictions) != 1 {
		t.Fatalf("got %+v", r)
	}
	b := StaleBody(r.Contradictions)
	for _, w := range []string{"The timeout is 30 seconds.", "const timeout = 60", "Say 60 seconds."} {
		if !strings.Contains(b, w) {
			t.Errorf("body misses %q: %s", w, b)
		}
	}
}

func TestStaleSilentWhenSentencesStillHold(t *testing.T) {
	st := &memStale{}
	m := &fakeStale{}
	r := CheckStale(context.Background(), st, m, false, "sync.md", staleDoc, staleChanged, time.Unix(1, 0))
	if r.Report || !r.Judged {
		t.Fatalf("got %+v", r)
	}
	CheckStale(context.Background(), st, m, false, "sync.md", staleDoc, staleChanged, time.Unix(2, 0))
	if m.calls != 1 {
		t.Errorf("asked %d times, want once", m.calls)
	}
}

func TestStaleDropsInventedQuotes(t *testing.T) {
	m := &fakeStale{out: []Contradiction{
		{Sentence: "Not in the document.", Code: "const timeout = 60", Fix: "x"},
		{Sentence: "The timeout is 30 seconds.", Code: "not in the diff", Fix: "x"},
	}}
	r := CheckStale(context.Background(), &memStale{}, m, false, "sync.md", staleDoc, staleChanged, time.Unix(1, 0))
	if r.Report {
		t.Fatalf("got %+v", r)
	}
}

func TestStaleNoModelIsNotJudged(t *testing.T) {
	r := CheckStale(context.Background(), &memStale{}, nil, false, "sync.md", staleDoc, staleChanged, time.Unix(1, 0))
	if r.Report || r.Judged {
		t.Fatalf("got %+v", r)
	}
}
