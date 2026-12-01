# m4-07: cgo is detected from the processed file, not from import "C"

Context: go/packages gives analyzers the cgo-processed AST, in which `import "C"` is gone (the analysistest run showed no "C" import).
Decision: enginepurity reports a file whose real (build-cache) name differs from its line-directive name as cgo, and still bans an `import "C"` if one is seen.
Why: that is the only signal an analyzer gets for cgo files in engines.
Revisit if: a code generator with //line directives is ever used inside internal/engines (it would need a lead-approved waiver).
