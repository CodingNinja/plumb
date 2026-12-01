package query

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/storetest"
)

type fakeOutputs struct {
	outs  map[core.ContentOID]adapter.Output
	avail map[core.ContentOID]repo.Availability
	calls int
}

func (f *fakeOutputs) Output(_ context.Context, oid core.ContentOID, _ core.RepoPath) (adapter.Output, repo.Availability, error) {
	f.calls++
	if a, ok := f.avail[oid]; ok {
		return adapter.Output{}, a, nil
	}
	return f.outs[oid], repo.Present, nil
}

type nilSource struct{ repo.Source }

func newChangeService(t *testing.T) *Service {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	f, err := files.Open(t.Context(), files.Layout{Base: t.TempDir()}, files.Deps{Clock: clk})
	storetest.NoErr(t, err, "files.Open")
	t.Cleanup(func() { _ = f.Close() })
	s, err := New(Deps{RepoID: ids.NewV7(clk, rand.Reader).New(), Files: f, Source: nilSource{}, Clock: clk})
	storetest.NoErr(t, err, "query.New")
	return s
}

func oidOf(s string) core.ContentOID { return core.HashBlob(core.HashSHA1, []byte(s)) }

func out(sig, text string) adapter.Output {
	return adapter.Output{
		Sections: []adapter.SectionRecord{{Ordinal: 0, Level: 2, Heading: "A", Anchor: "a", Path: "A", WordCount: 5, BodySHA256: sig}},
		Claims:   []adapter.ClaimCandidate{{MaskedText: "rate is N Hz", ValueSignature: sig, Text: text}},
	}
}

func TestChangeReportCachesAndIsDeterministic(t *testing.T) {
	s := newChangeService(t)
	o, n := oidOf("old"), oidOf("new")
	src := &fakeOutputs{outs: map[core.ContentOID]adapter.Output{o: out("10", "rate is 10 Hz"), n: out("20", "rate is 20 Hz")}}
	req := &ChangeReportRequest{Old: o, New: n, Path: apath, Outputs: src}

	first, err := s.ChangeReport(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Cached {
		t.Fatal("first call must be a miss")
	}
	if first.Report.Counts.ClaimsChanged != 1 {
		t.Fatalf("counts = %+v", first.Report.Counts)
	}
	calls := src.calls
	second, err := s.ChangeReport(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Cached || src.calls != calls {
		t.Fatalf("second call must hit the cache without reading outputs: cached=%v calls=%d->%d", second.Cached, calls, src.calls)
	}
	if string(first.JSON) != string(second.JSON) || first.Report.Headline != second.Report.Headline {
		t.Fatal("cached report differs from computed one")
	}
	// A different pair misses.
	other, err := s.ChangeReport(t.Context(), &ChangeReportRequest{Old: n, New: o, Path: apath, Outputs: src})
	if err != nil || other.Cached {
		t.Fatalf("reverse pair: cached=%v err=%v", other.Cached, err)
	}
}

func TestChangeReportErrors(t *testing.T) {
	s := newChangeService(t)
	o, n := oidOf("old"), oidOf("new")
	src := &fakeOutputs{outs: map[core.ContentOID]adapter.Output{o: out("1", "x")},
		avail: map[core.ContentOID]repo.Availability{n: repo.BlobUnavailable}}
	if _, err := s.ChangeReport(t.Context(), &ChangeReportRequest{Old: o, New: n, Path: apath}); err == nil {
		t.Error("missing output source must fail")
	}
	if _, err := s.ChangeReport(t.Context(), &ChangeReportRequest{Old: core.ContentOID{}, New: n, Outputs: src}); err == nil {
		t.Error("zero oid must fail")
	}
	_, err := s.ChangeReport(t.Context(), &ChangeReportRequest{Old: o, New: n, Path: apath, Outputs: src})
	if !errors.Is(err, ErrContentUnavailable) {
		t.Fatalf("err = %v, want ErrContentUnavailable", err)
	}
	// Nothing was cached: once available it computes.
	delete(src.avail, n)
	src.outs[n] = out("2", "y")
	r, err := s.ChangeReport(t.Context(), &ChangeReportRequest{Old: o, New: n, Path: apath, Outputs: src})
	if err != nil || r.Cached {
		t.Fatalf("after unavailable: cached=%v err=%v", r.Cached, err)
	}
}

var apath = func() core.RepoPath { p, _ := core.ParseRepoPath("a.md"); return p }()
