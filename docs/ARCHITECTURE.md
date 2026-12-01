# Plumb architecture (overview)

The spec is `design/APP_DESIGN.md`; this page is the map. Plumb is a native macOS 26 app that derives a rebuildable
knowledge model of local git repositories, plus an iPhone/iPad reader, a CLI/MCP server (`plumb`) and a tiny hook
executable (`plumb-hook`).

## Layers
- **PlumbKit** (`clients/apple/packages/PlumbKit`): the Swift targets the apps still use: `PlumbCore` (brand, flags, ids), `PlumbDesign`, `PlumbRender`, `PlumbCompanion`, `PlumbIntelligence`.
  `PlumbCore` sits at the bottom.
- **Backend** (`backend/`, Go module `plumb.app/backend`): the daemon `plumbd`, the CLI and MCP bridge `plumb`, and the hook `plumb-hook`. **Protocol** (`protocol/plumb.v1`) is the one contract every side shares.
- **Clients** (`clients/`): `clients/apple/mac` (SwiftUI, default main-actor isolation), `clients/apple/ios` (companion), `clients/apple/uitests`; `clients/web` holds generated TypeScript. The Swift core, `Apps/CLI` and the Swift hook are retired (branch `swift-core-m2`); the core is Go (`backend/`).
- **Project**: `clients/apple/project.yml` (XcodeGen) generates `Plumb.xcodeproj`; it is never committed or hand-edited.
- **Tools**: `tools/designlint` (SwiftSyntax design gates), `tools/entropy` (fixture generator, M1).

## Rules that shape the code
1. L1 is a pure function of files and git; L2 adds the ledger and a frozen `as_of` (no engine calls `Date()`).
2. Engines run in a fixed acyclic DAG.
3. Plumb never writes to a repository without a user-intent token; git never fetches.
4. No finding without evidence; AI never asserts.
5. Agents and phones cannot change truth.

## Process model
`Plumb.app` is one process. `plumb` and `plumb-hook` live in `Contents/Helpers` (never `Contents/MacOS`: `plumb` and
`Plumb` are one file on case-insensitive APFS) and carry no entitlements. The hook spools events or makes one UDS request,
and fails open. The UDS peer is authenticated by audit token (`PlumbServer/PeerCheck.swift`).

## Build and test
`make bootstrap`, `make test` (package, Mac, iOS), `make lint`, `make spike-hook`. Swarm builds use swairm (the `swairm` skill explains it; `design/BUILD_PROMPT.md` §8a).
