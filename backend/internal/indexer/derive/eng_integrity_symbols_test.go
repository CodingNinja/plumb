package derive_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// historyExtractor serves blobs and their symbols by content id (the canned derivetest Extractor keys by path, and
// history has several blobs at one path).
type historyExtractor struct {
	mu     sync.Mutex
	blobs  map[core.ContentOID]string
	syms   map[core.ContentOID][]string
	reads  int
	parses int
}

func (x *historyExtractor) Bytes(_ context.Context, oid core.ContentOID, _ core.RepoPath) ([]byte, repo.Availability, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.reads++
	b, ok := x.blobs[oid]
	if !ok {
		return nil, repo.BlobUnavailable, nil
	}
	return []byte(b), repo.Present, nil
}

func (x *historyExtractor) Output(_ context.Context, oid core.ContentOID, _ core.RepoPath) (adapter.Output, repo.Availability, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.parses++
	if _, ok := x.blobs[oid]; !ok {
		return adapter.Output{}, repo.BlobUnavailable, nil
	}
	var out adapter.Output
	for _, n := range x.syms[oid] {
		out.Symbols = append(out.Symbols, adapter.SymbolRecord{Name: n})
	}
	return out, repo.Present, nil
}

func blobOID(t *testing.T, n int) core.ContentOID {
	t.Helper()
	o, err := core.ParseContentOID(fmt.Sprintf("%040x", 0xb10b00+n))
	storetest.NoErr(t, err, "ContentOID")
	return o
}

// symbolHistoryFixture: docs/arch.md (architecture) mentions four symbols the tip lacks. The tip commit removed the
// definition of parse_packet_v1 from src/codec.cpp (which still exists), dropped a comment naming helper_gone from
// src/use.cpp (never defined: no deletion), and deleted src/old.py, which defined legacy_flash. never_there never
// existed. Commit 0 added the files.
func symbolHistoryFixture(t *testing.T) (*derivetest.Harness, *historyExtractor) {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{})
	sym := func(target string) derivetest.LinkSpec {
		return derivetest.LinkSpec{Target: target, Kind: "symbol_mention"}
	}
	list := h.Seed(derivetest.DocSpec{Path: "docs/arch.md", Intent: "architecture", Links: []derivetest.LinkSpec{
		sym("parse_packet_v1()"), sym("never_there()"), sym("helper_gone"), sym("Flasher.legacy_flash"),
	}})
	d := list[0]
	res := make([]store.LinkResolution, 4)
	for i := range res {
		res[i] = store.LinkResolution{Link: store.LinkKey{Ordinal: i}, Status: store.LinkMissingSymbol}
	}
	h.SeedResolutions(d.Content, res...)
	path := func(p string) core.RepoPath {
		rp, err := core.ParseRepoPath(p)
		storetest.NoErr(t, err, "RepoPath")
		return rp
	}
	x := &historyExtractor{
		blobs: map[core.ContentOID]string{
			blobOID(t, 1): "Packet parse_packet_v1(const Frame &f) { return old(f); }\nPacket parse_packet(const Frame &f);\n",
			blobOID(t, 2): "Packet parse_packet(const Frame &f);\n",
			blobOID(t, 3): "// helper_gone is called below\nvoid use() {}\n",
			blobOID(t, 4): "void use() {}\n",
			blobOID(t, 5): "def legacy_flash(image):\n    pass\n",
		},
		syms: map[core.ContentOID][]string{
			blobOID(t, 1): {"parse_packet_v1", "parse_packet"}, blobOID(t, 2): {"parse_packet"},
			blobOID(t, 3): {"use"}, blobOID(t, 4): {"use"}, blobOID(t, 5): {"legacy_flash"},
		},
	}
	one := 1
	root := storetest.IdxCommit(t, 0, 0)
	tip := storetest.IdxCommit(t, 1, 0)
	tip.Files = []store.CommitFile{
		{Kind: store.FileKnowledge, FileChange: repo.FileChange{Status: repo.Modified, Path: path("docs/arch.md"), OldBlob: blobOID(t, 9), Blob: blobOID(t, 10)}},
		{Kind: store.FileSource, FileChange: repo.FileChange{Status: repo.Modified, Path: path("src/codec.cpp"), OldBlob: blobOID(t, 1), Blob: blobOID(t, 2), LinesDeleted: &one}},
		{Kind: store.FileSource, FileChange: repo.FileChange{Status: repo.Modified, Path: path("src/use.cpp"), OldBlob: blobOID(t, 3), Blob: blobOID(t, 4), LinesDeleted: &one}},
		{Kind: store.FileSource, FileChange: repo.FileChange{Status: repo.Deleted, Path: path("src/old.py"), OldBlob: blobOID(t, 5)}},
	}
	h.SeedCommit(&root)
	h.SeedCommit(&tip)
	return h, x
}

func runSymbolHistory(t *testing.T, h *derivetest.Harness, x *historyExtractor, memo *derive.SymbolHistory) []engine.Candidate {
	t.Helper()
	spec := integrityEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.Extractor = x
	env.SymbolHistory = memo
	storetest.NoErr(t, integrityEngineOf(t).Run(t.Context(), env), "Run")
	var out []engine.Candidate
	for _, c := range h.Candidates() {
		if c.Rule == integrity.RuleMissingReference {
			out = append(out, c)
		}
	}
	return out
}

func TestIntegritySymbolHistory(t *testing.T) {
	h, x := symbolHistoryFixture(t)
	got := runSymbolHistory(t, h, x, nil)
	tip := storetest.IdxOID(t, 1).String()[:7]
	var lines []int
	for i := range got {
		c := &got[i]
		lines = append(lines, c.Subject.Line)
		if c.Severity != engine.High || !strings.Contains(c.FixPrompt, "which was deleted in "+tip) {
			t.Errorf("line %d: severity %s, fix prompt %q (want high, deleted in %s)", c.Subject.Line, c.Severity, c.FixPrompt, tip)
		}
	}
	// parse_packet_v1() (line 1) and Flasher.legacy_flash (line 4, by its last part) were deleted; never_there never
	// existed and helper_gone was only ever a comment.
	if fmt.Sprint(lines) != "[1 4]" {
		t.Errorf("missing_reference lines = %v, want [1 4]", lines)
	}
}

func TestIntegritySymbolHistoryIsRemembered(t *testing.T) {
	h, x := symbolHistoryFixture(t)
	memo := derive.NewSymbolHistory()
	first := runSymbolHistory(t, h, x, memo)
	reads, parses := x.reads, x.parses
	if reads == 0 || len(first) != 2 {
		t.Fatalf("first run: %d findings, %d reads", len(first), reads)
	}
	h2, _ := symbolHistoryFixture(t)
	second := runSymbolHistory(t, h2, x, memo)
	if x.reads != reads || x.parses != parses {
		t.Errorf("second run at the same tip read %d blobs and parsed %d, want none", x.reads-reads, x.parses-parses)
	}
	if len(second) != len(first) {
		t.Errorf("second run: %d findings, want %d", len(second), len(first))
	}
}

func TestIntegritySymbolHistoryWithoutExtractor(t *testing.T) {
	h, _ := symbolHistoryFixture(t)
	spec := integrityEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.Extractor = nil
	storetest.NoErr(t, integrityEngineOf(t).Run(t.Context(), env), "Run")
	for _, c := range h.Candidates() {
		if c.Rule == integrity.RuleMissingReference {
			t.Errorf("no extractor, no symbol history: %+v", c.Subject)
		}
	}
}
