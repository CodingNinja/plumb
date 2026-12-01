# m0c-02: what the Swift retirement kept and removed

**Context.** AM1 moved the core to Go. design/repo-layout.md says the Swift core targets and Apps/CLI are removed, and
Apps/Hook and PlumbHookCore too if V57 passed.

**Decision.**
- V57 passed (Go hook p95 10-14 ms against 30 ms), so `Apps/` (CLI and Hook), `PlumbHookCore`, `plumb-cli`, `plumb-hook`
  (Xcode targets) and `scripts/spike-hook.sh` are removed. `make spike-hook` now runs `scripts/spike-hook-go.sh`.
- Removed from PlumbKit: PlumbHookCore, PlumbProtocol, PlumbMarkdown, PlumbSource, PlumbAdapters, PlumbGit, PlumbStore,
  PlumbEngines, PlumbWatch, PlumbIndexer, PlumbService, PlumbServer, PlumbMCP, PlumbCLI, PlumbCLIMain, PlumbTestSupport,
  their tests, and IntegrationTests, InvariantTests, PerformanceTests.
- Kept: PlumbDesign, PlumbRender, PlumbCompanion, PlumbIntelligence (as the card says) and **PlumbCore**: both apps
  import it for `Brand` and `FeatureFlags`, and its tests stay. Trimming it to those two files is a later cleanup.
- Manifest deps that the kept sources never imported were dropped (PlumbStore, PlumbProtocol, PlumbMarkdown, PlumbSource)
  and the unused external packages (GRDB, swift-markdown, Yams, Hummingbird, OpenAPI, MCP SDK, ArgumentParser,
  AsyncAlgorithms) left Package.swift and Package.resolved.
- The Mac unit test that checked `Contents/Helpers/plumb` and `plumb-hook` now checks `plumbd` (what build-plumbd.sh embeds).
- Follow-up (1) was already true: `cross-backend` runs `go build` and `go vet` per GOOS since m0b-04.

**Why.** Nothing may import a retired target; everything else stays so no test of a kept target is lost.

**Revisit if** the apps stop needing PlumbCore (then retire it with the Brand and flags moved to PlumbDesign).
The removed code stays readable on branch `swift-core-m2` (and tags `m0`/`m1`).
