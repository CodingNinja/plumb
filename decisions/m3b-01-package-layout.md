# m3b-01: M3b package layout contract

## Context
Every M3b task's scope globs depend on where its code lives (design/plans/M3b.json notes). This records the layout so
scope, purity lint and ownership agree. B = `backend/internal`.

## Decision
- **Pure L1/L2 engines under `B/engines/`** (the enginepurity analyzer covers them: no `time`, `os`, `net`,
  `math/rand`, store or git imports; instants arrive as int64: git times in Unix seconds, everything else Unix
  milliseconds UTC, §9.1): `B/engines/lineage` (m3b-02), `B/engines/docid` (m3b-04), `B/engines/attribution`
  (m3b-07), `B/engines/linkres` (m3b-08), `B/engines/reattach` (m3b-11), `B/engines/snapshots` (m3b-14).
- **Orchestration under `B/indexer/`** (reads repositories only through `core/repo.Source`/`Full`, S27; writes through
  store interfaces): `docs` (m3b-09), `links` (m3b-10), `reattach` (m3b-13), `snapshots` (m3b-16), `content`
  (m3b-17; `generated*` m3b-19), `pipeline` (m3b-23; `registry*` m3b-24), `gitingest` (M2's package: `ingest*`
  m3b-18, `classify*` m3b-24).
- **Store concerns, one interface file each in `B/store`** plus implementation and contract suite:
  `content.go` + `records/index/content*` + `storetest/content*` (m3b-03); `documents.go` +
  `records/index/documents*` + `storetest/documents*` (m3b-05); `overlays.go` + `records/index/overlay*` +
  `storetest/overlay*` (m3b-06); `docidentity.go` + `records/ledger/docidentity*` + `storetest/docidentity*`
  (m3b-12); `dump.go` + `records/index/dump*` (m3b-20); `storetest/ledgerseed` (m3b-22).
- **Core additions, m3b-01 only:** `core/repo` `Ancestry`, `IgnoreOracle` and `Full`; `core/agentkind`;
  `core.HashBlob`. No later M3b task edits `B/core`; a later core need goes under Needs and to `tools/agents/ask`.
- **Test helpers:** `B/testsupport/fixtree` and `B/testsupport/expect` (m3b-21), `B/testsupport/m3env` (m3b-23).
- **Acceptance tests:** `backend/tests/integration/m3b_*` and `backend/tests/invariant/invariant7*`, run by
  `make accept-m3b` (test names `TestM3b*` and the store `TestContract*` suites).
- **Naming:** doc-identity code is never called `identity`: AM1 §4.3 reserves `B/identity` for Principal,
  Authenticator and Authorizer. It is `engines/docid`, `store/docidentity.go` and `records/ledger/docidentity*`.

## Why
Engines in `B/engines` get the purity lint for free; orchestration in `B/indexer` is the only layer allowed to touch
`RepoSource` and the store together; one file per store concern keeps parallel tasks' scopes disjoint.

## Revisit if
A task needs a package outside this list (the lead updates this file and the plan together), or `B/engines` code
needs an import the purity analyzer bans (it belongs in `B/indexer` instead).
