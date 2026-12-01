### m3a-21-source-extractor-choice · 2026-11-25 · M3a · How the source adapter picks an extractor

Context: APP_DESIGN §10.4 wants tree-sitter for the 6 v1 families and the heuristic extractor, labelled partial, for everything else. Tree-sitter exists only in cgo builds (`treesitter.All()` is nil otherwise); `make test-content-nocgo` runs the same code without it.

Decision: `source.Extractor(lang)` returns the first extractor of `treesitter.All()` that supports `lang`, otherwise `heuristic.All()[0]`. Output records the choice twice: `SourceParse.Extractor` (the id the extractor put in its Parse, "ts:swift@1" or "heuristic@1") and `Output.Extractors`; `SourceParse.Partial` carries the extractor's own flag (always true for the heuristic one). The extractor runs on the normalised text (`markdown/text.Normalise`: UTF-8, LF, no BOM) and every symbol range is mapped back over the original bytes, so BOM, CRLF and UTF-16 files give correct byte offsets. Files over `text.SourceOnlyThreshold` (2 MiB) are source-only: a Content, no symbols, no SourceParse. The language table has no JSON, YAML or TOML, so `Match` never claims them (the config adapter does). `Embedded()` lists only `heuristic@1`, so the registry manifest golden is the same in cgo and non-cgo builds; tree-sitter query or grammar changes bump `source.Version` by hand.

Why: one rule, no build-tag branching in the adapter; the label is data the caller can show.

Revisit if: the manifest golden must see the tree-sitter ids (then probe `treesitter.All()` in cgo builds), or the 2 MiB source-only threshold is too low for generated Swift/C files.
