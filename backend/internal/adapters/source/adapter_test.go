package source_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/source"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
	srccontract "plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/source/treesitter"
)

func repoPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func extract(t *testing.T, path, src string) contract.Output {
	t.Helper()
	out, err := source.Adapter{}.Extract(context.Background(), contract.Input{Path: repoPath(t, path), Bytes: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMatch(t *testing.T) {
	t.Parallel()
	for p, want := range map[string]bool{
		"Sources/Trim.swift": true, "web/app.tsx": true, "app/Main.kt": true, "scripts/build.sh": true,
		"config.json": false, "config.yaml": false, "Cargo.toml": false, "README.md": false, "Makefile": false,
	} {
		score, ok := source.Adapter{}.Match(repoPath(t, p), nil)
		if ok != want || (ok && score != source.MatchScore) {
			t.Errorf("Match(%q) = %d, %v; want %v", p, score, ok, want)
		}
	}
}

func TestExtractorChoice(t *testing.T) {
	t.Parallel()
	hasTS := len(treesitter.All()) > 0
	swift := extract(t, "Sources/Trim.swift", "struct TrimFilter {\n    func apply(_ x: Int) -> Int { x }\n}\n")
	if swift.SourceParse == nil || swift.SourceParse.Language != srccontract.Swift {
		t.Fatalf("source parse = %+v", swift.SourceParse)
	}
	if hasTS {
		if !strings.HasPrefix(swift.SourceParse.Extractor, "ts:swift@") || swift.SourceParse.Partial {
			t.Errorf("cgo build: Swift parse = %+v, want a complete tree-sitter parse", swift.SourceParse)
		}
	} else if swift.SourceParse.Extractor != "heuristic@1" || !swift.SourceParse.Partial {
		t.Errorf("no cgo: Swift parse = %+v, want the partial heuristic parse", swift.SourceParse)
	}
	kotlin := extract(t, "app/Main.kt", "class Engine {\n    fun start() {}\n}\n")
	if kotlin.SourceParse.Extractor != "heuristic@1" || !kotlin.SourceParse.Partial {
		t.Errorf("Kotlin parse = %+v, want the partial heuristic parse in every build", kotlin.SourceParse)
	}
	for _, out := range []contract.Output{swift, kotlin} {
		if len(out.Symbols) != out.SourceParse.SymbolCount || len(out.Symbols) < 2 {
			t.Errorf("symbols %d, count %d", len(out.Symbols), out.SourceParse.SymbolCount)
		}
		ref, err := contract.ParseRef(out.SourceParse.Extractor)
		if err != nil || len(out.Extractors) != 1 || out.Extractors[0] != ref {
			t.Errorf("extractors %v for %q (%v)", out.Extractors, out.SourceParse.Extractor, err)
		}
		if out.Content.ParseStatus != doc.ParseComplete || out.Content.TitleSource != doc.TitleFromFilename {
			t.Errorf("content = %+v", out.Content)
		}
	}
}

func TestRangesAreOverOriginalBytes(t *testing.T) {
	t.Parallel()
	src := "\xef\xbb\xbfpackage x\r\n\r\nfunc Frame() {}\r\n"
	out := extract(t, "x/frame.go", src)
	if len(out.Symbols) != 1 {
		t.Fatalf("symbols = %+v", out.Symbols)
	}
	r := out.Symbols[0].Range
	if got := src[r.StartByte:r.EndByte]; got != "func Frame() {}" || r.StartLine != 3 {
		t.Errorf("range %+v covers %q", r, got)
	}
	if out.Content.Encoding != doc.EncodingUTF8BOM || out.Content.LineEndings != doc.LineEndingsCRLF || out.Content.LineCount != 4 {
		t.Errorf("content = %+v", out.Content)
	}
}

func TestSourceOnlyAndUnknown(t *testing.T) {
	t.Parallel()
	big := extract(t, "gen/big.go", "package x\n"+strings.Repeat("// pad\n", text.SourceOnlyThreshold/7+1))
	if big.Content.ParseStatus != doc.ParseSourceOnly || big.SourceParse != nil || big.Symbols == nil || len(big.Symbols) != 0 {
		t.Errorf("big file: status %q, parse %+v", big.Content.ParseStatus, big.SourceParse)
	}
	other := extract(t, "notes.txt", "hello\n")
	if other.SourceParse != nil || other.Symbols == nil || other.Edges == nil {
		t.Errorf("unknown language output = %+v", other)
	}
}

func TestMalformedIsPartialNotAnError(t *testing.T) {
	t.Parallel()
	out := extract(t, "x/a.go", "package x\n\nfunc Good() {}\n\nfunc Broken( {{{\n")
	if out.SourceParse == nil || !out.SourceParse.Partial {
		t.Errorf("source parse = %+v, want partial", out.SourceParse)
	}
}

func TestCancelledAndIdentity(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (source.Adapter{}).Extract(ctx, contract.Input{Path: repoPath(t, "a.go"), Bytes: []byte("package a\n")}); err == nil {
		t.Error("cancelled context gave no error")
	}
	a := source.Adapter{}
	if a.ID() != contract.Source || a.Version() < 1 {
		t.Errorf("identity %q@%d", a.ID(), a.Version())
	}
	for _, r := range a.Embedded() {
		if err := r.Validate(); err != nil {
			t.Error(err)
		}
	}
}

func TestDeterministic(t *testing.T) {
	t.Parallel()
	src := "class A {\n  func b() {}\n}\n"
	a, b := extract(t, "A.swift", src), extract(t, "A.swift", src)
	if len(a.Symbols) != len(b.Symbols) {
		t.Fatal("symbol counts differ")
	}
	for i := range a.Symbols {
		if a.Symbols[i].QualifiedName != b.Symbols[i].QualifiedName || a.Symbols[i].BodyHash != b.Symbols[i].BodyHash {
			t.Errorf("symbol %d differs", i)
		}
	}
}

func TestCommentPass(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("testdata", "TrimGovernor.swift"))
	if err != nil {
		t.Fatal(err)
	}
	out := extract(t, "Sources/TrimGovernor.swift", string(src))
	byKey := map[string]contract.DecisionRecord{}
	for _, d := range out.Decisions {
		byKey[d.Key] = d
	}
	d, ok := byKey["comment:Sources/TrimGovernor.swift#poll-the-trim-sensor-at-50-hz-because-the-bus-saturates-abov"]
	if !ok || d.Basis != doc.BasisObserved || d.SourceKind != contract.DecisionFromCodeComment || d.SourceRange.StartLine != 3 {
		t.Errorf("DECISION: comment not found: %+v", out.Decisions)
	}
	if len(out.Decisions) != 2 || out.Decisions[1].Basis != doc.BasisInferred {
		t.Errorf("want the DECISION and WHY candidates, got %d", len(out.Decisions))
	}
	if len(out.Ideas) != 2 || out.Ideas[0].Status != contract.IdeaDeferred || out.Ideas[0].RevisitCondition != "until the bus v2 lands" ||
		out.Ideas[1].Status != contract.IdeaOpenQuestion {
		t.Errorf("ideas %+v", out.Ideas)
	}
	var documented bool
	for i := range out.Symbols {
		documented = documented || (out.Symbols[i].Name == "TrimActuator" && strings.Contains(out.Symbols[i].DocComment, "Drives the trim motor"))
	}
	if !documented {
		t.Error("the doc comment is not on TrimActuator")
	}
	for _, id := range []string{"rule:decision-comment@1", "rule:todo-comment@1", "rule:why-comment@1"} {
		ref, _ := contract.ParseRef(id)
		if !slices.Contains(out.Extractors, ref) {
			t.Errorf("extractors %v lack %s", out.Extractors, id)
		}
	}
	for _, e := range (source.Adapter{}).Embedded() {
		if e.Name == "rule:todo-comment" {
			return
		}
	}
	t.Error("Embedded lacks the comment rules")
}
