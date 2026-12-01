package content

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// fakeAdapter returns a hand-built Output derived from the bytes it is given.
type fakeAdapter struct {
	id       contract.ID
	version  atomic.Int64
	facts    bool
	calls    atomic.Int64
	failOn   string // a path suffix whose extraction fails
	panicOn  string
	slowOn   string // a path suffix whose extraction waits for the context
	mu       sync.Mutex
	inputs   []contract.Input
	order    []string
	blockFor chan struct{} // when set, Extract waits for it or the context
	started  chan struct{}
}

func newFake(id contract.ID, facts bool) *fakeAdapter {
	a := &fakeAdapter{id: id, facts: facts}
	a.version.Store(1)
	return a
}

func (a *fakeAdapter) ID() contract.ID { return a.id }
func (a *fakeAdapter) Version() int    { return int(a.version.Load()) }
func (a *fakeAdapter) Match(core.RepoPath, contract.Sniff) (int, bool) {
	return 1, true
}

func (a *fakeAdapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	a.calls.Add(1)
	a.mu.Lock()
	a.inputs = append(a.inputs, in)
	a.order = append(a.order, in.Path.String())
	a.mu.Unlock()
	if a.started != nil {
		select {
		case a.started <- struct{}{}:
		default:
		}
	}
	if a.blockFor != nil {
		select {
		case <-a.blockFor:
		case <-ctx.Done():
			return contract.Output{}, ctx.Err()
		}
	}
	p := in.Path.String()
	if a.slowOn != "" && strings.HasSuffix(p, a.slowOn) {
		<-ctx.Done()
		return contract.Output{}, ctx.Err()
	}
	if a.failOn != "" && strings.HasSuffix(p, a.failOn) {
		return contract.Output{}, errors.New("fake failure")
	}
	if a.panicOn != "" && strings.HasSuffix(p, a.panicOn) {
		panic("fake panic")
	}
	title, _, _ := strings.Cut(string(in.Bytes), "\n")
	out := contract.Output{
		Content: contract.Content{
			ByteSize: len(in.Bytes), LineCount: strings.Count(string(in.Bytes), "\n") + 1, Title: strings.TrimSpace(title),
			TitleSource: doc.TitleFromH1, NormalizedSHA256: strings.Repeat("a", 64),
		},
		Sections: []contract.SectionRecord{
			{Ordinal: 0, Parent: doc.NoSection, Level: 1, Heading: "A", Anchor: "a", Range: doc.SourceRange{StartLine: 1, EndLine: 2}},
			{Ordinal: 1, Parent: 0, Level: 2, Heading: "B", Anchor: "b", Range: doc.SourceRange{StartLine: 3, EndLine: 4}},
		},
		Links: []contract.LinkRecord{
			{Kind: doc.LinkInline, SectionOrdinal: 0, Raw: "[x](x.md)", Destination: "x.md", TargetPath: "x.md"},
			{Kind: doc.LinkInline, SectionOrdinal: doc.NoSection, Raw: "[y](y.md)", Destination: "y.md", TargetPath: "y.md"},
			{Kind: doc.LinkURLMention, SectionOrdinal: 1, Raw: "https://e.x", IsExternal: true},
		},
	}
	if a.facts {
		out.Facts = []contract.Fact{{Key: "kind", Value: p, Line: 1, RuleID: "fake"}, {Key: "kind", Value: "dup", Line: 2, RuleID: "fake"}}
	}
	return out, nil
}

// fakeSelector sends manifests to the facts adapter and everything else to the main one.
type fakeSelector struct {
	main, manifest *fakeAdapter
	none           map[string]bool // path suffixes no adapter handles
}

func (s *fakeSelector) Select(p core.RepoPath, _ []byte) (contract.Adapter, bool) {
	name := p.String()
	for suffix := range s.none {
		if strings.HasSuffix(name, suffix) {
			return nil, false
		}
	}
	if name == "Makefile" || name == "Package.swift" || name == ".nvmrc" {
		return s.manifest, true
	}
	return s.main, true
}

func (s *fakeSelector) Versions() map[contract.ID]int {
	return map[contract.ID]int{s.main.id: s.main.Version(), s.manifest.id: s.manifest.Version()}
}

func (s *fakeSelector) ProducesFacts(id contract.ID) bool { return id == s.manifest.id }

var _ FactSelector = (*fakeSelector)(nil)

func mustPath(t testing.TB, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
