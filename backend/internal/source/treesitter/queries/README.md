# Tree-sitter queries

One `tags.scm` per grammar directory, embedded into the binary with
`go:embed`. Each file is derived from the grammar's own `queries/tags.scm`
(MIT licence; the notices are the `LICENSE-<grammar>` files here) and rewritten
to the capture convention below, because the upstream files differ per grammar
and do not tell structs from classes, members from functions, or constants from
variables. TypeScript and TSX share `typescript/`.

| Grammar | Module | Version |
|---|---|---|
| swift | github.com/alex-pinkus/tree-sitter-swift | tag 0.7.4-with-generated-files (v0.0.0-20261004031734-82bb3a533e08) |
| typescript, tsx | github.com/tree-sitter/tree-sitter-typescript | v0.23.2 |
| javascript | github.com/tree-sitter/tree-sitter-javascript | v0.25.0 |
| python | github.com/tree-sitter/tree-sitter-python | v0.25.0 |
| go | github.com/tree-sitter/tree-sitter-go | v0.25.0 |
| rust | github.com/tree-sitter/tree-sitter-rust | v0.24.2 |
| c | github.com/tree-sitter/tree-sitter-c | v0.24.2 |
| cpp | github.com/tree-sitter/tree-sitter-cpp | v0.23.4 |

## Capture convention

| Capture | Meaning |
|---|---|
| `@definition.<kind>` | the declaration node of a symbol; `<kind>` is a `code_symbols.kind` (function, method, class, struct, enum, protocol, interface, type, const, macro, field) |
| `@name` | the symbol's name; in C++ a qualified name (`a::B::f`) also names its container |
| `@scope.type` | a node that is not a symbol but makes its members a type's members (Swift extension, Rust impl) |
| `@scope.namespace` | a node that is not a symbol but names its members' namespace (C++ namespace, Rust mod, TypeScript namespace) |
| `@container` | the container's name when it is not an ancestor (a Go method's receiver type) |
| `@body` | the body, when it is not the node's `body` field (a constant's value, an arrow function's body) |
| `@_<anything>` | helper captures for predicates; ignored |

The extractor derives the rest from the tree: the container is the nearest
enclosing definition or scope, a function whose container is a type becomes a
method, and a definition inside a function or method body is local and not a
symbol. When one node matches several patterns, the first pattern wins.

Changing a query, a grammar version or the extraction rules changes what the
extractor returns: bump the grammar's version in `grammars.go`, so the
extractor id (`ts:<language>@<version>`) changes and stored parses are redone.
