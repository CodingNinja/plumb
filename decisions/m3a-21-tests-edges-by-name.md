### m3a-21-tests-edges-by-name · 2026-11-25 · M3a · How the tests adapter marks tests and names what they test

Context: §10.4 says the tests adapter emits test symbols and TESTS edges "by name". Resolving a name to a symbol needs the whole snapshot (M3b/M4); an adapter sees one file.

Decision: `tests.Match` claims test files by name (`IsTestPath`: *Tests.swift, test_*.py, *.test.ts, *.spec.ts, *_spec.ts, __tests__/, *_test.go, tests/*.rs, *_test.cpp, *Test.java, *_spec.rb, ...) with a score above the source adapter's. It runs `source.Read` (so it keeps every ordinary symbol, SourceParse and Extractors) and then:
- a function or method that is a test (Go Test/Benchmark/Fuzz, Python test_*, XCTest test*, `@Test`, Rust `#[test]`, C# `[Fact]`, ... , and everything the heuristic extractor already marks) becomes kind `test` in place, so its key `<path>::<qualified>` is not duplicated;
- tests written as calls or macros (describe/it/test, RSpec, TEST_CASE, TEST/TEST_F, Boost) are scanned by line and added as symbols of kind `test` (qualified name `describe > it`, range of the call's first line, repeated titles get " #2"); symbols are put back in source order and `SourceParse.SymbolCount` counts them all;
- TESTS edges, structural tier, destination `{symbol, <bare name>}` (a name, not a path, so no `::`): one from the file (`{file, "."}`, rule `rule:tests-file-name@1`, confidence 0.6, TrimActuatorTests.swift -> TrimActuator) and one per test from `{test, <symbol key>}` (rule `rule:tests-function-name@1`, 0.7) when its candidate differs from the file's (TestDecode_Short -> Decode, test_render_page -> render_page, describe("TrimFilter") -> TrimFilter, TEST_CASE("computeTrim moves ...") -> computeTrim). A plain-English title gives no candidate. Candidates keep the case and spelling of the test (snake_case stays snake_case); the resolver matches normalised.

Why: edges by name are cheap, deterministic and file-local; they are candidates, not links, until a resolver finds the symbol.

Revisit if: the M3b resolver needs the test-to-code path as well (add it to the edge evidence), or the line scan misreads describe/it in real repos (then use tree-sitter queries for tests).
