// Package tests is the "tests" knowledge adapter (APP_DESIGN §10.4): for test
// files (*Tests.swift, test_*.py, *.test.ts, *_test.go, ...) it keeps every
// ordinary symbol of the source adapter, marks the test functions with kind
// "test", adds the tests written as calls or macros (describe/it, TEST_CASE),
// and emits TESTS edges to the tested name as a candidate: resolving the name
// to a symbol path is M3b/M4 (decisions/m3a-21-tests-edges-by-name.md).
package tests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/source"
	"plumb.app/backend/internal/core"
	srccontract "plumb.app/backend/internal/source/contract"
)

// Version is bumped whenever the Output for some Input can change; the source
// adapter's version is folded into it.
const Version = 1

// MatchScore is the Match score of a test file: it outranks the source adapter.
const MatchScore = source.MatchScore + 10

// Rule ids of the TESTS edges and the confidence of each.
const (
	RuleFileName     = "rule:tests-file-name@1"
	RuleFunctionName = "rule:tests-function-name@1"
	fileConfidence   = 0.6
	funcConfidence   = 0.7
)

// Adapter is the tests adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.Tests.
func (Adapter) ID() contract.ID { return contract.Tests }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Embedded lists the sub-extractors folded into this adapter's version: the
// source adapter's.
func (Adapter) Embedded() []contract.Ref {
	return append([]contract.Ref{{Name: string(contract.Source), Version: source.Version}}, source.Adapter{}.Embedded()...)
}

// Match claims test files (IsTestPath).
func (Adapter) Match(path core.RepoPath, _ contract.Sniff) (int, bool) {
	if IsTestPath(path) {
		return MatchScore, true
	}
	return 0, false
}

// Extract reads one test file.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	r, err := source.Read(ctx, in)
	if err != nil || !r.Parsed {
		return r.Output, err
	}
	out := r.Output
	v := newLineView(r.Text)
	lang := r.Language

	// Test functions that are ordinary symbols keep their record and become kind test.
	testedBy := map[int]string{} // index into out.Symbols -> tested-name candidate
	for i := range out.Symbols {
		s := &out.Symbols[i]
		// Ranges are over the original bytes; the line view is over the normalised
		// text, and both count the same lines.
		if isTestSymbol(lang, s, v) {
			out.Symbols[i].Kind = srccontract.SymbolTest
			testedBy[i] = testedByName(lang, s)
		}
	}

	// Tests written as calls or macros are added after them, then everything is
	// put back in source order.
	taken := map[string]bool{}
	for i := range out.Symbols {
		taken[out.Symbols[i].QualifiedName] = true
	}
	for _, ct := range scanCallTests(lang, v) {
		if ct.group {
			continue
		}
		qn := ct.title
		if ct.container != "" {
			qn = ct.container + " > " + ct.title
		}
		for n, base := 2, qn; taken[qn]; n++ {
			qn = base + " #" + strconv.Itoa(n)
		}
		taken[qn] = true
		start := v.starts[ct.line-1] + ct.col
		end := v.starts[ct.line-1] + len(v.line(ct.line))
		sum := sha256.Sum256([]byte(ct.text))
		out.Symbols = append(out.Symbols, srccontract.Symbol{
			Name: ct.title, QualifiedName: qn, Kind: srccontract.SymbolTest, Container: ct.container,
			Range: r.Map.Range(start, end), Signature: ct.text, SignatureHash: hex.EncodeToString(sum[:]),
		})
		testedBy[len(out.Symbols)-1] = ct.tested
	}
	order := make([]int, len(out.Symbols))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return out.Symbols[a].Range.Compare(out.Symbols[b].Range) })
	sorted := make([]srccontract.Symbol, len(order))
	finalTested := make([]string, len(order))
	isTest := make([]bool, len(order))
	for newIdx, oldIdx := range order {
		sorted[newIdx] = out.Symbols[oldIdx]
		finalTested[newIdx], isTest[newIdx] = testedBy[oldIdx]
	}
	out.Symbols = sorted

	// TESTS edges by name: one for the file, then one per test whose candidate
	// differs from the file's.
	overloaded := overloadedNames(out.Symbols)
	fileName := fileCandidate(in.Path)
	if fileName != "" {
		out.Edges = append(out.Edges, edge(contract.NodeRef{Kind: contract.NodeFile, ID: contract.SelfID}, fileName, RuleFileName, fileConfidence))
	}
	for i := range out.Symbols {
		s := &out.Symbols[i]
		if !isTest[i] || finalTested[i] == "" || finalTested[i] == fileName {
			continue
		}
		key := srccontract.SymbolKey(in.Path, s.QualifiedName, s.SignatureHash, overloaded[s.QualifiedName])
		out.Edges = append(out.Edges, edge(contract.NodeRef{Kind: contract.NodeTest, ID: key}, finalTested[i], RuleFunctionName, funcConfidence))
	}
	out.SourceParse.SymbolCount = len(out.Symbols)
	return out, nil
}

func edge(src contract.NodeRef, name, rule string, confidence float64) contract.Edge {
	return contract.Edge{
		Src: src, Type: contract.EdgeTests, Dst: contract.NodeRef{Kind: contract.NodeSymbol, ID: name},
		Tier: contract.TierStructural, Confidence: confidence, RuleID: rule,
	}
}

// overloadedNames returns the qualified names that more than one symbol of the file has.
func overloadedNames(symbols []srccontract.Symbol) map[string]bool {
	seen := map[string]int{}
	for i := range symbols {
		seen[symbols[i].QualifiedName]++
	}
	out := map[string]bool{}
	for n, c := range seen {
		if c > 1 {
			out[n] = true
		}
	}
	return out
}
