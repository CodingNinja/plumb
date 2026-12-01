# m3a-04: GitHub slugger semantics and the fixture corpus

## Context
APP_DESIGN §10.3 asks for a GitHub-compatible slugger tested against a GitHub-rendered corpus; AM1 §4.2 says we write it ourselves.

## Decision
- `backend/internal/markdown/slug` follows github-slugger: lowercase (JS rules: "İ" gives "i"+U+0307, word-final capital sigma gives "ς"), keep L, M, Nd, Nl, Pc, Other_Alphabetic, "-" and U+0020, then U+0020 becomes "-". Nothing is trimmed or collapsed. The spec's "letters, digits" is read as these Unicode classes; Other_Alphabetic and Nl were added because the upstream fixtures keep circled letters and Roman numerals.
- Duplicates use github-slugger's occurrence map (so "foo", "foo-1", "foo" gives "foo", "foo-1", "foo-2"). `Slugger.Reserve` lets explicit ids (`{#id}`, `<a name|id>`) take part in collisions.
- Input is the heading's rendered plain text; the contract is in the package doc for m3a-07.
- Web access worked: `testdata/fixtures.json` is github-slugger's `test/fixtures.json` (master), `testdata/LICENSE-github-slugger.txt` its ISC licence. `TestFixtures` runs all 78 through one Slugger in order.
- One bounded exception: the "Unassigned" fixture expects 8 code points to be removed that Go's newer Unicode tables classify as letters (U+13486, U+13CB1, U+105CB, U+2EC58, U+3174F, U+31F7B, U+327A6, U+32FD2). The test drops exactly those and fails if the list goes stale. No other fixture is adjusted.

## Why
Matching GitHub's anchors is what makes `[x](#slug)` links resolve the same way in the app and on GitHub.

## Revisit if
GitHub's own output (not the npm package) differs for a real document; m3a-08 checks fixture parity.
