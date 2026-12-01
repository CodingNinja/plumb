# m3a-15: capture-to-token map and highlight queries

## Context
APP_DESIGN §5.4.9 has 8 reader tokens; the upstream `highlights.scm` files use about 50 capture names (nvim-style: `keyword.conditional`, `function.method`, `variable.member`, ...). Upstream files also disagree on pattern order (JavaScript starts with a catch-all `@variable`, Go ends with one).

## Decision
- One table, `captureKinds` in `backend/internal/source/treesitter/highlight.go`. A capture name is looked up whole, then with trailing dot segments dropped; no row means plain.

| Capture (and its dotted children) | Token |
|---|---|
| keyword, boolean, constant.builtin, attribute | keyword |
| string, escape, character | string |
| number | number |
| comment | comment |
| type, constructor | type |
| function, constant.macro | function |
| property, variable.member | property |
| everything else (variable, operator, punctuation, delimiter, label, constant, spell, embedded, variable.builtin, variable.parameter) | plain |

- Resolution per byte: the narrowest capture wins; on the same range a non-plain kind beats plain, then the earliest pattern wins. Unmapped captures paint plain so that, for example, an identifier inside an interpolated string is not coloured as the string.
- The queries are copies of each grammar's upstream `queries/highlights.scm` in `treesitter/highlight_queries/<dir>/` (licences: `queries/LICENSE-<grammar>`). TypeScript and TSX use JavaScript's file followed by TypeScript's (upstream says the TypeScript file extends JavaScript); C++ uses C's followed by C++'s. Swift's file is from the vendored grammar's source tag.
- One local edit: C `(char_literal)` is `@string` (upstream: `@number`), marked in the file. Changing a query or the table changes the goldens in `highlight/testdata`; regenerate with `-update` and read the diff.
- Sources over `MaxSourceBytes` (4 MiB), unknown languages and non-cgo builds give one plain run. A cancelled context or a query error makes `highlight.Highlight` return one plain run (the text must stay readable).

## Why
Eight kinds are all the reader can colour; a flat table keeps every grammar's mapping reviewable in one place. The same-range rule is needed because no single pattern-order rule is right for all upstream files.

## Revisit if
A family's output looks wrong in the reader (adjust the table or that family's query copy), or a grammar module is bumped (re-diff its highlights.scm).
