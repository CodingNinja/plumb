package tests_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/source"
	"plumb.app/backend/internal/adapters/tests"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	srccontract "plumb.app/backend/internal/source/contract"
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
	out, err := tests.Adapter{}.Extract(context.Background(), contract.Input{Path: repoPath(t, path), Bytes: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMatch(t *testing.T) {
	t.Parallel()
	for p, want := range map[string]bool{
		"Tests/EngineTrimTests/TrimActuatorTests.swift": true,
		"Sources/EngineTrim/TrimActuator.swift":         false,
		"tools/test_gen.py":                             true,
		"tools/gen.py":                                  false,
		"web/trim.test.ts":                              true,
		"web/trim.spec.tsx":                             true,
		"test/can_spec.ts":                              true,
		"web/__tests__/util.js":                         true,
		"web/trim.ts":                                   false,
		"internal/x/frame_test.go":                      true,
		"internal/x/frame.go":                           false,
		"tests/it.rs":                                   true,
		"src/lib.rs":                                    false,
		"src/trim/trim_control_test.cpp":                true,
		"src/trim/trim_control.cpp":                     false,
		"src/test/FrameTest.java":                       true,
		"src/main/Frame.java":                           false,
		"spec/frame_spec.rb":                            true,
		"README.md":                                     false,
		"config/test_settings.yaml":                     false,
	} {
		_, ok := tests.Adapter{}.Match(repoPath(t, p), nil)
		if ok != want {
			t.Errorf("Match(%q) = %v, want %v", p, ok, want)
		}
	}
}

func TestOutranksSource(t *testing.T) {
	t.Parallel()
	p := repoPath(t, "internal/x/frame_test.go")
	ts, _ := tests.Adapter{}.Match(p, nil)
	ss, ok := source.Adapter{}.Match(p, nil)
	if !ok || ts <= ss {
		t.Errorf("tests score %d, source score %d: tests must win on a test path", ts, ss)
	}
}

type want struct {
	path  string
	src   string
	tests []string // qualified names of kind test
	other []string // ordinary symbols that must stay
	edges []string // "<src kind>:<src id suffix>-><dst name>"; "file->X" for the file edge
}

func TestExtractLanguages(t *testing.T) {
	t.Parallel()
	cases := map[string]want{
		"swift": {
			path: "Tests/EngineTrimTests/TrimActuatorTests.swift",
			src: `import XCTest
@testable import EngineTrim

final class TrimActuatorTests: XCTestCase {
    func testClampStaysInsideTheLimit() {
        XCTAssertEqual(TrimActuator().clamp(100), 10)
    }

    func helper() -> Int { 1 }
}
`,
			tests: []string{"TrimActuatorTests.testClampStaysInsideTheLimit"},
			other: []string{"TrimActuatorTests", "TrimActuatorTests.helper"},
			edges: []string{"file->TrimActuator"},
		},
		"go": {
			path: "internal/x/frame_test.go",
			src: `package x

import "testing"

func TestDecode_Short(t *testing.T) {}

func TestEncode(t *testing.T) {}

func helper() {}
`,
			tests: []string{"TestDecode_Short", "TestEncode"},
			other: []string{"helper"},
			edges: []string{"file->frame", "TestDecode_Short->Decode", "TestEncode->Encode"},
		},
		"python": {
			path: "tools/test_gen.py",
			src: `import unittest

def test_render_page():
    assert True

class TestGen(unittest.TestCase):
    def test_roundtrip(self):
        pass

def helper():
    pass
`,
			tests: []string{"test_render_page", "TestGen.test_roundtrip"},
			other: []string{"helper", "TestGen"},
			edges: []string{"file->gen", "test_render_page->render_page", "TestGen.test_roundtrip->roundtrip"},
		},
		"rust": {
			path: "tests/frame.rs",
			src: `#[test]
fn test_decode() {}

#[tokio::test]
async fn encodes() {}

fn helper() {}
`,
			tests: []string{"test_decode", "encodes"},
			other: []string{"helper"},
			edges: []string{"file->frame", "test_decode->decode"},
		},
		"java": {
			path: "src/test/FrameTest.java",
			src: `public class FrameTest {
    @Test
    public void decodesShortFrames() {}

    public void helper() {}
}
`,
			tests: []string{"FrameTest.decodesShortFrames"},
			other: []string{"FrameTest", "FrameTest.helper"},
			edges: []string{"file->Frame"},
		},
		"typescript": {
			path: "web/trim.test.ts",
			src: `import { TrimFilter } from "./trim";

describe("TrimFilter", () => {
  it("clamps the input", () => {});
  describe("limits", () => {
    test("rejects zero", () => {});
  });
});

it("works standalone", () => {});
`,
			tests: []string{"TrimFilter > clamps the input", "TrimFilter > limits > rejects zero", "works standalone"},
			edges: []string{"file->trim", "TrimFilter > clamps the input->TrimFilter", "TrimFilter > limits > rejects zero->TrimFilter"},
		},
		"cpp": {
			path: "src/trim/trim_control_test.cpp",
			src: `#include "trim_control.h"

TEST_CASE("computeTrim moves one step toward the target") {
    REQUIRE(trim::computeTrim(5, 0) == 1);
}

TEST(FilterTest, Clamps) {}
`,
			tests: []string{"computeTrim moves one step toward the target", "FilterTest.Clamps"},
			edges: []string{"file->trim_control", "computeTrim moves one step toward the target->computeTrim", "FilterTest.Clamps->Filter"},
		},
		"ruby": {
			path: "spec/frame_spec.rb",
			src: `RSpec.describe Frame do
  it "decodes" do
  end
end
`,
			tests: []string{"Frame > decodes"},
			edges: []string{"file->frame", "Frame > decodes->Frame"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out := extract(t, c.path, c.src)
			var gotTests, gotAll []string
			for _, s := range out.Symbols {
				gotAll = append(gotAll, s.QualifiedName)
				if s.Kind == srccontract.SymbolTest {
					gotTests = append(gotTests, s.QualifiedName)
				}
				if err := s.Kind.Validate(); err != nil {
					t.Error(err)
				}
				if s.Range.StartLine < 1 || s.Range.EndLine < s.Range.StartLine {
					t.Errorf("%s: range %+v", s.QualifiedName, s.Range)
				}
			}
			if !slices.Equal(gotTests, c.tests) {
				t.Errorf("test symbols = %q, want %q (all: %q)", gotTests, c.tests, gotAll)
			}
			for _, o := range c.other {
				if !slices.Contains(gotAll, o) {
					t.Errorf("ordinary symbol %q lost (all: %q)", o, gotAll)
				}
			}
			var gotEdges []string
			for _, e := range out.Edges {
				if e.Type != contract.EdgeTests || e.Dst.Kind != contract.NodeSymbol || e.Tier != contract.TierStructural || e.RuleID == "" {
					t.Errorf("edge %+v", e)
				}
				src := "file"
				if e.Src.Kind == contract.NodeTest {
					src = strings.TrimPrefix(e.Src.ID, c.path+"::")
					if i := strings.IndexByte(src, '#'); i >= 0 {
						src = src[:i]
					}
				} else if e.Src.Kind != contract.NodeFile || e.Src.ID != contract.SelfID {
					t.Errorf("edge source %+v", e.Src)
				}
				gotEdges = append(gotEdges, src+"->"+e.Dst.ID)
			}
			if !slices.Equal(gotEdges, c.edges) {
				t.Errorf("edges = %q, want %q", gotEdges, c.edges)
			}
			if sp := out.SourceParse; sp == nil || sp.SymbolCount != len(out.Symbols) || sp.Extractor == "" {
				t.Errorf("source parse = %+v", sp)
			}
			if !slices.IsSortedFunc(out.Symbols, func(a, b srccontract.Symbol) int { return a.Range.Compare(b.Range) }) {
				t.Errorf("symbols not in source order: %q", gotAll)
			}
		})
	}
}

func TestRangesAreOverOriginalBytes(t *testing.T) {
	t.Parallel()
	src := "\xef\xbb\xbfdescribe('Frame', () => {\r\n  it('decodes', () => {});\r\n});\r\n"
	out := extract(t, "web/frame.test.js", src)
	if len(out.Symbols) != 1 {
		t.Fatalf("symbols = %+v", out.Symbols)
	}
	r := out.Symbols[0].Range
	if got := src[r.StartByte:r.EndByte]; !strings.HasPrefix(got, "it('decodes'") || r.StartLine != 2 || r.Col != 3 {
		t.Errorf("range %+v covers %q", r, got)
	}
	if out.Content.LineEndings != doc.LineEndingsCRLF || out.Content.Encoding != doc.EncodingUTF8BOM {
		t.Errorf("content = %+v", out.Content)
	}
}

func TestDuplicateTitlesStayUnique(t *testing.T) {
	t.Parallel()
	out := extract(t, "web/a.test.ts", "it('x', () => {});\nit('x', () => {});\n")
	var names []string
	for _, s := range out.Symbols {
		names = append(names, s.QualifiedName)
	}
	if !slices.Equal(names, []string{"x", "x #2"}) {
		t.Errorf("names = %q", names)
	}
}

func TestDeterministicAndEmpty(t *testing.T) {
	t.Parallel()
	a := extract(t, "internal/x/frame_test.go", "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	b := extract(t, "internal/x/frame_test.go", "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	if len(a.Symbols) != len(b.Symbols) || len(a.Edges) != len(b.Edges) {
		t.Error("not deterministic")
	}
	empty := extract(t, "internal/x/empty_test.go", "")
	if len(empty.Symbols) != 0 || empty.Symbols == nil || empty.Edges == nil || empty.SourceParse == nil {
		t.Errorf("empty = %+v", empty)
	}
}

func TestCancelled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := tests.Adapter{}.Extract(ctx, contract.Input{Path: repoPath(t, "a_test.go"), Bytes: []byte("package a\n")})
	if err == nil {
		t.Error("cancelled context gave no error")
	}
}

func TestEmbeddedAndIdentity(t *testing.T) {
	t.Parallel()
	a := tests.Adapter{}
	if a.ID() != contract.Tests || a.Version() < 1 {
		t.Errorf("identity %q@%d", a.ID(), a.Version())
	}
	for _, r := range a.Embedded() {
		if err := r.Validate(); err != nil {
			t.Error(err)
		}
	}
}

func TestCommentPass(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("testdata", "TrimActuatorTests.swift"))
	if err != nil {
		t.Fatal(err)
	}
	out := extract(t, "Tests/TrimActuatorTests.swift", string(src))
	if len(out.Ideas) != 1 || out.Ideas[0].Status != contract.IdeaDeferred || out.Ideas[0].Extractor != "rule:todo-comment@1" ||
		out.Ideas[0].RevisitCondition != "revisit when the driver supports interrupts" {
		t.Errorf("ideas %+v", out.Ideas)
	}
	if !slices.ContainsFunc(tests.Adapter{}.Embedded(), func(r contract.Ref) bool { return r.Name == "rule:todo-comment" }) {
		t.Error("Embedded lacks the comment rules")
	}
}
