package contract_test

import (
	"errors"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/source/contract"
)

func TestLanguageTable(t *testing.T) {
	t.Parallel()
	cases := map[string]contract.Language{
		"Sources/App/main.swift": contract.Swift,
		"web/app.ts":             contract.TypeScript,
		"web/App.TSX":            contract.TSX,
		"web/index.mjs":          contract.JavaScript,
		"tools/gen.py":           contract.Python,
		"cmd/plumbd/main.go":     contract.Go,
		"src/lib.rs":             contract.Rust,
		"include/can.h":          contract.C,
		"src/frame.cpp":          contract.CPP,
		"app/Main.kt":            contract.Kotlin,
		"scripts/build.sh":       contract.Bash,
	}
	for path, want := range cases {
		p, err := core.ParseRepoPath(path)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := contract.LanguageOf(p)
		if !ok || got != want {
			t.Errorf("LanguageOf(%s) = %q, %v; want %q", path, got, ok, want)
		}
	}
	for _, path := range []string{"README.md", "Makefile", "config.yaml"} {
		p, err := core.ParseRepoPath(path)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := contract.LanguageOf(p); ok {
			t.Errorf("LanguageOf(%s) = %q, want none", path, got)
		}
	}
}

func TestSixFamiliesAndUniqueExtensions(t *testing.T) {
	t.Parallel()
	covered := map[contract.Family]bool{}
	seen := map[string]contract.Language{}
	for _, row := range contract.Languages() {
		if err := row.Language.Validate(); err != nil {
			t.Error(err)
		}
		if row.Language.Family() != row.Family || row.Language.HasGrammar() != (row.Family != contract.NoFamily) {
			t.Errorf("%s: Family/HasGrammar disagree with the table", row.Language)
		}
		covered[row.Family] = true
		for _, ext := range row.Extensions {
			if prev, dup := seen[ext]; dup {
				t.Errorf("extension %s maps to both %s and %s", ext, prev, row.Language)
			}
			seen[ext] = row.Language
		}
	}
	for _, f := range contract.Families() {
		if !covered[f] {
			t.Errorf("family %s has no language", f)
		}
	}
	if len(contract.Families()) != 6 {
		t.Errorf("%d families, want the 6 v1 families", len(contract.Families()))
	}
	if !covered[contract.NoFamily] {
		t.Errorf("no heuristic-only language in the table")
	}
	if err := contract.Language("cobol").Validate(); !errors.Is(err, doc.ErrInvalid) {
		t.Errorf("Validate(cobol) = %v, want ErrInvalid", err)
	}
}

func TestSymbolKey(t *testing.T) {
	t.Parallel()
	p, err := core.ParseRepoPath("Sources/Can/Frame.swift")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := contract.SymbolKey(p, "CanFrame.decode", "0123456789abcdef", false), "Sources/Can/Frame.swift::CanFrame.decode"; got != want {
		t.Errorf("SymbolKey unique = %q, want %q", got, want)
	}
	if got, want := contract.SymbolKey(p, "CanFrame.decode", "0123456789abcdef", true), "Sources/Can/Frame.swift::CanFrame.decode#01234567"; got != want {
		t.Errorf("SymbolKey overloaded = %q, want %q", got, want)
	}
}

func TestTokenKindsAreTheHighlightSet(t *testing.T) {
	t.Parallel()
	want := []contract.TokenKind{"keyword", "string", "number", "comment", "type", "function", "property", "plain"}
	got := contract.TokenKinds()
	if len(got) != len(want) {
		t.Fatalf("TokenKinds() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("TokenKinds()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if len(contract.SymbolKinds()) != 17 {
		t.Errorf("%d symbol kinds, want the 17 of code_symbols.kind", len(contract.SymbolKinds()))
	}
}
