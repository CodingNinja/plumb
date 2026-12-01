# m1-02: telltale base layout and fill policy

## Context
§15.4 fixes the counts (148 docs, ~120 sources, 420 commits) but not where manifests live or how filler avoids planting anything.

## Decision
- The web dashboard manifests are `tools/dashboard/package.json` and `tools/dashboard/pnpm-lock.yaml` (pnpm, no package-lock); `.nvmrc` (22), `Makefile` (build, test), `Package.swift` sit at the root. All are written in the root commit by the `telltaleBase` scenario, which also claims that commit.
- The fill policy runs last: it sets `mainLength = 420 - mergedBranchCommitCount`, simulates HEAD's paths from the plan, and adds exactly `148 - docs` filler docs and `max(0, 120 - sources)` filler sources (counting .swift/.c/.h/.cpp/.ts). It only uses slots no scenario touched (events, claims, fragments, merges). Other free slots rewrite a filler source with one more function.
- Filler docs are numberless plain prose that link only to the hub `docs/index.md` and to earlier filler pages. The hub is rewritten in each doc-creating slot, and README links to it, so no filler page is an orphan or has a broken link at any snapshot.
- Filler names avoid words scenarios plant (packet, gateway, flash, auth, legacy, binnacle, helm, firmware, engine).

## Why
Keeps filler inert for every detector and deterministic (every choice derives from a labelled stream).

## Revisit if
A scenario needs to write one of the skeleton paths, or exceeds 148 docs at HEAD (the fill throws).
