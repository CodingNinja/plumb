# 03 · Mac Engineering Architecture

**Author:** Priya Raman, principal Apple-platforms engineer
**Date:** 2026-11-13
**Scope:** Distribution, module layout, project generation, concurrency, persistence and the full schema, observation, the git engine, branch-aware indexing, Markdown parsing and rendering, source symbols and adapters, the deterministic engines (with algorithms), the local HTTP Knowledge API, the CLI and CI checks, performance budgets, testing, diagnostics, and how all of this connects to the iPhone/iPad reader.

> Working names used here: the app is **RepoAtlas** and its command-line tool is **`atlas`**. Both are placeholders. Renaming means changing `PRODUCT_NAME` / bundle IDs in `project.yml` and the CLI's `commandName`.

---

## 0. The ten decisions that shape everything

| # | Decision | Reason in one line |
|---|---|---|
| 1 | **Developer ID, notarized, Hardened Runtime, Sparkle 2. Not sandboxed. No Mac App Store in v1.** | The product needs the user's git and git config, a CLI on `PATH` that agents launch, writes to agent-hook config, and a LAN listener. The sandbox blocks or cripples every one of these. |
| 2 | **Three SQLite files: `index.sqlite` (derived, disposable), `cache.sqlite` (derived but expensive: AI results and embeddings), `ledger.sqlite` (recorded facts made by humans or agents, never auto-deleted).** | This puts "derived, explainable, rebuildable" into the file layout. You can delete the index at any time without losing a single human judgement. |
| 3 | **Content-addressed derivation.** Everything parsed is keyed by the git blob OID. For uncommitted files we compute the same blob hash in-process. | Each piece of content is parsed exactly once, across all branches, worktrees and history. The time machine and branch awareness then come almost for free. |
| 4 | **Stable document identity is derived from git, not assigned:** `doc_uid = H(origin_commit ‖ origin_path)`, following renames forward. | A full rebuild reproduces the same IDs, so ledger annotations reattach without any mapping table. |
| 5 | **git CLI only (no libgit2).** Long-lived `git cat-file --batch-command` processes, `GIT_OPTIONAL_LOCKS=0`, and the repo is treated as read-only. | Exact parity with the user's git (config, SHA-256 repos, worktrees, sparse checkouts), no unmaintained bindings, and we never write into `.git`. |
| 6 | **Native TextKit 2 reader and editor. WKWebView is used only for an offscreen Mermaid renderer.** | Native selection, find, Writing Tools, accessibility and claim highlighting, plus ProMotion scrolling and no web-process memory tax. This is what reads as "Apple Design Award" and not "web app in a window". |
| 7 | **One local Swift package (`AtlasKit`) with about 18 targets.** The engine targets use Foundation only, so the `atlas` CLI builds for Linux CI. | One manifest for an AI agent to reason about, and deterministic CI checks without macOS runners. |
| 8 | **XcodeGen** (`project.yml`). The `.xcodeproj` is generated and gitignored. | It is declarative, can be diffed, and an agent can drive it entirely from the CLI. pbxproj files never get merge conflicts or agent corruption. |
| 9 | **One `KnowledgeService` core and several transports:** the in-process UI, HTTP over a Unix socket (CLI and MCP), HTTP over loopback TCP (IDEs and tools), and a read-only Reader feed over paired TLS (companion). | One behaviour, one OpenAPI spec, one authorization model per transport. |
| 10 | **Hummingbird 2 and swift-openapi-generator, spec-first.** The `openapi.yaml` file generates the server stubs *and* the CLI/MCP client. | The API contract can't drift from the implementation, and every MCP tool maps 1:1 to an `operationId`. |

---

## 1. Distribution and sandboxing

### 1.1 Decision

**Ship it Developer ID-signed, notarized and stapled, with Hardened Runtime, auto-updated by Sparkle 2** (EdDSA-signed appcast with delta updates; the 2.8 line added Tahoe UI support, and 2.9.x appears to be current, so pin the latest 2.x, verify). The secondary channel is **Homebrew cask** (`brew install --cask repoatlas`), whose `binary` stanza links `atlas`. **Rejected:** the Mac App Store in v1, because of the incompatibilities below. **Rejected:** shipping both SKUs in v1, because that doubles QA for features that would be missing in the MAS build anyway. Revisit a MAS "RepoAtlas Reader" later. The codebase stays *sandbox-tolerant* (it uses security-scoped bookmarks and no private paths), so that option remains open.

The **iOS/iPadOS companion** necessarily ships through the App Store. It is sandboxed, which is fine for a reader. It must include a **bundled demo snapshot** so App Review (and new users) can use it without a Mac.

### 1.2 Why the sandbox loses, item by item

| Need | In App Sandbox | Developer ID (unsandboxed) |
|---|---|---|
| Run the user's `git` (Homebrew or CLT), honour `~/.gitconfig`, `includeIf`, `safe.directory`, `core.fsmonitor`, credential helpers | Child processes inherit the sandbox. `~/.gitconfig` and the global excludes file are unreadable without temporary exceptions (App Review rejects these). The `/usr/bin/git` shim → `xcrun` → developer dir path is fragile inside the sandbox (verify). Bundling our own git loses user config parity and adds a GPL compliance burden. | Works exactly like the user's terminal. |
| `atlas` CLI on `PATH`, launched by Claude Code, Codex or Cursor as an MCP stdio server | An embedded helper with `com.apple.security.inherit` crashes when a non-sandboxed parent launches it. It would need its own sandbox profile plus an app group, and then it still couldn't read the repo the agent is in. | A plain signed Mach-O in `Contents/MacOS/atlas`, symlinked to `~/.local/bin/atlas`. |
| Install agent hooks (`.claude/settings.json`, `AGENTS.md` snippets, `.git/hooks/pre-push`) | Requires a user-selected-file dance for every target file. | One confirmation sheet showing the exact diff. Writes happen only on explicit consent. |
| Watch arbitrary folders | Possible with `files.user-selected.read-write` and app-scoped bookmarks. | Possible. We **still** use bookmarks (see 1.4). |
| Loopback HTTP API | `network.server` entitlement: OK. | OK. |
| LAN listener for the companion | `network.server` plus Local Network usage: OK. | OK. Same Info.plist keys. |
| Reading sibling worktrees (`../repo-wt-agentA`) | Each one needs a separate user grant. That is a UX disaster for agent workflows that spawn worktrees automatically. | Discovered automatically from `git worktree list`. |

### 1.3 The entitlements and Info.plist we do ship (Mac)

```xml
<!-- RepoAtlas.entitlements (Developer ID, Hardened Runtime) -->
<dict>
  <!-- intentionally empty of sandbox keys. Hardened Runtime is on via ENABLE_HARDENED_RUNTIME=YES -->
  <!-- No JIT, no unsigned executable memory, no library-validation exceptions are needed.
       WKWebView's JIT runs in WebKit's own process, so no allow-jit is needed here (verify on Tahoe). -->
</dict>
```

Info.plist keys:

- `NSLocalNetworkUsageDescription` and `NSBonjourServices = ["_repoatlas._tcp"]`. macOS 15+ enforces Local Network privacy for Mac apps too. Loopback is exempt (verify on 26).
- `LSApplicationCategoryType = public.app-category.developer-tools`.
- `SUFeedURL` and `SUPublicEDKey` for Sparkle.
- No `LSUIElement`. We toggle Dock presence at runtime with `NSApp.setActivationPolicy(.accessory)` when the user enables "Keep running in menu bar" and closes all windows.

TCC realities, even when unsandboxed: repos under `~/Documents`, `~/Desktop` or iCloud Drive trigger "Files & Folders" consent. Adding a repo through `NSOpenPanel` grants it implicitly. We **never** ask for Full Disk Access.

### 1.4 Security-scoped bookmarks anyway

We store a bookmark (`URL.bookmarkData(options: [.withSecurityScope])`) for every repository root in `ledger.repositories.bookmark`. When unsandboxed, the scope is a no-op. The real value is **move/rename resilience**: if the user renames `~/code/telltale` to `~/code/telltale-old`, resolving the bookmark finds the new location (`bookmarkDataIsStale`, then refresh), and we update `root_path` without re-indexing because content OIDs don't change. This also keeps a later MAS SKU possible.

### 1.5 App groups

None are needed on the Mac (single process plus a CLI that talks over a socket). For iOS, the companion app and its widget extension share `group.<TEAMID>.app.repoatlas.reader` so the widget can read the health projection. (A Mac widget would use the same pattern later.)

### 1.6 Process model

```
┌──────────────────────────── RepoAtlas.app (one process) ────────────────────────────┐
│  SwiftUI scenes (windows, MenuBarExtra, Settings)                                    │
│  KnowledgeService ── Indexer ── Git ── Watch ── Engines ── Intelligence ── Store     │
│  Listeners:  UDS  ~/Library/Application Support/RepoAtlas/run/atlas.sock  (0600)     │
│              TCP  127.0.0.1:47821 and [::1]:47821   (bearer token)                   │
│              TLS  LAN, Bonjour _repoatlas._tcp       (paired devices only, opt-in)   │
└──────────────────────────────────────────────────────────────────────────────────────┘
        ▲ HTTP/UDS                              ▲ HTTP/TCP                    ▲ TLS
   `atlas` CLI · `atlas mcp` (stdio MCP)   VS Code / JetBrains / scripts   iPhone / iPad Reader
```

**Rejected:** a separate LaunchAgent indexing daemon in v1. It doubles the IPC surface, adds multi-writer SQLite contention, and complicates updates. Instead, if the app isn't running, `atlas` either launches it hidden (`/usr/bin/open -g -j -b app.repoatlas.mac`) or runs **headless** with its own index directory (see §14). The login item uses `SMAppService.mainApp.register()` and is opt-in.

---

## 2. Module and package layout

### 2.1 Repository tree

```
RepoAtlas/
├─ project.yml                      # XcodeGen: the single source of project truth
├─ Makefile                         # every command an agent needs (see §3)
├─ Config/
│  ├─ Base.xcconfig  Debug.xcconfig  Release.xcconfig
│  ├─ Version.xcconfig              # MARKETING_VERSION, CURRENT_PROJECT_VERSION
│  └─ Signing.local.xcconfig        # gitignored: DEVELOPMENT_TEAM, identities
├─ Apps/
│  ├─ Mac/
│  │  ├─ Sources/
│  │  │  ├─ RepoAtlasApp.swift      # @main App, scenes, commands
│  │  │  ├─ Scenes/                 # MainWindow, DocumentWindow, MenuBarExtra, Settings
│  │  │  ├─ Features/               # Overview, Systems, Documents, Reader, Editor, Timeline,
│  │  │  │                          # Graph, Insights, Inbox, Decisions, Ideas, Search, Onboarding
│  │  │  ├─ Debug/                  # IndexInspector (compiled in, hidden behind a defaults flag)
│  │  │  └─ Support/                # Sparkle bridge, login item, notifications
│  │  ├─ Resources/  (Assets.xcassets, Localizable.xcstrings, mermaid/, AppIcon.icon)
│  │  ├─ Info.plist
│  │  └─ RepoAtlas.entitlements
│  ├─ iOS/
│  │  ├─ Sources/  (ReaderApp.swift, Features/, Pairing/)
│  │  ├─ Widget/   (health widget)
│  │  ├─ Resources/ (DemoSnapshot.reader.sqlite.lzfse)
│  │  └─ Info.plist, RepoAtlasReader.entitlements
│  ├─ CLI/main.swift                # 3 lines: AtlasCLI.main()
│  └─ UITests/  (MacUITests/, iOSUITests/)
├─ Packages/
│  └─ AtlasKit/
│     ├─ Package.swift
│     ├─ Sources/  (one folder per target, see 2.2)
│     └─ Tests/    (one folder per target + IntegrationTests + PerformanceTests)
├─ Tools/
│  └─ Entropy/                      # Swift package: `entropy` fixture-repo generator
├─ Scripts/  release.sh notarize.sh appcast.sh dmg.sh
├─ Fixtures/                        # generated by `make fixtures`, gitignored
└─ docs/                            # our own ARCHITECTURE.md + ADRs (we index ourselves: dogfood)
```

### 2.2 `AtlasKit` targets

One package, many targets. Platform-specific code is isolated in targets that Linux CI builds never reach (`swift build --product atlas` only compiles the dependency closure).

| Target | Platforms | Depends on | Responsibility |
|---|---|---|---|
| `AtlasCore` | all, Linux | swift-crypto, swift-collections | IDs (`DocUID`, `ContentOID`, `SnapshotID`), `RepoPath`, value models, DTO enums (Intent, Lifecycle, Tier, Severity, FindingState), git-blob hashing, `AtlasLog` shim (os.Logger on Darwin, stderr on Linux), clocks |
| `AtlasProtocol` | all, Linux | OpenAPIRuntime, generator plugin | `openapi.yaml` (source of truth), generated `Types`, `Client`, `APIProtocol`; Reader-feed changeset types |
| `AtlasMarkdown` | all, Linux | swift-markdown, Yams | Parse → `ParsedDocument` (sections, links, anchors, frontmatter, tasks, code blocks, mermaid, math, claims candidates); GitHub slugger |
| `AtlasSource` | all, Linux* | SwiftTreeSitter, grammar packages | Symbol extraction via `tags.scm`; heuristic fallback extractor; language detection |
| `AtlasAdapters` | all, Linux | Core, Markdown, Source, Yams | `KnowledgeAdapter` protocol plus built-ins (Markdown, AgentInstructions, ADR, OpenAPI, Config, Manifests, Tests, Mermaid, CommitMessages, CodeComments) |
| `AtlasGit` | macOS, Linux | Core, swift-async-algorithms | git discovery, `GitRunner`, `ObjectReader` (cat-file batch), log/raw parsers, worktrees, refs, blame, grep |
| `AtlasStore` | all, Linux* | GRDB | The three databases, migrations, records, queries, FTS, observation helpers |
| `AtlasEngines` | all, Linux | Core, Store | Link resolver, orphans, islands, duplicates (SimHash/MinHash), intent, authority, freshness, validity, decay, subsystems, concepts, decisions/ideas extraction, impact and simulation, semantic diff, health metrics |
| `AtlasWatch` | macOS | Core | FSEvents wrapper, debouncer, storm mode, reconciliation planner |
| `AtlasIndexer` | macOS, Linux (no watch) | Git, Adapters, Store, Engines, (Watch) | Pipeline orchestration, scheduler, snapshots |
| `AtlasIntelligence` | macOS (+ iOS types) | Core, Store | `DocumentationIntelligence` protocol, Foundation Models provider (`#if canImport(FoundationModels)`), remote providers, AI cache, `NLContextualEmbedding` embedder |
| `AtlasService` | all, Linux | Indexer, Engines, Store, Intelligence (protocol) | `KnowledgeService`: the single behaviour layer |
| `AtlasServer` | macOS, Linux | Service, Protocol, Hummingbird, OpenAPIHummingbird | Router, UDS/TCP/TLS listeners, auth, rate limits, SSE |
| `AtlasMCP` | macOS, Linux | Protocol (client), MCP swift-sdk | MCP tool table → OpenAPI client calls |
| `AtlasCLI` | macOS, Linux | ArgumentParser, Protocol, MCP, Service (headless) | `atlas` subcommands |
| `AtlasReaderFeed` | macOS, iOS | Core, Store | Reader projection schema, changeset producer (Mac) and applier (iOS) |
| `AtlasRender` | macOS, iOS | Markdown, SwiftTreeSitter, Neon, SwiftMath (verify) | `RenderDocument` builder, TextKit 2 reader/editor views (`#if os(macOS)` NSTextView / `#if os(iOS)` UITextView), code highlighting, Mermaid attachment |
| `AtlasDesign` | macOS, iOS | none | Tokens, typography, colour, glass components (Kenji's system) |
| `AtlasTestSupport` | all | Store, Git | Fixture loading, DB dumps, golden helpers |

\*Linux support is a **goal**, not a launch requirement. Verify GRDB, SwiftTreeSitter and grammar packages build on Linux (GRDB documents Linux support with caveats; verify). If any of them fails, CI runs on `macos-latest` with no loss of function.

**The iOS companion links only** `AtlasCore`, `AtlasProtocol`, `AtlasMarkdown`, `AtlasRender`, `AtlasDesign` and `AtlasReaderFeed` (+ GRDB). It has no Git, Indexer, Engines, Intelligence or Server code. Being a "dumb reader" is enforced by the linker, not by discipline.

### 2.3 Third-party dependencies (pinned in `Package.resolved`, all verified to exist; versions are "latest at bootstrap")

| Package | Purpose | Version note |
|---|---|---|
| groue/GRDB.swift | SQLite access, WAL pool, migrations, observation, FTS5 | 7.x (7.10+ observed; Swift 6.1+), verify latest |
| swiftlang/swift-markdown | cmark-gfm-based Markdown AST with source ranges | latest tag (verify) |
| jpsim/Yams | YAML frontmatter and YAML adapters | 6.2.x observed |
| tree-sitter/swift-tree-sitter (SwiftTreeSitter) | tree-sitter runtime binding and queries | 0.9.x+ (verify; also published under ChimeHQ) |
| ChimeHQ/Neon | Incremental tree-sitter highlighting for text views | latest (verify) |
| tree-sitter grammar repos with SPM bindings | Swift, TS/TSX, JS, Python, Go, Rust, C, C++, Java, Kotlin, Markdown, JSON, YAML, TOML, Bash | verify each grammar ships `Package.swift` and `queries/tags.scm` |
| hummingbird-project/hummingbird 2.x | HTTP server (SwiftNIO, structured concurrency) | 2.x stable since Sep 2024 |
| apple/swift-openapi-generator, -runtime, swift-server/swift-openapi-hummingbird, apple/swift-openapi-urlsession | Spec-first server and client | latest |
| modelcontextprotocol/swift-sdk (`MCP`) | stdio MCP server in `atlas mcp` | 0.12.x observed, pre-1.0, so pin exactly |
| apple/swift-argument-parser | CLI | latest |
| apple/swift-async-algorithms | `AsyncChannel` (back-pressure), `debounce`, `merge` | latest |
| apple/swift-collections | `Deque`, `OrderedDictionary`, `Heap` | latest |
| apple/swift-crypto | SHA-1 and SHA-256 on Linux (re-exports CryptoKit on Apple) | latest |
| sparkle-project/Sparkle | Updates (Mac app target only) | 2.x latest |
| mgriebling/SwiftMath | Native LaTeX math typesetting | **verify** maintenance. Fallback: KaTeX via the offscreen WebKit renderer |
| pointfreeco/swift-snapshot-testing | View snapshot tests (test-only) | latest |

**Rejected:** SwiftGit2 and libgit2 wrappers (see §7). sqlite-vec / a custom SQLite build: it forces us off the system SQLite, and brute-force vectors are fast enough (§5.6). Down/Ink/MarkdownUI: we need source ranges and our own TextKit 2 layout. swift-subprocess: promising, but pre-1.0 (verify). Our own small `GitRunner` over `Foundation.Process` is about 200 lines.

---

## 3. Project generation and build commands

### 3.1 Decision: XcodeGen

**Rejected:** Tuist, which is capable but uses a heavier manifest-compile toolchain, has a cache/cloud orientation, and gives an agent more moving parts. **Rejected:** a hand-made `.xcodeproj`, because pbxproj merge conflicts and agent edits corrupt it. **Rejected:** SwiftPM only, because it can't produce a signed, entitled, asset-catalogued `.app` with an iOS companion, widget and UI tests. XcodeGen 2.44+ understands Xcode 16 synchronized folders and has `projectFormat` (2.45). Pin the latest 2.4x (2.46.0 observed) and assert the version in the Makefile.

```yaml
# project.yml (abridged, but complete in shape)
name: RepoAtlas
options:
  bundleIdPrefix: app.repoatlas
  deploymentTarget: { macOS: "26.0", iOS: "26.0" }
  xcodeVersion: "26.0"
  createIntermediateGroups: true
  groupSortPosition: top
configFiles:
  Debug: Config/Debug.xcconfig
  Release: Config/Release.xcconfig
settings:
  base:
    SWIFT_VERSION: "6.0"
    SWIFT_STRICT_CONCURRENCY: complete
    ENABLE_USER_SCRIPT_SANDBOXING: YES
    DEAD_CODE_STRIPPING: YES
packages:
  AtlasKit: { path: Packages/AtlasKit }
  Sparkle:  { url: https://github.com/sparkle-project/Sparkle, majorVersion: "2.0.0" }
targets:
  RepoAtlas:
    type: application
    platform: macOS
    sources: [Apps/Mac/Sources, Apps/Mac/Resources]
    info: { path: Apps/Mac/Info.plist }
    entitlements: { path: Apps/Mac/RepoAtlas.entitlements }
    settings:
      base:
        PRODUCT_BUNDLE_IDENTIFIER: app.repoatlas.mac
        ENABLE_HARDENED_RUNTIME: YES
        SWIFT_DEFAULT_ACTOR_ISOLATION: MainActor        # app target only (SE-0466); verify setting name in Xcode 26
        SWIFT_APPROACHABLE_CONCURRENCY: YES             # verify
        CODE_SIGN_STYLE: Manual
    dependencies:
      - package: AtlasKit
        products: [AtlasService, AtlasServer, AtlasRender, AtlasDesign, AtlasReaderFeed, AtlasIntelligence, AtlasWatch]
      - package: Sparkle
      - target: atlas
        copy: { destination: executables }             # → Contents/MacOS/atlas (verify XcodeGen key)
  atlas:
    type: tool
    platform: macOS
    sources: [Apps/CLI]
    settings: { base: { PRODUCT_NAME: atlas, ENABLE_HARDENED_RUNTIME: YES } }
    dependencies: [{ package: AtlasKit, product: AtlasCLI }]
  RepoAtlasReader:
    type: application
    platform: iOS
    sources: [Apps/iOS/Sources, Apps/iOS/Resources]
    settings: { base: { PRODUCT_BUNDLE_IDENTIFIER: app.repoatlas.reader, TARGETED_DEVICE_FAMILY: "1,2" } }
    dependencies:
      - package: AtlasKit
        products: [AtlasRender, AtlasDesign, AtlasReaderFeed, AtlasProtocol]
      - target: ReaderWidget
  ReaderWidget:
    type: app-extension
    platform: iOS
    sources: [Apps/iOS/Widget]
  RepoAtlasMacUITests: { type: bundle.ui-testing, platform: macOS, sources: [Apps/UITests/MacUITests], dependencies: [{ target: RepoAtlas }] }
  RepoAtlasReaderUITests: { type: bundle.ui-testing, platform: iOS, sources: [Apps/UITests/iOSUITests], dependencies: [{ target: RepoAtlasReader }] }
schemes:
  RepoAtlas:
    build: { targets: { RepoAtlas: all, atlas: all } }
    test:  { targets: [RepoAtlasMacUITests], gatherCoverageData: true }
  RepoAtlasReader:
    build: { targets: { RepoAtlasReader: all } }
    test:  { targets: [RepoAtlasReaderUITests] }
```

### 3.2 Exact commands (the Makefile wraps these)

```bash
# one-time
brew install xcodegen                       # or: mint install yonaskolb/XcodeGen@2.46.0
make fixtures                               # swift run --package-path Tools/Entropy entropy --seed 42 --out Fixtures/entropy

# generate
xcodegen generate --spec project.yml

# fast inner loop: package tests (no Xcode project needed)
swift test --package-path Packages/AtlasKit --parallel
swift test --package-path Packages/AtlasKit --filter AtlasEnginesTests

# Mac app build + UI tests
xcodebuild -project RepoAtlas.xcodeproj -scheme RepoAtlas \
  -destination 'platform=macOS' -derivedDataPath .build/dd \
  CODE_SIGN_IDENTITY=- build
xcodebuild -project RepoAtlas.xcodeproj -scheme RepoAtlas \
  -destination 'platform=macOS' -derivedDataPath .build/dd \
  CODE_SIGN_IDENTITY=- test -resultBundlePath .build/results/mac.xcresult

# iOS companion (pick a simulator that exists: `xcrun simctl list devices available`)
xcodebuild -project RepoAtlas.xcodeproj -scheme RepoAtlasReader \
  -destination 'platform=iOS Simulator,name=iPhone 17 Pro' -derivedDataPath .build/dd test
xcodebuild -project RepoAtlas.xcodeproj -scheme RepoAtlasReader \
  -destination 'platform=iOS Simulator,name=iPad Pro 13-inch (M5)' -derivedDataPath .build/dd test   # verify device name

# CLI only (works on Linux too, if dependencies allow)
swift build --package-path Packages/AtlasKit --product atlas -c release

# release (Scripts/release.sh)
xcodebuild -project RepoAtlas.xcodeproj -scheme RepoAtlas -configuration Release \
  -archivePath .build/RepoAtlas.xcarchive archive
xcodebuild -exportArchive -archivePath .build/RepoAtlas.xcarchive \
  -exportOptionsPlist Config/ExportOptions-DeveloperID.plist -exportPath .build/export
xcrun notarytool submit .build/RepoAtlas.dmg --keychain-profile repoatlas-notary --wait
xcrun stapler staple .build/RepoAtlas.dmg
./Scripts/appcast.sh   # Sparkle generate_appcast with EdDSA key from keychain
```

If a dependency adds Swift macros, CI `xcodebuild` needs `-skipMacroValidation`. We currently expect none.

---

## 4. Concurrency model

### 4.1 Rules (enforced by Swift 6 language mode and review)

1. **App target:** default actor isolation is `MainActor`. **AtlasKit targets:** nonisolated by default. Every value type that crosses actors is `Sendable`. `@unchecked Sendable` is allowed in exactly three places (the FSEvents box, the `Process` wrapper, the TextKit bridge), each with a comment that proves its safety.
2. **The main actor never** does database writes, spawns processes, parses, hashes, or does any O(repo) work. Main-actor database *reads* are allowed only through pre-shaped observation results, and paged queries must finish in ≤ 2 ms (enforced by a debug assertion using signposts).
3. **Views read `@Observable` models. Models are `@MainActor final class`.** Models get data from `ValueObservation` streams and send *intents* to `KnowledgeService` (`await service.setFindingState(...)`). There is no `ObservableObject` and no Combine in new code.
4. **Rendering:** `RenderService` (an actor) produces a `Sendable` `RenderDocument` (attributed runs and block descriptors with source ranges). The main actor only installs it into the text storage.
5. **Cancellation is cooperative everywhere:** every pipeline stage calls `try Task.checkCancellation()` between files. `GitRunner` terminates its child process (`SIGTERM`, then `SIGKILL` after 2 s) when cancelled.

### 4.2 Actors

| Actor | Instances | Owns |
|---|---|---|
| `RepositoryRegistry` | 1 | Repository list, bookmarks, lifecycle (add/remove/relocate) |
| `RepositoryCoordinator` | 1 per repo | Snapshots, watcher subscription, the repo's work queues, generation counter |
| `WorkScheduler` | 1 global | Priority lanes, worker budget, fair share across repos, thermal/power policy |
| `GitService` | 1 per repo | `GitRunner` pool (max 4 concurrent processes per repo, 8 globally), `ObjectReader` pool (2 long-lived `cat-file --batch-command`) |
| `ParsePool` | 1 global | Bounded `TaskGroup` workers for CPU stages |
| `StoreWriter` | 1 per DB file | Batches writes into transactions (GRDB already serializes writes; this actor adds batching and back-pressure) |
| `EngineRunner` | 1 per repo | Incremental derivation (links, dups, scores, findings) over dirty sets |
| `IntelligenceQueue` | 1 global | AI jobs (lane P4), dedupe by input hash, budget, availability |
| `RenderService` | 1 global | RenderDocument cache (LRU 24), Mermaid/math attachment rendering |
| `ServerHost` | 1 | Hummingbird apps for UDS/TCP/TLS, token checks, rate limiters |

### 4.3 The pipeline

```
FSEvents C callback (watch queue)                      git metadata change (.git/HEAD, refs, logs/HEAD)
   │ prefilter: exclusion prefixes, .git/objects, ignored-dir cache                 │
   ▼                                                                                ▼
AsyncChannel<RawBatch>(bounded) ──► Debouncer (quiet 120 ms, max-latency 800 ms) ──► ChangeClassifier
                                                                                   │  knowledge | source | config | git-meta | ignored
                                                                                   ▼
                          RepositoryCoordinator.enqueue(WorkItem{path, gen, lane})
                                                                                   │
            ┌───────────────── WorkScheduler (lanes) ──────────────────────────────┤
            │ P0 interactive  (focused doc, user action, API request waiting)      │
            │ P1 live         (FSEvents changes, new commits)                      │
            │ P2 bulk         (cold index, reconcile, new snapshot)                │
            │ P3 backfill     (history walk, co-change stats, blame warmup)        │
            │ P4 intelligence (Foundation Models, embeddings), never blocks P0–P3  │
            └──────────────────────────────────────────────────────────────────────┘
                                                                                   ▼
   S1 Identify     ls-files / diff-tree / status → (path, content_oid, status)      [IO, GitService]
   S2 Dedupe       content_oid already parsed with current adapter version? → skip  [Store read]
   S3 Load         cat-file batch (committed) or mmap read (worktree) + blob hash   [IO]
   S4 Parse        adapter.extract() → ParsedUnit (sections, links, symbols, claims)[CPU, ParsePool]
   S5 Persist      StoreWriter batch: ≤500 units or 50 ms per transaction           [single writer]
   S6 Derive       EngineRunner over dirty set: resolve links → dup LSH → intent    [CPU, read-mostly]
                   → authority → freshness/validity → findings diff → health
   S7 Publish      bump repositories.generation, SSE event, Reader-feed changeset   [cheap]
   S8 Enrich       IntelligenceQueue (P4): classify low-confidence intents, summaries, semantic edges
```

**Back-pressure.** Each S-stage boundary is an `AsyncChannel` (from swift-async-algorithms) with capacity `2 × workerCount`. `send` suspends when the downstream is full, so a slow writer naturally throttles parsing, which throttles reading. Nothing buffers unboundedly. The UI-facing progress stream is sampled at 4 Hz.

**Generations and supersession.** Each path has a monotonically increasing `gen`. A new event for a path whose job is in flight cancels the older `Task`. S5 drops any unit whose `gen` is older than the latest one seen (protection against write races). If the content hash is unchanged (a `touch` or editor save with no edits), the work stops after S3.

**Worker budget.** CPU workers = `max(2, activeProcessorCount − 2)` during bulk work and `activeProcessorCount − 1` when the app is frontmost and idle. When `ProcessInfo.thermalState >= .serious` or Low Power Mode is on, P3 and P4 pause and P2 drops to 2 workers. On battery, P4 runs only while the user is idle (verify the idle detection API choice; `CGEventSource.secondsSinceLastEventType` is a candidate).

**Fair share.** The scheduler round-robins P2 work across repos in quanta of 200 units, so adding a monster repo doesn't freeze a small repo's updates. P0 and P1 always preempt P2.

### 4.4 UI observation pattern

```swift
@MainActor @Observable
final class DocumentListModel {
    private(set) var rows: [DocumentRow] = []
    private(set) var isIndexing = false

    func observe(_ store: AtlasStore, snapshot: SnapshotID, filter: DocumentFilter) async {
        let observation = ValueObservation
            .tracking { db in try DocumentRow.page(db, snapshot: snapshot, filter: filter, limit: 600) }
            .removeDuplicates()
        do {
            for try await page in observation.values(in: store.index) { rows = page }
        } catch is CancellationError { } catch { AtlasLog.ui.error("doc list: \(error)") }
    }
}

// In the view: .task(id: filter) { await model.observe(store, snapshot: scope.snapshot, filter: filter) }
```

GRDB's region tracking means a page re-fetches only when the tables it reads change. During cold indexing, `StoreWriter` commits at most about 20 transactions per second, which bounds UI refresh churn. Lists use `List`/`Table` with stable `id` (doc_uid) so SwiftUI diffs cheaply. Very large result sets use keyset pagination (`WHERE (sort_key, id) > (?, ?)`), never `OFFSET`.

**Index activity:** `RepositoryCoordinator` exposes `AsyncStream<IndexActivity>`. An `@Observable IndexActivityModel` drives the toolbar progress ring, the menu bar glyph and the debug inspector.

---

## 5. Persistence

### 5.1 Decisions

- **GRDB 7.x on the system SQLite** (FTS5 and the trigram tokenizer are available; macOS 26 ships SQLite ≥ 3.4x, verify the exact version at runtime and log it). Use `DatabasePool`: WAL, concurrent readers, one writer.
- **Pragmas:** `journal_mode=WAL`, `synchronous=NORMAL` (index/cache) or `FULL` (ledger), `foreign_keys=ON`, `temp_store=MEMORY`, `mmap_size=268435456`, `cache_size=-65536` (64 MB), `busy_timeout=5000`. Use `STRICT` tables throughout.
- **Location:** `~/Library/Application Support/RepoAtlas/Repos/<repo-uuid>/{index,cache}.sqlite` and `~/Library/Application Support/RepoAtlas/ledger.sqlite` (global). The index is excluded from Time Machine (`URLResourceValues.isExcludedFromBackup = true`). The ledger is **not** excluded.

| File | Contents | Migration policy |
|---|---|---|
| `index.sqlite` | Everything derivable from repo + git | **Epoch-based.** `meta.schema_epoch` ≠ app's epoch → build a fresh index into `index.sqlite.building`, then atomically `rename(2)` into place. The UI keeps serving the old index until the swap. Within an epoch, small additive GRDB migrations are allowed. |
| `cache.sqlite` | `ai_analyses` and `embeddings` (content-addressed, expensive) | Additive migrations. Rows are keyed by input hash and prompt/schema/model version, so stale rows are just never hit. LRU-pruned to a 1 GB default cap. |
| `ledger.sqlite` | Repositories and bookmarks, finding states, suppressions, overrides, verifications and the **lockfile**, agent sessions/events, proposals, inbox marks, API clients, paired devices | **Real `DatabaseMigrator` migrations, never destructive.** `VACUUM INTO` backup before each migration (keep the last 5). Exportable as JSON Lines. |

The ledger is `ATTACH`ed read-only to index reader connections (`prepareDatabase`), so effective-state views can join across. **Caveat:** in WAL mode a transaction spanning attached databases is atomic per file, not globally. We never write both in one transaction, and ledger writes are the only writes that matter for durability.

### 5.2 Identity rules (what makes rebuilds reproducible)

| Entity | Stable key | Survives |
|---|---|---|
| Repository | UUID in ledger | everything |
| Document | `doc_uid = "d_" + base32(sha256(origin_commit_oid + ":" + origin_path))[0..<20]`. The origin is the earliest commit in the doc's rename lineage. Uncommitted docs get `p_` + hash(repo_id, path, first_seen). When first committed, they are re-keyed, and a `ledger.doc_aliases` row maps `p_…` → `d_…`. | rebuilds, renames, branch switches |
| Content | git blob OID (`content_oid`), SHA-1 or SHA-256 per repo object format | everything |
| Section | `(content_oid, ordinal)` plus `anchor` for cross-version alignment | rebuilds |
| Symbol (as node) | `"<path>::<qualified_name>"` | rebuilds; renames show as delete + add, with a structural edge for "probably renamed" |
| Claim | `claim_key = sha256(doc_uid + masked_normalized_text)`. Numbers, hex and identifiers are masked, so "10 Hz → 20 Hz" keeps the key and changes `value_signature`. | edits that keep the sentence |
| Finding | `fingerprint = sha256(rule_id + subject_key + evidence_key)` | rebuilds; a finding state reopens when `evidence_hash` changes |
| Subsystem | path-derived key such as `engine/trim` | rebuilds |
| Decision / Idea | `adr:0007`, `doc:<doc_uid>#<anchor>`, `commit:<oid>`, `ledger:<uuid>` | rebuilds |

### 5.3 Full schema: `index.sqlite` (derived)

Times are `INTEGER` Unix milliseconds UTC. Git author and committer times are stored as seconds in `*_time` columns, because that is what git gives us.

```sql
-- ════════════════════════════════════════════════════════════════════════
-- index.sqlite: DERIVED. Safe to delete. Rebuilt from the repository + git.
-- ════════════════════════════════════════════════════════════════════════

CREATE TABLE meta (
  key   TEXT PRIMARY KEY,          -- schema_epoch | built_by | engine_versions(json) | sqlite_version
  value TEXT NOT NULL
) STRICT;

CREATE TABLE repositories (
  id                 TEXT PRIMARY KEY,                 -- = ledger.repositories.id
  root_path          TEXT NOT NULL,
  git_common_dir     TEXT,                             -- NULL ⇒ plain folder (degraded mode)
  object_format      TEXT CHECK (object_format IN ('sha1','sha256')),
  default_ref        TEXT,                             -- e.g. refs/heads/main (origin/HEAD, else main|master|trunk)
  generation         INTEGER NOT NULL DEFAULT 0,       -- bumped on every published change (ETag / feed cursor)
  fsevents_last_id   INTEGER,
  fsevents_device_uuid TEXT,                           -- FSEventsCopyUUIDForDevice; mismatch ⇒ full reconcile
  last_reconciled_at INTEGER
) STRICT;

-- ── Git topology ────────────────────────────────────────────────────────
CREATE TABLE worktrees (
  id            INTEGER PRIMARY KEY,
  repo_id       TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  path          TEXT NOT NULL,
  is_main       INTEGER NOT NULL,
  head_ref      TEXT,                                  -- NULL when detached
  head_oid      TEXT,
  is_locked     INTEGER NOT NULL DEFAULT 0,
  is_prunable   INTEGER NOT NULL DEFAULT 0,
  agent_hint    TEXT,                                  -- 'claude-code' etc. from ledger sessions / path patterns
  UNIQUE (repo_id, path)
) STRICT;

CREATE TABLE refs (
  repo_id          TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  name             TEXT NOT NULL,                      -- refs/heads/x, refs/remotes/origin/x, refs/tags/v1
  oid              TEXT NOT NULL,
  kind             TEXT NOT NULL CHECK (kind IN ('branch','remote','tag')),
  upstream         TEXT,
  is_tracked       INTEGER NOT NULL DEFAULT 0,         -- we maintain a snapshot for it
  last_walked_oid  TEXT,                               -- incremental history cursor
  PRIMARY KEY (repo_id, name)
) STRICT;

CREATE TABLE commits (
  id              INTEGER PRIMARY KEY,
  repo_id         TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  oid             TEXT NOT NULL,
  parent_oids     TEXT NOT NULL,                       -- space-separated
  tree_oid        TEXT NOT NULL,
  author_name     TEXT, author_email TEXT, author_time INTEGER,
  committer_time  INTEGER NOT NULL,
  subject         TEXT NOT NULL,
  body            TEXT,
  trailers        TEXT,                                -- JSON {"Co-Authored-By":[...], "Decision":[...]}
  agent_kind      TEXT,                                -- NULL ⇒ human; else claude-code|codex|cursor|copilot|gemini|agent-unknown
  agent_rule      TEXT,                                -- which attribution rule matched (explainability)
  touches_knowledge INTEGER NOT NULL DEFAULT 0,
  is_reachable    INTEGER NOT NULL DEFAULT 1,          -- 0 after force-push orphaning
  UNIQUE (repo_id, oid)
) STRICT;
CREATE INDEX commits_time ON commits(repo_id, committer_time);

CREATE TABLE commit_files (
  commit_id    INTEGER NOT NULL REFERENCES commits(id) ON DELETE CASCADE,
  path         TEXT NOT NULL,
  old_path     TEXT,
  status       TEXT NOT NULL CHECK (status IN ('A','M','D','R','C','T')),
  blob_oid     TEXT, old_blob_oid TEXT,
  lines_added  INTEGER, lines_deleted INTEGER,         -- NULL for binary
  file_kind    TEXT NOT NULL,                          -- knowledge|source|config|manifest|test|asset|other
  PRIMARY KEY (commit_id, path)
) STRICT, WITHOUT ROWID;
CREATE INDEX commit_files_path ON commit_files(path, commit_id);

-- ── Snapshots (branch/worktree awareness) ───────────────────────────────
CREATE TABLE snapshots (
  id                    INTEGER PRIMARY KEY,
  repo_id               TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  kind                  TEXT NOT NULL CHECK (kind IN ('branch','worktree','commit','folder')),
  ref_name              TEXT,
  worktree_id           INTEGER REFERENCES worktrees(id) ON DELETE CASCADE,
  tip_commit_id         INTEGER REFERENCES commits(id),
  base_snapshot_id      INTEGER REFERENCES snapshots(id),   -- overlay parent (the default-branch snapshot); NULL = full
  merge_base_commit_id  INTEGER REFERENCES commits(id),
  includes_uncommitted  INTEGER NOT NULL DEFAULT 0,
  is_default            INTEGER NOT NULL DEFAULT 0,
  is_merged_into_default INTEGER NOT NULL DEFAULT 0,
  state                 TEXT NOT NULL CHECK (state IN ('pending','indexing','ready','stale','evicted')),
  generation            INTEGER NOT NULL DEFAULT 0,
  last_used_at          INTEGER,                            -- LRU for 'commit' (time machine) snapshots
  indexed_at            INTEGER
) STRICT;
CREATE UNIQUE INDEX snapshots_one_default ON snapshots(repo_id) WHERE is_default = 1;

-- Overlay storage: a full row set for the default snapshot; ONLY differing paths for others (depth ≤ 1).
CREATE TABLE snapshot_files (
  snapshot_id  INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  path         TEXT NOT NULL,
  content_oid  TEXT,                                   -- NULL ⇒ tombstone (deleted relative to base)
  status       TEXT NOT NULL CHECK (status IN ('clean','modified','untracked','tombstone')),
  file_kind    TEXT NOT NULL,
  language     TEXT,
  adapter_id   TEXT,
  byte_size    INTEGER,
  PRIMARY KEY (snapshot_id, path)
) STRICT, WITHOUT ROWID;
CREATE INDEX snapshot_files_oid ON snapshot_files(content_oid);

-- ── Knowledge content (content-addressed) ───────────────────────────────
CREATE TABLE contents (
  id               INTEGER PRIMARY KEY,
  content_oid      TEXT NOT NULL UNIQUE,
  adapter_id       TEXT NOT NULL,
  adapter_version  INTEGER NOT NULL,
  byte_size        INTEGER NOT NULL,
  line_count       INTEGER NOT NULL,
  word_count       INTEGER NOT NULL,
  title            TEXT,
  title_source     TEXT CHECK (title_source IN ('frontmatter','h1','setext','filename','adapter')),
  frontmatter      TEXT,                               -- JSON (parsed YAML/TOML), NULL if none
  frontmatter_error TEXT,
  normalized_sha256 TEXT NOT NULL,                     -- body minus frontmatter, whitespace-collapsed ⇒ exact-dup
  minhash          BLOB,                               -- 128 × UInt32, 5-word shingles
  simhash          INTEGER,                            -- 64-bit, whole document
  tasks_total      INTEGER NOT NULL DEFAULT 0,
  tasks_checked    INTEGER NOT NULL DEFAULT 0,
  has_mermaid      INTEGER NOT NULL DEFAULT 0,
  has_math         INTEGER NOT NULL DEFAULT 0,
  structure_features TEXT NOT NULL,                    -- JSON feature vector for intent heuristics
  parse_ms         REAL,
  parsed_at        INTEGER NOT NULL
) STRICT;

CREATE TABLE sections (
  id             INTEGER PRIMARY KEY,
  content_id     INTEGER NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
  ordinal        INTEGER NOT NULL,
  parent_ordinal INTEGER,
  level          INTEGER NOT NULL,                     -- 0 = preamble before first heading
  heading        TEXT,
  anchor         TEXT,                                 -- GitHub slug, de-duplicated (-1, -2 …)
  section_path   TEXT NOT NULL,                        -- "Architecture › CAN bus › Timing"
  start_line INTEGER NOT NULL, end_line INTEGER NOT NULL,
  start_byte INTEGER NOT NULL, end_byte INTEGER NOT NULL,
  word_count     INTEGER NOT NULL,
  body_sha256    TEXT NOT NULL,
  simhash        INTEGER,                              -- NULL when < 40 words
  UNIQUE (content_id, ordinal)
) STRICT;
CREATE INDEX sections_anchor ON sections(content_id, anchor);

-- LSH buckets for near-duplicate candidate generation
CREATE TABLE simhash_bands (band INTEGER NOT NULL, value INTEGER NOT NULL, section_id INTEGER NOT NULL
  REFERENCES sections(id) ON DELETE CASCADE, PRIMARY KEY (band, value, section_id)) STRICT, WITHOUT ROWID;
CREATE TABLE minhash_bands (band INTEGER NOT NULL, bucket INTEGER NOT NULL, content_id INTEGER NOT NULL
  REFERENCES contents(id) ON DELETE CASCADE, PRIMARY KEY (band, bucket, content_id)) STRICT, WITHOUT ROWID;

-- ── Documents (identity + lineage + per-snapshot placement) ─────────────
CREATE TABLE documents (
  id                 TEXT PRIMARY KEY,                 -- doc_uid
  repo_id            TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  origin_commit_id   INTEGER REFERENCES commits(id),   -- NULL ⇒ provisional (never committed)
  origin_path        TEXT NOT NULL,
  adapter_id         TEXT NOT NULL,
  lineage_basis      TEXT NOT NULL DEFAULT 'git' CHECK (lineage_basis IN ('git','heuristic','user')),
  created_time       INTEGER,                          -- author_time of origin commit
  created_by_agent   TEXT                              -- agent_kind of origin commit / session
) STRICT;

CREATE TABLE document_paths (                          -- rename lineage
  doc_id         TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  path           TEXT NOT NULL,
  from_commit_id INTEGER REFERENCES commits(id),
  to_commit_id   INTEGER REFERENCES commits(id),       -- NULL ⇒ still at this path somewhere
  via            TEXT NOT NULL CHECK (via IN ('add','git_rename','lineage_heuristic','user_link')),
  similarity     REAL,
  PRIMARY KEY (doc_id, path, from_commit_id)
) STRICT;

-- Full membership per snapshot (docs are few; overlay only for snapshot_files)
CREATE TABLE snapshot_documents (
  snapshot_id            INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  doc_id                 TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  path                   TEXT NOT NULL,
  content_id             INTEGER NOT NULL REFERENCES contents(id),
  status                 TEXT NOT NULL CHECK (status IN ('clean','modified','untracked')),
  last_changed_commit_id INTEGER REFERENCES commits(id),
  intent                 TEXT NOT NULL,                -- see §12.6 taxonomy
  intent_confidence      REAL NOT NULL,
  intent_basis           TEXT NOT NULL CHECK (intent_basis IN ('frontmatter','path','structure','ai_hypothesis','user')),
  lifecycle              TEXT NOT NULL CHECK (lifecycle IN ('draft','active','needs_review','superseded','archived','completed','historical')),
  lifecycle_basis        TEXT NOT NULL,
  diverges_from_default  TEXT CHECK (diverges_from_default IN ('same','added','modified','missing')),  -- "not yet in main"
  PRIMARY KEY (snapshot_id, doc_id)
) STRICT;
CREATE UNIQUE INDEX snapshot_documents_path ON snapshot_documents(snapshot_id, path);

CREATE TABLE revisions (                               -- the doc-centric timeline
  id               INTEGER PRIMARY KEY,
  doc_id           TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  commit_id        INTEGER NOT NULL REFERENCES commits(id) ON DELETE CASCADE,
  path             TEXT NOT NULL,
  old_path         TEXT,
  change           TEXT NOT NULL CHECK (change IN ('added','modified','renamed','deleted','restored')),
  content_oid      TEXT,                               -- NULL when deleted
  lines_added      INTEGER, lines_deleted INTEGER,
  sections_added   INTEGER, sections_modified INTEGER, sections_removed INTEGER,  -- NULL until diffed (P3)
  burst_id         INTEGER REFERENCES doc_bursts(id),
  UNIQUE (doc_id, commit_id)
) STRICT;
CREATE INDEX revisions_commit ON revisions(commit_id);

CREATE TABLE doc_bursts (                              -- "agent created 7 docs in 20 minutes"
  id INTEGER PRIMARY KEY, repo_id TEXT NOT NULL, started_time INTEGER, ended_time INTEGER,
  agent_kind TEXT, branch TEXT, doc_count INTEGER NOT NULL, ledger_session_id TEXT
) STRICT;

-- ── Links & mentions ────────────────────────────────────────────────────
CREATE TABLE links (
  id              INTEGER PRIMARY KEY,
  content_id      INTEGER NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
  section_ordinal INTEGER,
  kind            TEXT NOT NULL CHECK (kind IN ('inline','reference','autolink','image','wikilink','html',
                                                 'path_mention','symbol_mention','url_mention')),
  raw             TEXT NOT NULL,
  target_path     TEXT,                                -- normalized, repo-relative (pre-resolution)
  target_anchor   TEXT,
  is_external     INTEGER NOT NULL,
  line INTEGER NOT NULL, col INTEGER NOT NULL, start_byte INTEGER NOT NULL, end_byte INTEGER NOT NULL
) STRICT;
CREATE INDEX links_target ON links(target_path);

CREATE TABLE link_resolutions (                        -- resolution is snapshot-dependent
  snapshot_id      INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  link_id          INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE,
  status           TEXT NOT NULL CHECK (status IN ('ok','missing_file','missing_anchor','case_mismatch','ambiguous',
                                                   'outside_repo','ignored_target','external_unchecked','external_ok','external_broken')),
  target_doc_id    TEXT, target_file_path TEXT, target_symbol_key TEXT,
  candidates       TEXT,                               -- JSON when ambiguous
  PRIMARY KEY (snapshot_id, link_id)
) STRICT, WITHOUT ROWID;

-- ── Source code (content-addressed by blob) ─────────────────────────────
CREATE TABLE source_parses (
  content_oid       TEXT PRIMARY KEY,
  language          TEXT NOT NULL,
  extractor         TEXT NOT NULL,                     -- 'ts:swift@3' | 'heuristic@1'
  symbol_count      INTEGER NOT NULL,
  parse_ms          REAL,
  parsed_at         INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE code_symbols (
  id              INTEGER PRIMARY KEY,
  content_oid     TEXT NOT NULL REFERENCES source_parses(content_oid) ON DELETE CASCADE,
  name            TEXT NOT NULL,
  qualified_name  TEXT NOT NULL,                       -- Container.method / module.func
  kind            TEXT NOT NULL,                       -- function|method|class|struct|enum|protocol|interface|type|
                                                       -- const|macro|field|test|endpoint|config_key|dependency
  container       TEXT,
  start_line INTEGER NOT NULL, end_line INTEGER NOT NULL,
  signature       TEXT,
  signature_hash  TEXT,                                -- whitespace-insensitive
  body_hash       TEXT,                                -- whitespace- and comment-insensitive
  doc_comment     TEXT,
  is_exported     INTEGER
) STRICT;
CREATE INDEX code_symbols_name ON code_symbols(name);
CREATE INDEX code_symbols_oid  ON code_symbols(content_oid);

-- ── Generic graph ───────────────────────────────────────────────────────
-- node kinds: doc|file|symbol|subsystem|concept|decision|idea|claim|commit|api_op|config_key|dependency|test|agent_session
CREATE TABLE evidence (
  id           INTEGER PRIMARY KEY,
  kind         TEXT NOT NULL CHECK (kind IN ('link','path_mention','symbol_match','literal_match','frontmatter',
                 'commit_message','blame','test','co_change','location','verification','ai_citation')),
  snapshot_id  INTEGER REFERENCES snapshots(id) ON DELETE CASCADE,
  path         TEXT, content_oid TEXT, commit_oid TEXT, symbol_key TEXT,
  start_line   INTEGER, end_line INTEGER,
  excerpt      TEXT,                                   -- ≤ 300 chars, shown in "Why?"
  detail       TEXT                                    -- JSON, rule-specific
) STRICT;

CREATE TABLE relationships (
  id              INTEGER PRIMARY KEY,
  snapshot_id     INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  src_kind TEXT NOT NULL, src_id TEXT NOT NULL,
  type            TEXT NOT NULL CHECK (type IN ('REFERENCES','DOCUMENTS','IMPLEMENTS','DESCRIBES','SUPERSEDES',
                   'DEPENDS_ON','CONTRADICTS','DERIVED_FROM','VERIFIED_AGAINST','DUPLICATES','MENTIONS','MEMBER_OF',
                   'DECIDES','PROPOSES','REJECTS','TESTS','CONFIGURES','INSTRUCTS','CO_CHANGES','RENAMED_FROM')),
  dst_kind TEXT NOT NULL, dst_id TEXT NOT NULL,
  tier            TEXT NOT NULL CHECK (tier IN ('direct','structural','semantic')),
  confidence      REAL NOT NULL CHECK (confidence >= 0 AND confidence <= 1),
  rule_id         TEXT NOT NULL,                       -- 'link.inline@3' | 'mention.path@2' | 'ai.related@1'
  evidence_id     INTEGER REFERENCES evidence(id),
  ai_analysis_id  INTEGER,                             -- cache.ai_analyses.id; required when tier='semantic' AND rule_id LIKE 'ai.%'
  UNIQUE (snapshot_id, src_kind, src_id, type, dst_kind, dst_id, rule_id)
) STRICT;
CREATE INDEX rel_src ON relationships(snapshot_id, src_kind, src_id, type);
CREATE INDEX rel_dst ON relationships(snapshot_id, dst_kind, dst_id, type);

-- ── Claims & evidence (Knowledge Provenance) ────────────────────────────
CREATE TABLE claims (
  id               INTEGER PRIMARY KEY,
  content_id       INTEGER NOT NULL REFERENCES contents(id) ON DELETE CASCADE,
  doc_id           TEXT NOT NULL,
  section_ordinal  INTEGER,
  claim_key        TEXT NOT NULL,                      -- stable across value edits
  value_signature  TEXT NOT NULL,                      -- changes when 10Hz → 20Hz
  text             TEXT NOT NULL,
  checkable_tokens TEXT NOT NULL,                      -- JSON [{kind:'identifier'|'path'|'number_unit'|'hex'|'endpoint'|'config_key'|'version'|'flag', value}]
  start_byte INTEGER NOT NULL, end_byte INTEGER NOT NULL,
  quote_prefix     TEXT, quote_suffix TEXT,            -- re-anchoring (TextQuoteSelector-style)
  extractor        TEXT NOT NULL,                      -- 'rule:checkable-sentence@1' | 'ai:claims@2'
  is_hypothesis    INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX claims_key ON claims(doc_id, claim_key);

CREATE TABLE claim_evidence (
  claim_id    INTEGER NOT NULL REFERENCES claims(id) ON DELETE CASCADE,
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  evidence_id INTEGER NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
  stance      TEXT NOT NULL CHECK (stance IN ('supports','contradicts','mentions')),
  tier        TEXT NOT NULL CHECK (tier IN ('direct','structural','semantic')),
  confidence  REAL NOT NULL,
  PRIMARY KEY (claim_id, snapshot_id, evidence_id)
) STRICT, WITHOUT ROWID;

-- ── Knowledge-first entities ────────────────────────────────────────────
CREATE TABLE subsystems (
  id            INTEGER PRIMARY KEY,
  snapshot_id   INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  key           TEXT NOT NULL,                         -- 'engine/trim'
  title         TEXT NOT NULL,
  title_basis   TEXT NOT NULL CHECK (title_basis IN ('manifest','path','heading','ai_hypothesis','user')),
  kind          TEXT NOT NULL CHECK (kind IN ('module','directory')),
  root_paths    TEXT NOT NULL,                         -- JSON array
  manifest_path TEXT,
  parent_key    TEXT,
  source_files  INTEGER NOT NULL, source_lines INTEGER NOT NULL,
  derivation    TEXT NOT NULL,                         -- JSON: which rule produced it and why
  UNIQUE (snapshot_id, key)
) STRICT;

CREATE TABLE concepts (
  id           INTEGER PRIMARY KEY,
  snapshot_id  INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  key          TEXT NOT NULL,                          -- 'c_' + medoid doc_uid
  label        TEXT NOT NULL,
  label_basis  TEXT NOT NULL CHECK (label_basis IN ('terms','ai_hypothesis','user')),
  terms        TEXT NOT NULL,                          -- JSON top TF-IDF terms
  derivation   TEXT NOT NULL,
  UNIQUE (snapshot_id, key)
) STRICT;

CREATE TABLE entity_members (                          -- subsystem/concept membership
  owner_kind  TEXT NOT NULL CHECK (owner_kind IN ('subsystem','concept')),
  owner_id    INTEGER NOT NULL,
  member_kind TEXT NOT NULL CHECK (member_kind IN ('doc','file','symbol','decision','idea','test','api_op')),
  member_id   TEXT NOT NULL,
  weight      REAL NOT NULL,
  tier        TEXT NOT NULL,
  reason      TEXT NOT NULL,                           -- 'located-in-root' | 'links-to 7 files' | …
  PRIMARY KEY (owner_kind, owner_id, member_kind, member_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE decisions (
  id                  INTEGER PRIMARY KEY,
  repo_id             TEXT NOT NULL,
  key                 TEXT NOT NULL,
  title               TEXT NOT NULL,
  status              TEXT NOT NULL CHECK (status IN ('proposed','accepted','rejected','superseded','deprecated','unknown')),
  decided_time        INTEGER,
  decided_commit_oid  TEXT,
  source_kind         TEXT NOT NULL CHECK (source_kind IN ('adr','doc_section','commit','code_comment','agent','ai_extracted')),
  source_content_id   INTEGER REFERENCES contents(id) ON DELETE CASCADE,   -- visibility per snapshot via content
  source_doc_id       TEXT, source_anchor TEXT, source_path TEXT, source_line INTEGER,
  context             TEXT, decision_text TEXT, consequences TEXT,
  superseded_by_key   TEXT,
  is_hypothesis       INTEGER NOT NULL DEFAULT 0,
  ai_analysis_id      INTEGER,
  UNIQUE (repo_id, key)
) STRICT;

CREATE TABLE decision_options (
  decision_id      INTEGER NOT NULL REFERENCES decisions(id) ON DELETE CASCADE,
  ordinal          INTEGER NOT NULL,
  title            TEXT NOT NULL,
  chosen           INTEGER NOT NULL,
  pros TEXT, cons TEXT, rejection_reason TEXT,
  PRIMARY KEY (decision_id, ordinal)
) STRICT;

CREATE TABLE ideas (
  id                 INTEGER PRIMARY KEY,
  repo_id            TEXT NOT NULL,
  key                TEXT NOT NULL,
  title              TEXT NOT NULL,
  status             TEXT NOT NULL CHECK (status IN ('proposed','alternative','rejected','deferred','abandoned',
                                                      'open_question','implemented')),
  source_content_id  INTEGER REFERENCES contents(id) ON DELETE CASCADE,
  source_doc_id      TEXT, source_anchor TEXT, source_line INTEGER, source_commit_oid TEXT,
  reasoning          TEXT,
  revisit_condition  TEXT,
  related_decision_key TEXT,
  extractor          TEXT NOT NULL,                    -- 'rule:alternatives-section@1' | 'rule:todo-comment@1' | 'ai:ideas@1'
  is_hypothesis      INTEGER NOT NULL DEFAULT 0,
  ai_analysis_id     INTEGER,
  UNIQUE (repo_id, key)
) STRICT;

-- ── Evaluations ─────────────────────────────────────────────────────────
CREATE TABLE findings (
  id                   INTEGER PRIMARY KEY,
  snapshot_id          INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  fingerprint          TEXT NOT NULL,                  -- joins ledger.finding_states
  rule_id              TEXT NOT NULL,
  rule_version         INTEGER NOT NULL,
  category             TEXT NOT NULL CHECK (category IN ('integrity','staleness','duplication','orphan','authority',
                         'lifecycle','consistency','coverage','provenance','agent','quality','decision')),
  severity             TEXT NOT NULL CHECK (severity IN ('critical','high','medium','low','info')),
  default_state        TEXT NOT NULL CHECK (default_state IN ('confirmed','suspected')),
  subject_kind         TEXT NOT NULL, subject_id TEXT NOT NULL,
  title                TEXT NOT NULL,
  explanation          TEXT NOT NULL,                  -- JSON {summary, signals[], evidence_ids[], suggestion}
  evidence_hash        TEXT NOT NULL,
  basis                TEXT NOT NULL CHECK (basis IN ('deterministic','heuristic','ai_hypothesis')),
  ai_analysis_id       INTEGER,
  first_seen_commit_oid TEXT,
  detected_at          INTEGER NOT NULL,
  UNIQUE (snapshot_id, fingerprint)
) STRICT;
CREATE INDEX findings_subject ON findings(snapshot_id, subject_kind, subject_id);

CREATE TABLE finding_evidence (
  finding_id  INTEGER NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
  evidence_id INTEGER NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
  PRIMARY KEY (finding_id, evidence_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE doc_scores (
  snapshot_id        INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  doc_id             TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  age_days           REAL NOT NULL,
  baseline_kind      TEXT NOT NULL CHECK (baseline_kind IN ('verification','last_change','creation')),
  baseline_commit_oid TEXT,
  freshness          INTEGER,                          -- NULL when not applicable (records, archives)
  freshness_band     TEXT CHECK (freshness_band IN ('fresh','aging','needs_review','stale','n/a')),
  validity           TEXT NOT NULL CHECK (validity IN ('verified_current','drifted','evidence_broken','unknown','suspected_inaccurate')),
  authority          INTEGER NOT NULL,
  authority_rank     INTEGER,                          -- 1 = canonical within its topic cluster
  topic_cluster_id   INTEGER,
  decay_sensitivity  REAL,                             -- p(doc update | scope change)
  decay_risk         REAL,                             -- 1-(1-p)^missed
  completion         REAL,                             -- plans: tasks_checked / tasks_total
  explanation        TEXT NOT NULL,                    -- JSON (see §12.4)
  computed_at        INTEGER NOT NULL,
  PRIMARY KEY (snapshot_id, doc_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE topic_clusters (
  id                    INTEGER PRIMARY KEY,
  snapshot_id           INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  kind                  TEXT NOT NULL CHECK (kind IN ('exact_duplicate','near_duplicate','version_family','same_topic')),
  label                 TEXT NOT NULL,
  canonical_doc_id      TEXT,
  authority_gap         INTEGER,                       -- top − second; < 20 ⇒ "competing descriptions"
  explanation           TEXT NOT NULL
) STRICT;
CREATE TABLE topic_cluster_members (
  cluster_id INTEGER NOT NULL REFERENCES topic_clusters(id) ON DELETE CASCADE,
  doc_id     TEXT NOT NULL,
  similarity REAL,                                     -- Jaccard / containment vs canonical
  role       TEXT NOT NULL CHECK (role IN ('canonical','duplicate','superseded_candidate','member')),
  PRIMARY KEY (cluster_id, doc_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE graph_components (                        -- knowledge islands
  snapshot_id  INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  component_id INTEGER NOT NULL,
  node_kind    TEXT NOT NULL, node_id TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, node_kind, node_id)
) STRICT, WITHOUT ROWID;
CREATE TABLE islands (
  snapshot_id INTEGER NOT NULL, component_id INTEGER NOT NULL,
  doc_count INTEGER NOT NULL, file_count INTEGER NOT NULL,
  newest_change_time INTEGER, oldest_change_time INTEGER,
  label TEXT, explanation TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, component_id)
) STRICT;

CREATE TABLE cochange_stats (                          -- decay prediction inputs
  repo_id            TEXT NOT NULL,
  doc_id             TEXT NOT NULL,
  scope_kind         TEXT NOT NULL CHECK (scope_kind IN ('subsystem','file')),
  scope_id           TEXT NOT NULL,
  scope_changes      INTEGER NOT NULL,                 -- commits touching scope's source (doc-only commits excluded)
  co_updates         INTEGER NOT NULL,                 -- … followed by a doc update within window
  missed_since_doc_change INTEGER NOT NULL,
  p_update           REAL NOT NULL,                    -- Beta-smoothed
  lift               REAL NOT NULL,
  through_commit_oid TEXT NOT NULL,
  PRIMARY KEY (repo_id, doc_id, scope_kind, scope_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE health_reports (
  snapshot_id INTEGER NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
  computed_at INTEGER NOT NULL,
  overall     INTEGER NOT NULL,
  metrics     TEXT NOT NULL,                           -- JSON: discoverability, coverage, consistency, traceability,
                                                       --       completeness, maintainability, authority (+ explanations)
  counts      TEXT NOT NULL,                           -- JSON: docs, stale, broken, orphans, dup clusters, unreviewed
  PRIMARY KEY (snapshot_id, computed_at)
) STRICT, WITHOUT ROWID;

CREATE TABLE fs_observations (                         -- plain-folder mode only (no git): observed change log
  repo_id TEXT NOT NULL, path TEXT NOT NULL, observed_at INTEGER NOT NULL,
  change TEXT NOT NULL CHECK (change IN ('created','modified','deleted','renamed')), content_oid TEXT,
  PRIMARY KEY (repo_id, path, observed_at)
) STRICT, WITHOUT ROWID;

-- ── Full-text search (FTS5) ─────────────────────────────────────────────
-- Live text table backing FTS (only contents referenced by a ready snapshot; GC'd otherwise)
CREATE TABLE section_text (
  section_id INTEGER PRIMARY KEY REFERENCES sections(id) ON DELETE CASCADE,
  title TEXT, heading TEXT, body TEXT NOT NULL, path TEXT NOT NULL
) STRICT;
CREATE VIRTUAL TABLE fts_sections USING fts5(
  title, heading, body, path,
  content='section_text', content_rowid='section_id',
  tokenize="porter unicode61 remove_diacritics 2 tokenchars '_'"
);
-- substring / fuzzy path & title lookup (command palette fallback, "*trim*")
CREATE VIRTUAL TABLE fts_paths USING fts5(path, title, tokenize='trigram');
-- symbols: name split on camelCase/snake_case precomputed into name_tokens
CREATE VIRTUAL TABLE fts_symbols USING fts5(name, name_tokens, qualified_name, path UNINDEXED, kind UNINDEXED,
  tokenize="unicode61 tokenchars '_'");
CREATE VIRTUAL TABLE fts_commits USING fts5(subject, body, content='commits', content_rowid='id',
  tokenize="porter unicode61");
-- decisions, ideas, claims: drives "this was previously rejected" lookups
CREATE VIRTUAL TABLE fts_knowledge USING fts5(kind UNINDEXED, key UNINDEXED, title, text,
  tokenize="porter unicode61 remove_diacritics 2");
-- Optional, background: historical section text for time-machine search (populated in P3)
CREATE VIRTUAL TABLE fts_history USING fts5(doc_id UNINDEXED, commit_oid UNINDEXED, heading, body,
  tokenize="porter unicode61 remove_diacritics 2");
```

### 5.4 Schema: `cache.sqlite` (derived, expensive, survives index rebuilds)

```sql
CREATE TABLE ai_analyses (
  id                    INTEGER PRIMARY KEY,
  task                  TEXT NOT NULL,     -- classify_doc|summarize_doc|summarize_section|semantic_diff|extract_decisions|
                                           -- extract_ideas|extract_claims|relate_docs|contradiction|audit_doc|name_cluster
  input_hash            TEXT NOT NULL,     -- sha256(canonical JSON of {content_oids, section ranges, evidence ids, params})
  provider              TEXT NOT NULL,     -- apple.foundation-models | anthropic | openai | ollama | …
  model_id              TEXT NOT NULL,
  model_version         TEXT,              -- OS build / API model snapshot
  prompt_id             TEXT NOT NULL,
  prompt_version        INTEGER NOT NULL,
  output_schema_version INTEGER NOT NULL,
  input_manifest        TEXT NOT NULL,     -- JSON: exactly what was sent (paths, oids, byte ranges) — privacy audit trail
  output                TEXT,              -- JSON (Generable struct)
  status                TEXT NOT NULL CHECK (status IN ('ok','refused','failed','context_overflow','guardrail','unavailable')),
  tokens_in INTEGER, tokens_out INTEGER, duration_ms INTEGER,
  left_device           INTEGER NOT NULL,  -- 1 ⇒ remote provider; requires per-repo consent record
  consent_id            TEXT,              -- ledger consent row authorising it
  created_at            INTEGER NOT NULL,
  last_hit_at           INTEGER NOT NULL,  -- LRU
  UNIQUE (task, input_hash, provider, model_id, prompt_version, output_schema_version)
) STRICT;

CREATE TABLE embeddings (
  owner_kind  TEXT NOT NULL CHECK (owner_kind IN ('section','decision','idea','claim','symbol_doc')),
  owner_key   TEXT NOT NULL,               -- section: '<content_oid>#<ordinal>' (content-addressed)
  model_id    TEXT NOT NULL,               -- e.g. 'apple.nl.contextual.latin@<revision>' (verify identifiers)
  dim         INTEGER NOT NULL,
  vector      BLOB NOT NULL,               -- Float16, L2-normalised
  input_sha256 TEXT NOT NULL,
  created_at  INTEGER NOT NULL,
  PRIMARY KEY (owner_kind, owner_key, model_id)
) STRICT, WITHOUT ROWID;
```

### 5.5 Schema: `ledger.sqlite` (recorded facts, migrated forever)

```sql
CREATE TABLE repositories (
  id             TEXT PRIMARY KEY,         -- UUID
  display_name   TEXT NOT NULL,
  root_path      TEXT NOT NULL,
  bookmark       BLOB,                     -- security-scoped bookmark (move/rename resilience)
  added_at       INTEGER NOT NULL,
  last_opened_at INTEGER,
  settings       TEXT NOT NULL DEFAULT '{}' -- JSON: tracked branches, ignore extras, AI consent, external-link checks …
) STRICT;

CREATE TABLE consents (                     -- explicit, revocable, auditable
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL, kind TEXT NOT NULL CHECK (kind IN
    ('remote_ai_provider','external_link_check','remote_images','companion_sync','icloud_relay','share_annotations')),
  scope TEXT NOT NULL, granted_at INTEGER NOT NULL, revoked_at INTEGER
) STRICT;

CREATE TABLE doc_aliases (
  repo_id TEXT NOT NULL, alias_doc_id TEXT NOT NULL, canonical_doc_id TEXT NOT NULL,
  reason TEXT NOT NULL CHECK (reason IN ('provisional_committed','user_merge_lineage','user_split_lineage')),
  at INTEGER NOT NULL, PRIMARY KEY (repo_id, alias_doc_id)
) STRICT;

CREATE TABLE doc_overrides (                -- human judgement, never written to the repo unless shared
  repo_id TEXT NOT NULL, doc_id TEXT NOT NULL,
  intent TEXT, lifecycle TEXT,
  authority_pin TEXT CHECK (authority_pin IN ('authoritative','not_authoritative')),
  supersedes_doc_id TEXT,
  note TEXT, actor_kind TEXT NOT NULL, actor_id TEXT, at INTEGER NOT NULL,
  PRIMARY KEY (repo_id, doc_id)
) STRICT;

CREATE TABLE finding_states (
  repo_id        TEXT NOT NULL,
  fingerprint    TEXT NOT NULL,
  state          TEXT NOT NULL CHECK (state IN ('confirmed','suspected','historical','intentional_exception',
                                                'dismissed','verified_correct')),
  reason         TEXT,
  evidence_hash  TEXT NOT NULL,             -- state applies while evidence unchanged …
  reopen_on_change INTEGER NOT NULL DEFAULT 1,  -- … unless user said "always"
  actor_kind     TEXT NOT NULL CHECK (actor_kind IN ('human','agent','companion')),
  actor_id       TEXT,
  at             INTEGER NOT NULL,
  PRIMARY KEY (repo_id, fingerprint)
) STRICT;

CREATE TABLE suppressions (                 -- "this doc intentionally describes the old protocol"
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL,
  rule_id TEXT,                             -- NULL ⇒ all rules in category
  category TEXT,
  doc_id TEXT, path_glob TEXT,
  reason TEXT NOT NULL, actor_kind TEXT NOT NULL, at INTEGER NOT NULL, expires_at INTEGER
) STRICT;

CREATE TABLE verifications (
  id                 TEXT PRIMARY KEY,      -- UUID
  repo_id            TEXT NOT NULL,
  doc_id             TEXT NOT NULL,
  claim_key          TEXT,                  -- NULL ⇒ whole document
  section_anchor     TEXT,
  verified_commit_oid TEXT NOT NULL,
  doc_content_oid    TEXT NOT NULL,         -- the doc text that was verified
  worktree_dirty     INTEGER NOT NULL,
  method             TEXT NOT NULL CHECK (method IN ('human_review','agent_verify','test_run','capture','ai_audit_accepted')),
  actor_kind TEXT NOT NULL, actor_id TEXT, note TEXT,
  at                 INTEGER NOT NULL,
  superseded_by      TEXT REFERENCES verifications(id)
) STRICT;

CREATE TABLE verification_dependencies (    -- ★ the documentation dependency LOCKFILE
  verification_id       TEXT NOT NULL REFERENCES verifications(id) ON DELETE CASCADE,
  ordinal               INTEGER NOT NULL,
  dep_kind              TEXT NOT NULL CHECK (dep_kind IN ('file','symbol','doc','literal','config_key','api_op','dependency')),
  path                  TEXT,
  symbol_key            TEXT,
  literal               TEXT,               -- e.g. '0x1F201' must still occur in path
  content_oid           TEXT,               -- file blob at verification
  symbol_signature_hash TEXT,
  symbol_body_hash      TEXT,
  tier                  TEXT NOT NULL,
  PRIMARY KEY (verification_id, ordinal)
) STRICT;

CREATE TABLE agent_sessions (
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL,
  agent_kind TEXT NOT NULL, external_session_id TEXT,
  worktree_path TEXT, branch TEXT,
  started_at INTEGER NOT NULL, ended_at INTEGER,
  head_before_oid TEXT, head_after_oid TEXT,
  source TEXT NOT NULL CHECK (source IN ('hook','mcp','api')),
  report TEXT                               -- JSON: end-of-session reconciliation (docs created/updated/missed)
) STRICT;

CREATE TABLE agent_events (
  id INTEGER PRIMARY KEY, session_id TEXT NOT NULL REFERENCES agent_sessions(id) ON DELETE CASCADE,
  at INTEGER NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('session_start','prompt','tool_use','file_write','query','propose_change',
        'register_decision','supersede','verify','report_unverified','session_end')),
  path TEXT, payload TEXT                   -- JSON (bounded 64 KB)
) STRICT;

CREATE TABLE proposals (                    -- the agent documentation contract
  id TEXT PRIMARY KEY, repo_id TEXT NOT NULL, session_id TEXT,
  kind TEXT NOT NULL CHECK (kind IN ('change','decision','supersede','verification','unverified_report')),
  target_doc_id TEXT, payload TEXT NOT NULL,
  prior_art TEXT,                           -- JSON: previously rejected decisions/ideas we warned about
  status TEXT NOT NULL CHECK (status IN ('pending','accepted','rejected','applied','observed_in_git','expired')),
  reconciled_commit_oid TEXT,
  created_at INTEGER NOT NULL, decided_at INTEGER, decided_by TEXT
) STRICT;

CREATE TABLE inbox_marks (repo_id TEXT NOT NULL, doc_id TEXT NOT NULL, seen_content_oid TEXT NOT NULL,
  at INTEGER NOT NULL, PRIMARY KEY (repo_id, doc_id)) STRICT;

CREATE TABLE api_clients (
  id TEXT PRIMARY KEY, name TEXT NOT NULL,
  token_sha256 BLOB NOT NULL UNIQUE,        -- plaintext shown once, never stored
  scopes TEXT NOT NULL,                     -- 'read,annotate,verify,agent,audit'
  rate_class TEXT NOT NULL DEFAULT 'standard',
  created_at INTEGER NOT NULL, last_used_at INTEGER, revoked_at INTEGER
) STRICT;

CREATE TABLE paired_devices (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, platform TEXT NOT NULL,
  cert_sha256 BLOB NOT NULL UNIQUE,         -- pinned client cert from pairing
  scopes TEXT NOT NULL,                     -- 'read' + optional 'annotate','verify','audit'
  paired_at INTEGER NOT NULL, last_seen_at INTEGER, revoked_at INTEGER
) STRICT;
```

**Effective finding state** (a TEMP view created per reader connection):

```sql
CREATE TEMP VIEW findings_effective AS
SELECT f.*,
       CASE WHEN s.fingerprint IS NOT NULL
             AND (s.reopen_on_change = 0 OR s.evidence_hash = f.evidence_hash)
            THEN s.state ELSE f.default_state END            AS state,
       s.reason AS state_reason, s.actor_kind AS state_actor,
       EXISTS (SELECT 1 FROM ledger.suppressions x
               WHERE x.repo_id = sn.repo_id
                 AND (x.rule_id = f.rule_id OR (x.rule_id IS NULL AND x.category = f.category))
                 AND (x.doc_id = f.subject_id OR x.path_glob IS NOT NULL)          -- glob matched in Swift, cached
                 AND (x.expires_at IS NULL OR x.expires_at > strftime('%s','now')*1000)) AS suppressed
FROM findings f
JOIN snapshots sn ON sn.id = f.snapshot_id
LEFT JOIN ledger.finding_states s ON s.repo_id = sn.repo_id AND s.fingerprint = f.fingerprint;
```

**Sharing annotations with the repo** is opt-in per repo (consent `share_annotations`). Explicit "Export to repository" writes `.repoatlas/annotations.json`: sorted keys, stable ordering, `doc_uid` plus current path for each entry, finding states, suppressions, overrides and verification lockfiles. When that file exists, the indexer reads it as an *input* (ledger rows win on conflict). This is how CI respects intentional exceptions.

```yaml
# .repoatlas/annotations.json excerpt, rendered as YAML for readability
verifications:
  - doc: docs/architecture/can.md          # doc_uid d_7Q2…
    verified_against:
      commit: a83f21d
      at: 2026-11-13T10:02:00Z
      by: human:david
      dependencies:
        - { kind: file,    path: src/engine_controller.cpp, hash: 7f82a1… }
        - { kind: symbol,  key: "src/can_protocol.hpp::CanFrame::decode", signature: 2a901c…, body: 91de0b… }
        - { kind: literal, path: src/trim_broadcast.cpp, literal: "0x1F201" }
```

### 5.6 Embeddings without a vector extension

Embeddings come from `NLContextualEmbedding` (NaturalLanguage, on-device; assets downloaded on demand via `requestAssets`; mean-pool the token vectors; verify dimension and language-script coverage). At ingest they are L2-normalised and stored as Float16. For search, a `VectorIndex` actor memory-maps all vectors of the active snapshot into a contiguous `[Float16]` buffer, converted once to Float32. It computes dot products with Accelerate (`vDSP_mmul` / `cblas_sgemv`). 100k sections × 512 dims ≈ 51 M multiply-adds, well under 10 ms on Apple silicon. Rejected: sqlite-vec / HNSW, which are unnecessary below about 1 M vectors and would force a custom SQLite build.

---

## 6. Observation: FSEvents, ignore rules, reconciliation

### 6.1 Streams

- **One `FSEventStream` per repository**, covering the main worktree root, each linked worktree path, and the git common dir if it lies outside those (it usually doesn't).
- Flags: `kFSEventStreamCreateFlagFileEvents | kFSEventStreamCreateFlagWatchRoot | kFSEventStreamCreateFlagUseCFTypes | kFSEventStreamCreateFlagUseExtendedData` (the extended data includes the inode, which helps rename pairing; verify availability on 26). Latency is 0.1 s. Delivery uses `FSEventStreamSetDispatchQueue` (not run loops).
- `FSEventStreamSetExclusionPaths` (up to 8 paths) for the heaviest roots: `node_modules`, `.build`, `DerivedData`, `build`, `dist`, `target`, `.venv`, `Pods`, chosen per repo by size at add time.
- `sinceWhen = repositories.fsevents_last_id` on relaunch, so events that happened while we were closed are replayed. When `FSEventsCopyUUIDForDevice` changes, or we receive `kFSEventStreamEventFlagEventIdsWrapped`, we replay nothing and **reconcile** instead.

### 6.2 Event handling

```
C callback ─► prefilter (allocation-free byte-prefix checks against an ignore trie)
           ─► flags: MustScanSubDirs | UserDropped | KernelDropped | RootChanged | ItemRenamed
                 ├─ *Dropped / MustScanSubDirs ⇒ mark subtree dirty → reconcile(subtree)
                 ├─ RootChanged ⇒ resolve bookmark → relocate or mark repo missing
                 └─ ItemRenamed pairs (same inode within batch) ⇒ rename hint (lineage)
           ─► AsyncChannel<RawBatch>  ─► Debouncer
```

**Storm mode.** If more than 5,000 paths arrive within 2 s (an `npm install`, a branch switch, `git clean`), stop tracking individual paths. Record the set of top-level dirty directories, wait for 1.5 s of quiet, and then reconcile those directories as a single P1 job. A `git checkout` is detected from `.git/HEAD` or reflog changes, which turns the whole storm into a **snapshot switch** (§8), much cheaper than reprocessing files.

**Git metadata signals** (watched inside the common dir): `HEAD`, `logs/HEAD` (appended on every commit, checkout or reset, which is the best single trigger), `refs/**`, `packed-refs`, `worktrees/*/HEAD`, `index` (stage changes for the "uncommitted" overlay). We ignore `objects/**`, which matters most for avoiding noise.

### 6.3 Ignore rules

We use **git as the oracle** wherever possible:
- Enumeration uses `git ls-files -z --cached --others --exclude-standard -s` (tracked files come with blob OIDs from the index; untracked-but-not-ignored files are included). This matches git's semantics exactly, including nested `.gitignore`, `.git/info/exclude` and `core.excludesFile`.
- Live events: if a path is not already known as tracked, it is answered by a **long-lived `git check-ignore --stdin -z --verbose --non-matching`** process with `GIT_FLUSH=1`, so answers stream per path. Results are cached per directory. A change to any `.gitignore` invalidates the cache.
- Always ignored on top of git: `.git/`, our own `.repoatlas/cache` (if ever created), files over 5 MB (knowledge) or 2 MB (source), binary files (NUL sniff in the first 8 KB), Git LFS pointer files (`version https://git-lfs` header, so they are skipped and labelled as such).
- `.atlasignore` (optional, gitignore syntax) lets users exclude vendored docs **without** changing `.gitignore`. Settings can also hold per-repo extra globs in the ledger, so the user never has to edit a file.
- **Plain folders** (no git) use our own gitignore-compatible matcher (`AtlasCore.GitIgnoreMatcher`, tested against git's behaviour on a fixture corpus). It runs in degraded mode: no history, and `fs_observations` serves as the timeline.

### 6.4 Reconciliation (the safety net; FSEvents is not an audit log)

| Trigger | Action |
|---|---|
| Launch (after first frame) | Replay FSEvents since the last id. If that is impossible, run a **fast reconcile** |
| Every 10 min while the app runs, on wake (`NSWorkspace.didWakeNotification`), on volume mount | Fast reconcile |
| Dropped/MustScanSubDirs flags | Subtree reconcile |
| Daily (`NSBackgroundActivityScheduler`, interval 24 h) | **Deep reconcile**: rehash all worktree knowledge files, verify every `snapshot_files` row, garbage-collect unreferenced contents |

A **fast reconcile** runs `git status --porcelain=v2 -z --untracked-files=all` plus `git ls-files -s -z`. It diffs the (path, oid) set against `snapshot_files` and enqueues only the differences. On a 50k-file repo this takes about 150–400 ms, because git's own index stat cache (and `core.fsmonitor`, if the user enabled it) does the heavy lifting. All git calls run with `GIT_OPTIONAL_LOCKS=0`, so `git status` never rewrites `.git/index` behind the user's back.

### 6.5 Large repos, many repos, worktrees

- Memory stays flat because enumeration *streams* (we parse `-z` output incrementally from the pipe and never hold 50k paths as one string).
- Source files go into `snapshot_files` immediately (a cheap row each). **Symbols are extracted lazily in priority order:** files referenced by docs first, then files in subsystems that have docs, then the rest by recent churn. Repos with more than 200k source files get symbol extraction only for referenced files plus subsystem entry points (configurable).
- **Worktrees** are discovered via `git worktree list --porcelain -z` whenever `worktrees/` changes in the common dir. Each worktree becomes a `worktree` snapshot that overlays the default branch. Adding a linked worktree's path directly as a "repository" is normalised to its parent repository.
- **Submodules** are listed as linked repositories ("Add submodule as repository?") and are not indexed implicitly.
- **Symlinks** are never followed outside the repo root. Symlinked docs inside the repo are indexed once at their real path and alias the link path.
- **Multiple repos:** watching is unlimited, but cold indexing runs one repo at a time at full width. The other repos keep P1 live updates.

---

## 7. The git engine

### 7.1 Decision: the git CLI, wrapped carefully

**Rejected: libgit2 / SwiftGit2.** The original SwiftGit2 is effectively unmaintained, SPM support lives in forks, and newer wrappers (SwiftGitX, swift-libgit2) are young. libgit2 also lags git on worktree edge cases, SHA-256 object format, partial clones, `core.fsmonitor`, `includeIf` config, and the exact rename heuristics users see in `git log`. Its main advantage, avoiding spawn cost, we recover with long-lived batch processes. **Rejected:** bundling a git binary (GPL compliance, and config parity breaks).

**Discovery order:** user setting → `$SHELL -lc 'command -v git'` (cached; captures Homebrew/asdf/mise paths) → `/opt/homebrew/bin/git` → `/usr/local/bin/git` → `/usr/bin/git`, the last only if `xcode-select -p` succeeds, so we never trigger the CLT install dialog unexpectedly. Require **git ≥ 2.36** (`cat-file --batch-command`). Onboarding shows a clear fix-it if that isn't available.

**Invocation contract:**

```
env:  GIT_OPTIONAL_LOCKS=0  GIT_TERMINAL_PROMPT=0  GIT_PAGER=cat  LC_ALL=C  GIT_FLUSH=1 (streaming cmds)
args: git -C <worktree> --no-pager -c core.quotepath=off -c color.ui=never -c log.showSignature=false <cmd> … -z
```

**The repo is read-only to us.** No `fetch`, no `gc`, no `commit-graph write`, no `maintenance`, and nothing that writes `.git/index`. (We *benefit* from the user's commit-graph and fsmonitor if they exist, because git uses them automatically.) The only repo writes the app ever makes are user-initiated file saves in the editor and consented hook installs.

### 7.2 Components

| Component | Command(s) | Notes |
|---|---|---|
| `ObjectReader` (pool of 2 per repo) | `git cat-file --batch-command` | Long-lived. Request `contents <oid>` / `info <oid>`, then parse `<oid> <type> <size>\n<bytes>\n`. Commands are pipelined and `flush`ed in batches of 64. ~20–50 µs per small blob. |
| `TreeLister` | `git ls-tree -r -z --full-tree -l <commit>` | Full file set of a commit snapshot (time machine, new branch snapshot). Streams. |
| `IndexLister` | `git ls-files -z -s --cached --others --exclude-standard` | Worktree enumeration with index OIDs |
| `StatusReader` | `git status --porcelain=v2 -z --untracked-files=all --no-renames` | Uncommitted overlay. Renames are paired by us using blob OIDs. |
| `TreeDiffer` | `git diff-tree -r -z --raw -M50% <a> <b>` | Branch overlay vs default (the merge-base aware variant uses `<mergebase> <tip>`) |
| `HistoryWalker` | `git log --raw --numstat -z -M50% --no-abbrev --format=<NUL-delimited> <tips> ^<last_walked>…` | Incremental: only commits not reachable from the previous tips. One pass yields commits, file statuses, OIDs and numstat. |
| `DocHistoryWalker` | `git log --follow` is **not** used (single path, slow). Instead we use the full `HistoryWalker` output plus our own lineage builder | Lineage across renames + heuristics (§7.3) |
| `RefReader` | `git for-each-ref -z --format=…` + `git symbolic-ref refs/remotes/origin/HEAD` | Default branch detection |
| `WorktreeReader` | `git worktree list --porcelain -z` | |
| `Blamer` | `git blame --porcelain --incremental -w -M -C <rev> -- <path>` | On demand (provenance panel, claim origins). Cached by `(content_oid, rev)` in memory (LRU 64) and summarised into `evidence(kind='blame')` for claims |
| `Grepper` | `git grep -z -n -F --cached -e L1 -e L2 … <tree-ish> -- <paths>` | Literal evidence for claims (e.g. `0x1F201`), batched per snapshot and cached by `(tree_oid, literal)` |
| `MergeChecker` | `git merge-base <a> <b>`, `git merge-base --is-ancestor`, `git rev-list --count` | "merged into main?", "ahead/behind" |
| `IgnoreOracle` | `git check-ignore --stdin -z -v -n` (long-lived) | §6.3 |

**Parsing:** every command uses `-z` with fixed NUL-delimited `--format` fields, parsed from `FileHandle.bytes` (AsyncBytes) by a small state machine. Nothing is parsed with regexes over human-readable output.

### 7.3 History, renames and lineage

1. **Cold walk:** we walk the default branch first (`--first-parent`, newest first), so the timeline is usable within seconds and fills backwards. All tracked refs follow (`--all` restricted to tracked refs, minus already-walked commits). About 100k commits stream in roughly 20–40 s on Apple silicon (verify on the reference corpus), stored as ~300 B/commit plus file rows.
2. **Incremental:** on a `logs/HEAD` or refs change, run `git log <new tips> ^<old tips>`. This handles rebases and force-pushes. Commits that become unreachable are flagged by a periodic `git rev-list --all` reachability sweep (P3).
3. **Lineage builder** (per knowledge path):
   - git rename (`R` status at ≥ 50% similarity) → `document_paths.via='git_rename'` (direct).
   - **Rewrite-and-rename heuristic:** in one commit (or within 3 commits by the same author or agent) path A is deleted and path B is added, both are knowledge files, and *either* MinHash Jaccard ≥ 0.30, *or* identical H1 title, *or* B's filename stem equals A's stem with a version token removed → link the lineage at `via='lineage_heuristic'` (structural, confidence = max(similarity, 0.6 if title equal)). The UI offers "These are different documents" (ledger `user_split_lineage`).
   - Copies (`C`) never merge lineage. A copy is a *new* doc with a `DERIVED_FROM` edge.
4. **Agent attribution** (per commit, in order; the first match wins and is recorded in `agent_rule`):
   1. A ledger `agent_sessions` record whose window and worktree contain the commit (strongest; comes from hooks).
   2. Trailers: `Co-Authored-By: Claude …` / `noreply@anthropic.com`; body line `Generated with [Claude Code]`.
   3. Known bot or agent author identities for Codex, Cursor, Copilot coding agent and Gemini (**verify current signatures**; the list is data-driven in `AgentSignatures.json` so it can be updated without code changes).
   4. Otherwise human. We never guess "agent" from writing style.
5. **Bursts:** 3 or more knowledge docs created within 30 min on one branch with the same `agent_kind` → a `doc_bursts` row (powers "bursts of AI-generated documentation").

### 7.4 Section-level diffs (deterministic semantic-diff substrate)

Given two contents (both parsed and cached by OID), sections are aligned in four passes:

1. Equal `section_path` → pair.
2. Equal `anchor` among the remaining sections → pair (a heading moved under a new parent).
3. Remaining sections with the same `level` and SimHash Hamming distance ≤ 10 (of 64) → pair as **renamed/moved heading**.
4. Leftovers → `added` / `removed`.

For each pair: `body_sha256` equal → unchanged. Otherwise **modified**, with a line diff via Swift's `CollectionDifference` (computed on demand for display). On top of the alignment we compute **entity deltas**, all deterministic:
- **Claims:** same `claim_key` with a different `value_signature` → "**Changed:** broadcast rate `10 Hz` → `20 Hz`". New or removed keys → claim added/removed.
- **Links and mentions:** added or removed referenced files and symbols ("no longer mentions `legacy_gateway.cpp`").
- **Decisions and ideas:** status changes (accepted → superseded).
- **Tasks:** newly checked or unchecked boxes ("4 tasks completed").

This `ChangeReport` (a Sendable struct) feeds the timeline rows ("3 sections changed, 4 tasks completed") without AI. Ava's layer then adds concept-level sentences ("polling → event-driven"), cached per `(old_section_hash, new_section_hash, prompt_version)` and labelled **AI interpretation**.

### 7.5 Performance tricks summary

- **Content-addressed parsing:** a blob is parsed once, ever. Branch switches and history browsing mostly hit the cache.
- **Delta snapshots:** a branch snapshot costs one `diff-tree` plus parsing only the changed blobs.
- **Process reuse:** batch readers and check-ignore are long-lived. Short commands run under a pool cap so we never fork-bomb on a branch storm.
- **No `git log --follow`** and no per-file history spawns: one streamed walk serves every document.
- **Numstat is computed in the same pass** as `--raw`, so freshness churn needs no extra diffs. Churn between an arbitrary baseline and the tip is summed from `commit_files` along the first-parent path, which is approximate but fast. An exact `git diff --numstat <base> <tip> -- <deps>` runs only when the user opens the explanation.

---

## 8. Branch-aware indexing model

### 8.1 Which snapshots exist

| Snapshot | Created when | Content |
|---|---|---|
| **Default** (`is_default=1`) | Always | Tip of the default ref (`origin/HEAD` → `main`/`master`/`trunk`). Full `snapshot_files` rows. |
| **Worktree** (one per worktree) | Always, for each worktree | That worktree's HEAD tree **plus uncommitted changes**, stored as an overlay vs default (`diff-tree default..HEAD` ∪ `status`) |
| **Tracked branch** | Auto: branches with commits in the last 14 days that touch knowledge files (cap 8, most recent first); manual: user pins | Overlay vs default |
| **Commit** (time machine) | On demand ("View repository at…", "At release v1.2") | Overlay vs default (or full if the overlay would exceed 30% of files); LRU cap 5; `evicted` after 1 h unused |

Overlay depth is always ≤ 1: a worktree's overlay is computed directly against default, combining branch and uncommitted changes, so lookups are a single `UNION ALL` with `NOT EXISTS`. Findings, scores and relationships are computed **fully for Default and the active Worktree**, and **incrementally only for overlay paths** on other snapshots. Inherited findings are copied by fingerprint, so a branch shows the same health as main except where it differs.

### 8.2 The UI's active scope

- The window has a **Scope** control in the toolbar: `Telltale ▸ main (worktree: ~/code/telltale) ● 3 uncommitted`. It defaults to the worktree the user added. A switcher lists worktrees (with agent badges), tracked branches, and "Pick a commit or tag…".
- Changing the scope is instant: it swaps `SnapshotID` in the environment, and every `ValueObservation` restarts with the new parameter.
- **"Not yet in main"** is a first-class sidebar item. For each non-default snapshot, docs whose `diverges_from_default ∈ {added, modified}` are grouped by worktree or branch: "**agent/can-decoder** · Claude Code · 3 new, 1 modified · 2 days · ahead 12 / behind 3". It also shows a **doc divergence** finding when the same doc was modified on both sides since the merge-base (deterministic). Conflicting *claims* across branches (same `claim_key`, different `value_signature`) are flagged deterministically too.
- When a branch merges (`is_ancestor(branch_tip, default_tip)`), its overlay docs move into "Recently merged" for 7 days, after which the snapshot is retired if it is no longer tracked.

### 8.3 Time machine semantics

"What did we believe the architecture was in February?" resolves to the commit snapshot at `git rev-list -1 --before=<date> <default>`. Contents for that tree are mostly cached already, because historical blobs were parsed during backfill (P3) when they belong to knowledge files. Authority and lifecycle are recomputed *as of that snapshot*, using only facts available at that commit, plus ledger verifications whose `verified_commit_oid` is an ancestor. Findings in historical snapshots are labelled "as of <date>". They are never surfaced as current problems.

---

## 9. Markdown: parsing, sections, frontmatter

### 9.1 Parser

**apple/swift-markdown** (now under `swiftlang/`, a cmark-gfm wrapper: GFM tables, task lists, strikethrough, autolinks, `SourceRange` on every node; verify footnote support and the latest tag). One parse per content OID gives a `ParsedDocument`:

- **Sections:** an ATX/Setext heading starts a section, running until the next heading of the same or higher level. Level-0 preamble. `section_path` joins ancestor headings with " › ".
- **Anchors:** a **GitHub-compatible slugger** (lowercase; strip everything except letters, digits, spaces, `-` and `_`; spaces → `-`; duplicates get `-1`, `-2`, …). We also accept explicit `{#custom-id}` and `<a name/id>` anchors. This is unit-tested against a corpus of GitHub-rendered headings.
- **Links:** inline, reference (resolved through definitions), images, autolinks, raw HTML `<a href>`/`<img src>`, **wikilinks** `[[Page]]` / `[[Page#Heading|alias]]` (custom post-pass over text nodes, outside code), and **mentions**: inline code spans or plain tokens that look like repo paths (`src/foo/bar.cpp`, matching the snapshot's file set by suffix) or code symbols (`parse_packet_v2()`, `CanFrame.decode`, matched against `fts_symbols`). Mentions are **structural** tier unless written as real links.
- **Code blocks:** language info string, line ranges. `mermaid` blocks are tagged. ` ```math `, `$$…$$` and inline `$…$` are detected by a conservative post-pass (it requires non-space after the opening `$` and before the closing `$`, and is never applied inside code).
- **Tasks:** `- [ ]` and `- [x]` counts per section.
- **Frontmatter:** a leading `---\n…\n---` is parsed with **Yams** into a JSON-compatible tree. TOML `+++` frontmatter is parsed with tree-sitter-toml into key paths (a safe subset). Parse errors are kept (`frontmatter_error`) and reported as an info finding, never fatal. Recognised keys: `title`, `status`, `type|kind|category`, `tags`, `supersedes`, `superseded_by`, `last_verified`, `verified_commit`, `owner`, `created_by`, `decision`, `date`. Unknown keys are kept and searchable.
- **Claims candidates** (§12.9) are extracted from paragraph and list-item text.

Rejected: `AttributedString(markdown:)` (no block source ranges, limited GFM), Ink/Down (no source ranges, weaker GFM), MarkdownUI (SwiftUI views; can't do TextKit-level selection or highlighting).

### 9.2 The section model is the unit of everything

The section is the unit for findings anchors, claim locations, duplicates (section-level SimHash), diffs, AI chunking (it fits the on-device context budget: Ava's chunker splits sections over ~1,500 tokens at paragraph boundaries), search hits, and companion deep links (`atlas://repo/<id>/doc/<doc_uid>#<anchor>`).

---

## 10. Rendering and editing

### 10.1 Decision: a native TextKit 2 reader (NSTextView with `NSTextLayoutManager`), no WKWebView for documents

| Criterion | Native TextKit 2 | WKWebView |
|---|---|---|
| Selection, copy, Look Up, Services, Writing Tools (read-only `.limited`), Accessibility, VoiceOver rotor by heading | Native, free | Web semantics; mixed results |
| Find (`NSTextFinder` find bar, ⌘F/⌘G, highlight-all) | Native | Separate implementation; doesn't match the system |
| Claim and finding highlighting with a gutter | Rendering attributes plus custom `NSTextLayoutFragment` drawing margin badges | JS/CSS overlays that must be kept in sync |
| Scroll-sync with the editor | Exact: both sides map to `SourceRange` | Heuristic via injected line markers |
| Memory and launch | One process, viewport layout (only visible fragments laid out) | WebContent process of ~50–100 MB per view, white flash risk |
| Look and feel | Exactly the system typography, Dynamic Type equivalents, Liquid Glass chrome next to real text | "Web page in a window": the thing we must not ship |
| Mermaid / math | Need help (below) | Easy |

**Hybrid for the hard blocks:**
- **Mermaid:** one shared **offscreen `WKWebView`** owned by `MermaidRenderer` (an actor that hops to the main actor for WebKit). The bundled `mermaid.min.js` (MIT; pinned version in Resources) is loaded via `loadHTMLString` with `baseURL: nil`, `WKWebsiteDataStore.nonPersistent()`, and a `WKContentRuleList` that blocks all network loads. It renders to SVG, then `takeSnapshot(with:)` produces an image at 2× for display, cached in memory and on disk by `sha256(source + theme + mermaid_version)`. It appears as an `NSTextAttachment` image. Clicking opens a zoomable interactive sheet (a live WKWebView, created only on demand). Node labels are also parsed deterministically from flowchart and sequence syntax so diagrams take part in mentions ("architecture diagrams containing it", used by simulations).
- **Math:** native typesetting via **SwiftMath** (verify current maintenance; it is an iosMath port producing CoreText output) as inline attachments that align to the baseline. If it proves inadequate, KaTeX goes through the same offscreen WebKit snapshot pipeline.
- **Tables:** **do not use `NSTextTable`**, which forces TextKit 1 compatibility mode. Render them as attachment views (`NSTextAttachmentViewProvider` hosting a SwiftUI `Grid` in `NSHostingView`), with horizontal scrolling for wide tables, "Copy as Markdown / TSV" in the context menu, and per-cell text selection inside the grid.
- **Code blocks:** attributed text inside the main flow (so they stay selectable and findable), with a background drawn by a custom layout fragment, a language badge and a copy button overlay. Syntax highlighting uses **tree-sitter highlight queries via SwiftTreeSitter**, with colours from `AtlasDesign` tokens. Unknown languages render plain.
- **Images:** repo-relative images load from disk (path-checked so they stay inside the repo root). **Remote images are not loaded by default** (privacy and tracking pixels): a placeholder with "Load remote images for this repo" stores a consent.
- **HTML blocks:** a safe subset is rendered natively (`<details>/<summary>` as a disclosure attachment, `<br>`, `<sup>/<sub>`, `<kbd>`, `<img>`, `<a>`). Anything else is shown as a dimmed source block. We never execute HTML.

**Pipeline:** `ParsedDocument` → `RenderService` builds a `RenderDocument` (Sendable: `[RenderBlock]`, each with attributed runs, a `SourceRange` and an attachment descriptor) off the main actor. On the main actor it is installed into `NSTextContentStorage`. Documents of 10k+ lines open in about 100 ms because TextKit 2 lays out only the viewport. Overlays (claims, findings, search hits, diff highlights) are **rendering attributes** on `NSTextLayoutManager`, so they toggle without re-rendering. Gutter badges come from a `NSTextLayoutManagerDelegate` that supplies a custom `NSTextLayoutFragment` subclass for paragraphs that carry findings.

**iOS reuse:** `AtlasRender` compiles the same `RenderDocument` builder for UIKit, using `UITextView` (TextKit 2) and the same attachment providers. The companion renders Markdown *locally* from the raw text in the Reader feed, so rendering matches on both platforms and the feed stays small.

### 10.2 Editor

- An `NSTextView` (TextKit 2) holding the source text, with **incremental highlighting via tree-sitter-markdown + tree-sitter-markdown-inline through Neon**, plus injected grammars for fenced code. The structural re-parse with swift-markdown runs on a 250 ms idle debounce to refresh the outline, link diagnostics (squiggles for broken links and anchors, computed against the live snapshot) and the split preview.
- **Split view and scroll sync:** map the editor's top visible line to the `RenderBlock` with that source line, then to `NSTextLayoutManager.textLayoutFragment(for:)` frame, and scroll the reader. The reverse direction works the same way. Sync is throttled to display frames.
- **Writing Tools:** `.complete` in the editor, `.limited` in the reader.
- **Saving safely next to agents:** we keep the on-disk `content_oid` from load. On save, if the disk hash differs (an agent wrote the file meanwhile), show a merge banner ("Changed on disk by Claude Code 12 s ago: Compare · Keep mine · Take theirs"). Writes are atomic (temp file + `rename`), preserve permissions and xattrs, and honour the file's line endings and trailing newline. We never auto-save over an external change.
- Edits reach the index through FSEvents like any other change. There is no special path, so behaviour stays the same whoever writes the file.

---

## 11. Source code symbols and the indexing adapter protocol

### 11.1 Tree-sitter

**SwiftTreeSitter** (runtime binding and query API) with grammar SPM packages. Symbols come from each grammar's standard **`queries/tags.scm`** (`@definition.function`, `@definition.class`, `@definition.method`, `@reference.call`, …). Where a grammar lacks good tags, we ship our own queries (`AtlasSource/Queries/<lang>/tags.scm`).

**v1 languages (15):** Swift, TypeScript, TSX, JavaScript, Python, Go, Rust, C, C++, Java, Kotlin (symbols); Markdown + inline (editor), JSON, YAML, TOML, Bash (structure and highlighting). Verify each grammar's SPM availability. Missing grammars are vendored as C sources in a `TreeSitterGrammars` target.

**Fallback** for any other text source file: a `HeuristicExtractor` with line-anchored regexes per language family (`func|def|fn|class|struct|interface|type|enum`). Its symbols are marked `extractor='heuristic@1'`, so edges to them are at most **structural** tier.

**Per symbol** we store the name, qualified name (container chain), kind, line range, signature text, a whitespace-insensitive `signature_hash`, and a whitespace- and comment-insensitive `body_hash` (built from the node's token stream, skipping comment nodes). The difference between signature and body changes drives freshness drift (§12.4) and lockfile checks.

**Throughput:** parsing is pure CPU. With 8 workers, 50k files averaging 8 KB (~400 MB) takes about 30–60 s, including blob loads (measure: the target is in §15). It is lazily prioritised (§6.5).

### 11.2 The `KnowledgeAdapter` protocol

```swift
public protocol KnowledgeAdapter: Sendable {
    static var id: AdapterID { get }                 // "markdown", "openapi", "agent-instructions", …
    static var version: Int { get }                  // bump ⇒ affected contents re-extract (by content_oid)
    /// Cheap: path + first 4 KB. Highest score wins; ties → registration order.
    func match(path: RepoPath, sniff: ByteSniff) -> AdapterMatch?
    /// Pure function of (bytes, path, context). No I/O, no global state ⇒ cacheable by content_oid.
    func extract(_ input: AdapterInput) throws -> AdapterOutput
}

public struct AdapterOutput: Sendable {
    public var title: String?
    public var sections: [SectionRecord]             // may be empty for config files
    public var links: [LinkRecord]                   // links + mentions
    public var symbols: [SymbolRecord]               // endpoints, config keys, dependencies, tests
    public var entities: [EntityRecord]              // api_op, config_key, dependency, decision, idea, instruction
    public var claims: [ClaimCandidate]
    public var facts: [Fact]                         // typed key/values: "node.engines" = ">=20", "python" = "3.12"
    public var intentHints: [IntentHint]             // adapter-level classification evidence
}
```

Adapters are **compiled in** (no dynamic plugin loading in v1, for signing and notarization reasons and security). Adding an adapter changes no schema: it produces generic records, entities and relationships.

| Adapter | Matches | Extracts |
|---|---|---|
| `markdown` | `*.md, *.markdown, *.mdx` (MDX: JSX blocks treated as opaque) | Everything in §9 |
| `agent-instructions` | `AGENTS.md`, `CLAUDE.md` (any depth), `.claude/**/*.md`, `.cursorrules`, `.cursor/rules/*.mdc`, `.github/copilot-instructions.md`, `GEMINI.md`, `.windsurfrules` (verify list) | Markdown extraction + **instruction entities** (imperative bullet lines: "Always…", "Never…", "Use X for Y") and `INSTRUCTS` edges to paths/symbols. Intent `agent_instructions`, highest blast radius. |
| `adr` | Markdown under `docs/adr|docs/decisions|architecture/decisions`, or `ADR-?\d+` / `\d{4}-.*\.md` with an ADR structure | Decision entity: Title, Status, Date, Context, Decision, Consequences; MADR "Considered Options" / "Pros and Cons" → `decision_options`; "Superseded by ADR-x" → `SUPERSEDES` |
| `openapi` | YAML/JSON with top-level `openapi:` or `swagger:` | `api_op` entities (`GET /v1/trim`), schema names; links to `x-` source hints |
| `config` | `*.yaml, *.yml, *.json, *.toml, .env.example` (not secrets: `.env` is never read) | Key paths as `config_key` symbols (top 3 levels), so docs mentioning `trim.max_rate` link to them |
| `manifest` | `package.json`, `Package.swift`, `Package.resolved`, `Cargo.toml`, `go.mod`, `pyproject.toml`, `requirements*.txt`, `Gemfile`, `build.gradle(.kts)`, `CMakeLists.txt` | `dependency` entities + **facts** (engines, toolchain versions, scripts). Facts power contradiction checks such as an install guide saying "Node 18" while `engines.node` is `>=20` |
| `tests` | Path patterns (`*Tests.swift`, `test_*.py`, `*.test.ts`, `*_test.go`, …) + tree-sitter test-function queries | `test` symbols; `TESTS` edges to symbols named in test names; "functionality present in tests but undocumented" |
| `mermaid` | `.mmd`, `.mermaid` + fenced blocks (from the markdown adapter) | Node and edge labels → mentions |
| `code-comments` | Source files (via tree-sitter comment nodes) | `DECISION:` / `ADR:` / `WHY:` / `NOTE(decision)` comments → decision candidates; `TODO|FIXME|HACK` → ideas (`open_question`/`deferred`); doc comments → `symbol_doc` text (embeddable) |
| `commit-messages` | (virtual: commits) | `Decision:` trailers, conventional `docs:` commits, `Reverts` lineage → decisions/ideas evidence |

### 11.3 Show me its documentation / Show me its implementation

These are both pure queries over `relationships` in the active snapshot:
- **File or symbol → docs:** inbound `REFERENCES|DOCUMENTS|DESCRIBES|MENTIONS|INSTRUCTS` from `doc` nodes, plus docs `MEMBER_OF` the same subsystem (structural), plus semantic neighbours (labelled). Ranked by tier, then authority, then freshness.
- **Doc → implementation:** outbound edges to `file|symbol|api_op|config_key|test`, plus the subsystem's entry points (symbols with the highest inbound reference counts) when the doc only names the subsystem.
- Available in the UI (context menus, ⌘⇧D / ⌘⇧I), the API (`/v1/files/documentation`, `/v1/documents/{id}/implementation`), MCP, and Finder/IDE via a `atlas://` URL scheme.

---

## 12. Deterministic engines (concrete algorithms)

The same rules apply to every engine. Each is a **pure function over store records** (`AtlasEngines` has no I/O). Each is versioned (`rule_id@version`) and returns its explanation alongside its result. Each runs incrementally over a **dirty set**, the docs and files touched by the last batch plus their one-hop neighbours. A rebuild run twice must produce byte-identical results (§16.3).

### 12.1 Link checker

```
resolve(link, fromDocPath, snapshot):
  if external URL            → external_unchecked   (never fetched unless consent 'external_link_check')
  p = percentDecode(stripQuery(target))
  base = p.hasPrefix("/") ? repoRoot : dirname(fromDocPath)        // GitHub semantics
  candidate = normalize(base + p)                                  // collapse ./ ../ ; reject escapes ⇒ outside_repo
  if wikilink: candidate = uniqueStemMatch(p) ?? ambiguous(candidates)
  if exists(candidate, snapshot):                                  // effective file set (overlay-aware)
      if anchor: anchorExists(candidate, anchor) ? ok : missing_anchor   // anchors from sections + explicit ids
      else ok
  elif existsCaseInsensitive(candidate): case_mismatch             // works on APFS, breaks on GitHub/Linux
  elif candidate is ignored-by-git and exists on disk: ignored_target
  elif dirExists(candidate): ok if README/index inside, else ok (directory link)
  else missing_file  → also: search doc lineage — if target was RENAMED, suggestion "now at docs/new.md"
```

Findings: `integrity.broken_link@1` (medium), `integrity.broken_anchor@1` (low), `integrity.case_mismatch@1` (medium: "works on your Mac, broken on GitHub"), `integrity.link_to_renamed@1` (medium, with an exact fix suggestion), and `integrity.missing_reference@1` for path or symbol **mentions** that no longer resolve (high when the doc's intent is architecture/spec/api/agent_instructions, else medium). **Reverse invalidation:** when a doc's anchor set or path changes, every inbound link is re-resolved via `links_target` and the inverted anchor index. This keeps the incremental cost at O(affected).

### 12.2 Orphans and reachability

- **Roots R:** `README*` at any depth ≤ 2, `docs/index.md|README.md`, `SUMMARY.md`, nav entries from `mkdocs.yml` / `docusaurus` sidebars / `.vitepress` config (read by the config adapter), agent instruction files, and ADR directories that contain an index or are listed by README.
- **Orphan** (`orphan.no_inbound@1`, low): a doc with in-degree 0 from other docs (excluding self-links), from code comments and from instruction files.
- **Unreachable** (`orphan.unreachable@1`, info): not reachable from R within the doc→doc link graph (BFS).
- **Exempt by intent:** changelog, agent_instructions, readme, ADRs inside an ADR directory, and session notes (which are flagged by a separate rule, "temporary documents never finalised": session_notes or investigation, not changed for more than 30 days, never linked).

### 12.3 Duplicate detection

| Level | Method | Threshold | Output |
|---|---|---|---|
| Exact | `normalized_sha256` equality | equal | `exact_duplicate` cluster (high if both are authoritative-looking) |
| Doc overlap | **MinHash**, 128 hash functions (seeded 64-bit mixers over 5-word shingles of lowercased, punctuation-stripped tokens). **LSH:** b = 32 bands × r = 4 rows, so the candidate threshold is ≈ (1/32)^(1/4) ≈ 0.42 | Jaccard estimate J ≥ 0.50 "substantial overlap"; J ≥ 0.80 "near duplicate". **Containment** `|A∩B|/|A|` ≥ 0.70 → "A is mostly contained in B" | `near_duplicate` cluster plus the "68% overlap" figure (containment of the smaller doc, computed exactly on shingle sets for candidates) |
| Section | **SimHash**, 64-bit over TF-weighted 3-word shingles, sections ≥ 40 words. **LSH:** 4 bands of 16 bits (pigeonhole: Hamming ≤ 3 ⇒ at least one equal band) | Hamming ≤ 3 → duplicate section; 4–6 → similar section (shown only in the doc inspector, not as a finding) | Section-level "this section also appears in X › Y" |
| Version family | Filename stem normalisation: drop tokens `{new, old, final, latest, updated, revised, draft, wip, copy, backup, v\d+, \(\d+\), \d{8}, \d{4}-\d{2}-\d{2}}`, then compare stems within the same directory or subsystem | equal normalised stem | `version_family` cluster: `architecture.md`, `-new`, `-final`, `-final-v2` |
| Same topic | Jaccard of outbound referenced files/symbols ≥ 0.6 **and** heading-term cosine ≥ 0.5 **and** same intent | both | `same_topic` cluster: candidates for the (AI) contradiction check, labelled structural |

Thresholds are constants in `DuplicateRules.swift`, tuned against the entropy corpus (§16) to precision ≥ 0.95 at the "near duplicate" level. Every cluster's explanation lists the measured J, containment and the shared sections.

### 12.4 Freshness score (explicit formula)

**Baseline `b`:** the newest ledger verification of this doc whose `verified_commit_oid` is an ancestor of the snapshot tip. Otherwise the doc's `last_changed_commit_id` in this snapshot. Otherwise its creation.

**Dependencies `D`:** outbound doc→file/symbol edges with weights: direct w = 1.0, structural w = 0.5, semantic w = 0.15 (only when AI is enabled; always shown separately). If a lockfile exists, its entries are included at w = 1.0.

**Per-dependency drift** `δ_d ∈ [0,1]`:
- File: `δ = min(1, Δlines_d(b→tip) / max(20, 0.3 · lines_d(b)))`, where Δ comes from `commit_files` numstat sums.
- Symbol: 0 if `body_hash` is unchanged; 0.5 if the signature is unchanged but the body changed; 1.0 if the signature changed. Deleted counts as missing (below), not as drift.

**Churn** `C = Σ w_d·δ_d / Σ w_d` (0 when D is empty).

**Penalties:**

| Signal | Points |
|---|---|
| P_churn | `40 · C` |
| P_missing | `min(40, 15 · missing_direct + 6 · missing_structural)`: referenced file or symbol deleted |
| P_links | `min(15, 3 · broken_links + 2 · broken_anchors)` |
| P_related | `min(10, 2.5 · n)`, where n = linked docs (either direction) with ≥ 20% of sections modified since b, or that became superseded |
| P_age | `15 · (1 − 2^(−t/h)) · (0.4 + 0.6·C)`, where t = days since b and h = half-life by intent: philosophy 1440, specification 720, decision 720, architecture 180, setup/guide 120, api_reference 90, investigation 60, plan 45, session_notes 14, other 180. Age alone can cost at most 6 points when nothing around the doc changed, so "old ≠ stale". |

`Freshness = clamp(0, 100, round(100 − ΣP))`. Bands: **≥ 80 fresh · 60–79 aging · 40–59 needs review · < 40 stale.**

**Not applicable** (`freshness = NULL`, band `n/a`, Age shown alone): changelog, meeting_notes, session_notes, archived, superseded, docs with an `intentional_exception`/`historical` state on the staleness rule, and snapshots in the past. **Plans** show `completion = tasks_checked / tasks_total` instead, and a plan with completion ≥ 0.9 and no edits for 30 days raises `lifecycle.plan_probably_completed@1` ("consider archiving"; never automatic).

**Explanation output** (stored in `doc_scores.explanation`, rendered by the "Why?" popover, returned by the API):

```json
{
  "score": 42, "band": "needs_review", "rule": "freshness@3",
  "baseline": { "kind": "last_change", "commit": "a83f21d", "date": "2026-10-23", "age_days": 21 },
  "signals": [
    { "id": "churn",   "points": 22.0, "detail": "8 of 11 dependencies changed (weighted drift 0.55)",
      "top": [ { "path": "src/engine_controller.cpp", "tier": "direct", "drift": 1.0, "lines": "+212 −98" } ],
      "evidence": [ 1182, 1183 ] },
    { "id": "missing", "points": 30.0, "detail": "2 referenced symbols no longer exist",
      "items": [ "parse_packet_v1()", "src/legacy/gateway.cpp" ], "evidence": [ 1190, 1191 ] },
    { "id": "links",   "points": 3.0,  "detail": "1 broken internal link" },
    { "id": "related", "points": 2.5,  "detail": "PROTOCOL_REFERENCE.md changed 40% of its sections" },
    { "id": "age",     "points": 0.9,  "detail": "21 days; architecture half-life 180 d; damped by churn" }
  ],
  "not_considered": [ "semantic relationships (AI disabled)" ],
  "validity": { "state": "evidence_broken", "reason": "2 missing direct references" }
}
```

### 12.5 Validity (kept separate from freshness)

| State | Rule (deterministic unless noted) |
|---|---|
| `verified_current` | Verification exists **and** every lockfile entry still matches: file blob equal, or (for symbols) signature and body hash equal, or the literal still occurs in its path |
| `drifted` | Verification exists and ≥ 1 entry mismatches (listed individually: "`CanFrame.decode` body changed since verification") |
| `evidence_broken` | Any direct dependency is missing, or any claim has lost all of its direct evidence |
| `unknown` | None of the above (the honest default) |
| `suspected_inaccurate` | **AI hypothesis**: an audit (Ava) produced evidence-cited findings. Always labelled, never shown as confirmed |

### 12.6 Intent classification heuristics (before any AI)

**Taxonomy:** `readme, architecture, design_proposal, decision, specification, api_reference, guide_setup, plan, todo, investigation, session_notes, agent_instructions, changelog, meeting_notes, test_docs, research, policy, other`.

Each class accumulates evidence weights. The highest score wins, with `confidence = s₁ / (s₁ + s₂ + 1)`.

| Evidence | Weight | Examples |
|---|---|---|
| Frontmatter `type/kind/category` maps to a class | +6 (decisive) | `type: adr` |
| Exact filename | +5 | `README` → readme, `CHANGELOG|HISTORY|RELEASES` → changelog, `AGENTS|CLAUDE|GEMINI|copilot-instructions` → agent_instructions, `TODO` → todo |
| Directory | +3 | `adr/`, `decisions/` → decision; `rfcs/`, `specs/` → specification; `plans/` → plan; `research/`, `investigations/` → investigation; `notes/`, `sessions/`, `scratch/` → session_notes; `meetings/` → meeting_notes |
| Filename tokens | +2 each | `PLAN|ROADMAP|MILESTONE` → plan; `INVESTIGATION|ANALYSIS|SPIKE|FINDINGS|RESEARCH` → investigation; `PROTOCOL|SPEC|RFC|FORMAT` → specification; `ARCHITECTURE|OVERVIEW|SYSTEM` → architecture; `DESIGN|PROPOSAL` → design_proposal; `SETUP|INSTALL|GETTING_STARTED|ONBOARDING|HOWTO` → guide_setup; `API|ENDPOINTS|REFERENCE` → api_reference; `SESSION|NOTES|SCRATCH|WIP` → session_notes |
| Structure | +1 to +3 | ADR headings (Status, Context, Decision, Consequences) +3 → decision; task-list density > 30% of list items → plan +2; Hypothesis/Findings/Conclusion/Next steps → investigation +2; field/offset/byte tables, hex literals → specification +2; Prerequisites/Install + shell code blocks → guide_setup +2; HTTP verbs + paths → api_reference +2; dated headings ("## 2026-11-12") → session_notes/meeting_notes +2; version headings ("## [1.2.0]") → changelog +3 |
| Modality ratio | +1 | Future/proposal modals (`will, should, we propose, could`) per sentence > 0.15 → design_proposal; present-tense descriptions → architecture |

If confidence < 0.6, the doc is queued for on-device classification (P4). The AI label is stored with `intent_basis='ai_hypothesis'` and replaces the heuristic only for display. Its badge reads "AI-suggested". A user choice (`doc_overrides`) always wins.

### 12.7 Lifecycle inference (no manual upkeep)

The order of precedence is: user override → frontmatter `status` → explicit supersession (another doc `SUPERSEDES` this one: `superseded`) → path in `archive/|old/|deprecated/|attic/` (`archived`) → plan completion rule (`completed`) → `needs_review` if freshness < 40 or validity is `evidence_broken` or `drifted` → `draft` if created by an agent less than 7 days ago with no inbound links and no human commit since → otherwise `active`.

### 12.8 Authority and supersession

```
A = 50
  + 30 frontmatter status ∈ {authoritative, active, accepted, current}    | −30 if ∈ {draft, proposed, wip}
  + 15 linked from a root (README / index / nav / agent instructions)
  + min(15, 5·log2(1 + inbound_doc_links))
  + 10 verified_current   | −10 drifted   | −15 evidence_broken
  − 20 path ∈ archive|old|deprecated|legacy|attic   | −15 path ∈ tmp|scratch|notes|sessions|wip
  − 10 loser within a version family (winner = most inbound links, tie → most recent content change)
  +  5 last content change by a human (non-agent commit)
  + (freshness − 50) / 10                                    // ±5, only when freshness applies
  cap 10 if lifecycle ∈ {superseded, archived};  pins: authoritative ⇒ 100, not_authoritative ⇒ 0
A = clamp(0, 100, A)
```

Within each `topic_cluster`, docs are ranked by A. If `top − second < 20`, raise `authority.competing_descriptions@1` (medium; high when both are architecture or agent_instructions). Agents reading through MCP always get `authority_rank` and `canonical_doc_id` with every result.

**Supersession inference:**
- **Direct:** frontmatter `supersedes/superseded_by`, an ADR "Superseded by", or a link whose surrounding sentence contains `supersed|replac|obsolet|deprecat|see instead`.
- **Structural** ("probably supersedes"): same version family **or** a near-duplicate cluster, where B was created after A's last change and A has not changed since B's creation.

### 12.9 Claims and evidence

- **Extraction (rule `claims.checkable@1`):** a sentence in a non-code block that contains ≥ 1 *checkable token*: a code identifier (code span or symbol-like token), a repo path, a number with a unit (`10 Hz`, `250 ms`, `8 bytes`, `115200 baud`), a hex literal, a version, an endpoint (`GET /v1/x`), a config key, or a CLI flag. Sentences of 300 characters or more are split at semicolons. The masked normalised text gives `claim_key`; the unmasked tokens give `value_signature`.
- **Evidence linking:** identifiers and paths resolve to symbols or files (direct, `symbol_match`). Literals are searched with `git grep -F` in (a) the doc's direct dependencies (direct, `literal_match`), then (b) the doc's subsystem (structural). Tests whose names contain the identifier give `TESTS` evidence. A ledger verification covering the claim gives `verification` evidence.
- **Findings:** `provenance.claim_lost_evidence@1` (high when it was verified): a literal or identifier that was present at verification or at the doc's last change is now absent. `consistency.claim_value_conflict@1`: two docs whose claims share masked text and tokens but differ in values ("10 Hz" vs "20 Hz" for the same CAN id). Both are deterministic. Semantic contradictions are AI hypotheses.

### 12.10 Subsystems and concepts (the knowledge-first spine)

**Subsystems** (deterministic and stable):
1. **Module roots from manifests:** SwiftPM targets (`Package.swift` parsed with tree-sitter-swift for `.target(name:path:)`; default `Sources/<name>`), `package.json` workspaces, Cargo workspace members, `go.mod` modules plus `cmd/*` and `internal/*`, `pyproject` packages, CMake `add_library/add_executable` directories, Gradle `include`.
2. **Otherwise, directory segmentation:** expand "container" directories (`src, Sources, lib, packages, apps, internal, pkg, modules, services, components`). A directory becomes a subsystem if it holds ≥ 6 source files and between 1% and 40% of the repo's source files. Larger directories split into their children. Stop when the chosen set covers ≥ 80% of the source files. The rest go to "Other".
3. **Doc attachment** (`entity_members`): weight per doc → subsystem = Σ over references into the subsystem (link 1.0, path mention 0.8, symbol mention 0.6, title/heading token = subsystem name 0.3, located inside the subsystem directory +1.0). A doc is a member wherever its share ≥ 0.25 (a doc can belong to several), and is "cross-cutting" if it has no share ≥ 0.25.
4. **Naming:** manifest target name, then the humanised directory name (`engine_trim` → "Engine Trim"), then (optionally) an AI title labelled "AI-suggested".
5. **Key** = root path slug (`engine/trim`), so it is stable across rebuilds.

**Concepts:** for docs with no or weak code attachment, build a doc–doc similarity graph (an edge when MinHash J ≥ 0.25 **or** they share ≥ 2 high-IDF heading terms **or** link each other). Run **deterministic label propagation** (iterate nodes in sorted `doc_uid` order, 10 rounds, ties broken by the lexicographically smallest label). Clusters with ≥ 2 docs become concepts, labelled by their top-3 TF-IDF heading n-grams and keyed by the medoid doc. Glossary terms (bold or defined terms appearing in ≥ 3 docs) become concept nodes with `MENTIONS` edges.

**Coverage:** a subsystem's coverage is `documented` if it has ≥ 1 member doc with a direct edge and freshness ≥ 60, `thin` if it has only structural members, and `missing` if it has none. The Systems page and the coverage map are just this table.

### 12.11 Decisions, ideas, and the "previously rejected" warning

- **Decisions** come from the ADR adapter (direct), headings matching `/^(decision|decided|we (chose|decided)|rationale|why we)/i` with the following paragraph (structural), `Decision:` commit trailers (direct), `DECISION:` code comments (direct), agent `register_decision` (ledger proposal; status `proposed` until it is observed in git or accepted), and AI extraction from investigations (hypothesis).
- **Ideas** come from sections titled `Alternatives|Options considered|Rejected|Not chosen|Future work|Open questions|Deferred|Parking lot|Out of scope`, from list items in those sections, from MADR non-chosen options, from unchecked tasks in plans marked `completed` (→ `abandoned`), and from `TODO|FIXME` comments (→ `open_question`/`deferred`). **Revisit conditions** are matched with patterns (`revisit (when|if|once)…`, `until …`, `blocked on …`, `once … is available`).
- **Prior-rejection check** (`POST /v1/proposals/check`, MCP `check_prior_decisions`): the proposal text is matched against `fts_knowledge` (BM25) ∪ embeddings (cosine ≥ 0.78) over decisions with status `rejected|superseded` and ideas with status `rejected|abandoned|deferred`. The top 5 are returned with their original reasoning, source location and revisit condition. Retrieval is deterministic and AI only optionally judges "is this the same idea?" (labelled). Each warning is recorded in `proposals.prior_art`.

### 12.12 Impact analysis and simulation

```swift
/// Seeds: changed files/symbols from a commit, a range (main..HEAD), a working-tree diff, or a hypothetical.
func impact(seeds: [NodeRef], snapshot: SnapshotID, maxDocHops: Int = 2) -> ImpactReport {
    var best: [NodeRef: (score: Double, tier: Tier, path: [EdgeID])] = [:]
    var frontier = Heap<(Double, NodeRef, Tier, [EdgeID])>(seeds.map { (1.0, $0, .direct, []) })   // max-heap
    while let (s, node, tier, path) = frontier.popMax() {
        guard s >= 0.15, (best[node]?.score ?? 0) < s else { continue }
        best[node] = (s, tier, path)
        for e in reverseEdges(into: node, snapshot)                        // who points at me?
            where e.type in [.references, .documents, .describes, .mentions, .instructs, .memberOf, .dependsOn] {
            let hopDecay = (e.srcKind == .doc && node.kind == .doc) ? 0.6 : 1.0   // doc→doc propagation fades
            guard docHops(path) < maxDocHops || node.kind != .doc else { continue }
            frontier.insert((s * e.confidence * hopDecay, e.src, min(tier, e.tier), path + [e.id]))
        }
    }
    return rank(best.filter { $0.key.kind == .doc },
                by: { $0.score * (0.5 + authority($0.doc)/200) * intentSensitivity($0.doc) })
        .grouped(by: \.tier)                                              // Direct / Structural / Semantic
}
```

`intentSensitivity`: agent_instructions 1.3, api_reference/specification 1.2, architecture 1.1, guide 1.0, plan 0.6, changelog/session_notes 0.2. Every result carries its **edge path**, so the UI can show *why* a doc is affected ("TRIM_CONTROL.md → links → engine_controller.cpp").

**Simulation** ("what if we removed or renamed X?") uses the same traversal on a hypothetical delta, plus deterministic consequences:
- **Remove:** links that would break (list), docs that would lose their only direct evidence, subsystems whose coverage would drop to `missing`, decisions or ideas that mention X, and Mermaid diagrams containing X's label.
- **Rename:** an exact **edit list** (every link, path mention and symbol mention with file:line and the replacement text), shown as a patch preview the user may copy or apply. It is never applied automatically. Applying it is an explicit editor action across files, with undo.

### 12.13 Knowledge islands

Build an undirected graph whose nodes are docs, subsystems and concepts, and whose edges are **direct + structural only** (semantic edges are excluded, so islands can't be "bridged" by AI guesses). Run union-find to get connected components. An **island** is a component with ≥ 2 docs that contains no root (§12.2) and no subsystem with coverage `documented`. Singletons are orphans and are reported separately. Islands are ranked by `doc_count × recency` and labelled with concept terms. The explanation lists the component's members and "nearest mainland" (the shortest semantic-edge distance, shown as a hint only).

### 12.14 Knowledge decay prediction (co-change statistics)

For each doc D and each scope S it depends on (each member subsystem, plus each direct file dependency), walking first-parent history of the default branch:
- `n` = commits that change S's source files and are not doc-only commits.
- `k` = of those, commits after which D changed within the window: the same commit, or within the next 5 first-parent commits, or within 7 days, whichever comes first.
- `p = (k + 1) / (n + 4)`: a Beta(1, 3) prior, pessimistic about coupling until proven.
- `lift = p / p_D`, where `p_D` is D's base update rate per commit. This guards against docs that change on every commit, such as CHANGELOG.
- `m` = S-changing commits since D last changed.
- **Decay risk** `= 1 − (1 − p)^m`, reported only when `n ≥ 5` and `lift ≥ 1.5`.

**Sensitivity** (`p`) sets *monitoring priority* (the inbox order and alert eligibility). **Risk** is a prediction, shown with its sentence: "Updated after 8 of 10 past changes to Engine Trim (80%). Engine Trim has changed 3 times since. Likely needs review." It is **not** folded into the freshness score (observed ≠ predicted). The intent prior (the expected-stability table in ideas.more.md) seeds `p` for docs with `n < 5`.

### 12.15 Health and quality benchmarking (all deterministic, each with an explanation)

| Metric | Definition (0–100) |
|---|---|
| Discoverability | % of non-exempt docs reachable from roots within 3 hops × 0.7 + % with a title and summary paragraph × 0.3 |
| Coverage | Source-line-weighted % of subsystems with coverage `documented` (thin counts half) |
| Consistency | `100 · (1 − (open claim_value_conflicts + competing_descriptions + unresolved dup clusters) / max(1, topic clusters))` |
| Traceability | % of claims with ≥ 1 direct supporting evidence |
| Completeness | Pass rate of per-intent checklists (setup: prerequisites + a code block; ADR: status/context/decision; API: an example per endpoint; spec: a units table) |
| Maintainability | `100 − penalties` (docs > 3k words with < 5 sections, orphan ratio, duplicate ratio, temp docs older than 30 days) |
| Authority | % of topic clusters with a clear canonical doc (gap ≥ 20) |

`Overall = round(0.15·D + 0.2·Cov + 0.15·Cons + 0.15·Tr + 0.1·Comp + 0.1·Maint + 0.15·Auth)`. This is the menu bar's "87/100". The report exports as Markdown or PDF (repository due diligence) and through `GET /v1/health/report`.

### 12.16 Memory capsules and handover (generated views, never stored truth)

`capsule(subsystem, budget_tokens = 4000)` is a deterministic query composition with a greedy token packer (tokens estimated as bytes/4; Ava may swap in the model's tokenizer count):

1. Header: name, root paths, status (from coverage, freshness and open findings), snapshot and generation.
2. Summary: the lead paragraph of the canonical member doc (direct). Optional AI summary, marked.
3. Decisions: accepted ones (newest first, one line each with source), then rejected ones with their reasons ("don't redo").
4. Canonical docs (path, intent, freshness, one line each). Superseded docs are listed only as "don't use".
5. Source entry points: the top 8 symbols by inbound references, plus the main files.
6. Open questions and deferred ideas with revisit conditions.
7. Known findings ≥ medium (unsuppressed).
8. Recent changes: the last 10 commits touching the subsystem, plus docs changed in the last 30 days.
9. Agent instructions that `INSTRUCTS` paths in this subsystem.

Each item carries `source` (path#anchor or commit) and `basis`. The capsule has a `capsule_hash` over its inputs, so agents can cache it, and it is served as Markdown or JSON over API and MCP. **Handover** = capsule (budget 12k) + risks (decay risk, drifted verifications, islands touching the subsystem) + history (decision timeline) + "who/what maintained it" (human and agent commit shares).

### 12.17 Inbox and alert rules (deterministic triggers)

**Inbox** = docs whose current `content_oid` ≠ `inbox_marks.seen_content_oid`, and whose change is "significant": new, or ≥ 15% of lines changed, or ≥ 1 section added or removed, or a changed claim value, or an intent or lifecycle change. Each item shows its deterministic suggestions (likely duplicate of X, probably belongs in `docs/protocols` based on the directory of its strongest-linked docs, looks temporary, appears to supersede Y).

**Alerts** (notifications, menu bar badge, daily summary). Each has its own rule id, can be muted per repo, and is rate-limited to 1 per rule per repo per hour:
- An authoritative doc (rank 1, A ≥ 70) gained a `missing_reference`.
- An agent session created ≥ 3 docs that are near duplicates of existing docs.
- A verified claim lost its evidence.
- More than 20 unreviewed investigations or session notes.
- A doc was renamed while inbound links still point to the old path.
- Agent instruction files contradict an authoritative doc (only when AI flagged it; labelled).

---

## 13. The local HTTP Knowledge API, MCP, and the companion transport

### 13.1 One service layer, many transports

```
                   ┌──────────────────────── KnowledgeService (AtlasService) ────────────────────────┐
                   │ async, Sendable DTOs (generated from openapi.yaml) · scopes checked here         │
                   │ queries: search, documents, history, diff, relationships, impact, capsules …     │
                   │ commands: setFindingState, verify, proposals, audits(job), agent events          │
                   └──────▲────────────────▲──────────────────▲─────────────────────▲─────────────────┘
                          │ in-process     │ HTTP/1.1 UDS     │ HTTP/1.1 TCP        │ HTTPS (mTLS) LAN
                    SwiftUI app       atlas CLI,         IDE extensions,       iPhone/iPad Reader
                    (commands only;   atlas mcp          CI scripts, custom    (Reader feed subset)
                     reads via DB)    (trusted peer)     tools (bearer token)
```

**Decision: Hummingbird 2 + swift-openapi-generator (spec-first).** `AtlasProtocol/openapi.yaml` is the contract. The generator produces `APIProtocol` (which the server implements by delegating to `KnowledgeService`) and a typed `Client` (which the CLI and MCP helper use over the UDS transport). **Rejected:** a hand-rolled HTTP server on `NWListener`. HTTP/1.1 parsing, chunking, keep-alive and SSE are a security surface we shouldn't write ourselves. **Rejected:** Vapor, which is heavier and adds no value here. Hummingbird is a structured-concurrency rewrite on SwiftNIO; it serves the same router on several listeners. Verify UDS binding support in Hummingbird 2's server configuration. The fallback is a NIO `ServerBootstrap.bind(unixDomainSocketPath:)` hosting the Hummingbird responder.

### 13.2 Listeners and security model

| Listener | Bind | Authentication | Exposed routes |
|---|---|---|---|
| **UDS** | `~/Library/Application Support/RepoAtlas/run/atlas.sock`, dir `0700`, socket `0600` | Same-user filesystem permission. We **also** check the peer with `getsockopt(LOCAL_PEERPID)` and verify that the peer's code signature matches our team ID (`SecCodeCopyGuestWithAttributes` + designated requirement), unless it is an unsigned dev build | All, including token management (`/v1/clients`) |
| **TCP** | `127.0.0.1` and `::1` only, port `47821` (fallback: next free port in 47821–47830). Never `0.0.0.0` | `Authorization: Bearer <token>`. Tokens are 32 random bytes, base64url, and only their SHA-256 is stored. Each token has scopes. | All except token management |
| **TLS (companion)** | LAN interfaces, opt-in ("Allow iPhone & iPad"), advertised via Bonjour `_repoatlas._tcp` (DNS-SD `DNSServiceRegister`; verify the chosen API) | **Mutual TLS** with certificates pinned at QR pairing (Theo owns the pairing UX). The client cert hash is checked against `ledger.paired_devices` | Reader-feed routes and the companion's few command routes only |

**Hardening for the TCP listener** (browsers and other local processes can reach loopback):
- **DNS-rebinding defence:** reject any request whose `Host` is not `127.0.0.1:<port>`, `[::1]:<port>` or `localhost:<port>`.
- **CSRF defence:** reject requests that carry an `Origin` header unless the origin is on an explicit allowlist (empty by default). No CORS headers are ever sent. `text/plain` and form POSTs are refused (JSON only).
- Bodies are capped at 1 MB. Request timeouts are 30 s, with SSE exempt but heart-beated.
- Discovery file `~/.repoatlas/endpoint.json` (`0600`): `{ "version": 1, "port": 47821, "pid": 1234, "uds": "…/atlas.sock" }`. It never contains a token.
- Token issuance: `atlas auth new --name vscode --scopes read,agent` (over UDS), or Settings ▸ Integrations ▸ "New client token…". The plaintext is shown once.

**Scopes:** `read` (queries), `annotate` (finding states, suppressions, overrides), `verify` (create verifications), `agent` (sessions, events, proposals, prior-art checks), `audit` (starts AI work, which costs battery and may use remote providers per consent). New tokens default to `read,agent`.

**Rate limits** (token bucket per client): standard reads 20 rps with burst 40; search 10 rps; impact and simulation 2 rps; `audit` 6 per hour (jobs are queued, `202 Accepted`). UDS clients are exempt from read limits. A misbehaving client gets `429` with `Retry-After` and a debug-inspector counter.

### 13.3 Routes (`/v1`, additive-only; breaking changes → `/v2`)

Common parameters: `repo` (id or path), `snapshot` (`default` | `active` | `worktree:<id>` | `branch:<name>` | `commit:<oid>`), and cursor pagination (`cursor`, `limit` ≤ 500). Every response carries `ETag: "<repo>-<generation>"` and `X-Atlas-Generation`. **Every derived object includes a `provenance` block**: `{ basis: deterministic|heuristic|ai_hypothesis, rule, evidence[], ai: {model, prompt_version}? }`.

```
GET  /v1/status                                   version, repos, index state (no auth on UDS; read on TCP)
GET  /v1/repositories
GET  /v1/repositories/{repo}/snapshots
GET  /v1/repositories/{repo}/documents            ?intent=&lifecycle=&q=&sort=&cursor=
GET  /v1/documents/{doc}                          ?include=sections,links,scores,findings,claims
GET  /v1/documents/{doc}/content                  ?format=markdown|render-json
GET  /v1/documents/{doc}/history
GET  /v1/documents/{doc}/diff                     ?from=<oid>&to=<oid>&level=section|semantic
GET  /v1/documents/{doc}/relationships            ?tier=direct,structural
GET  /v1/documents/{doc}/freshness                (score + explanation JSON §12.4)
GET  /v1/documents/{doc}/implementation           "show me its implementation"
GET  /v1/files/documentation                      ?path=src/x.cpp | ?symbol=…   "show me its documentation"
GET  /v1/search                                   ?q=&mode=exact|semantic|hybrid&kinds=doc,section,symbol,decision
GET  /v1/findings                                 ?severity>=&state=&category=&subject=
PUT  /v1/findings/{fingerprint}/state             [annotate] {state, reason, reopen_on_change}
POST /v1/suppressions                             [annotate]
GET  /v1/subsystems  ·  GET /v1/subsystems/{key}
GET  /v1/subsystems/{key}/capsule                 ?budget=4000&format=md|json
GET  /v1/subsystems/{key}/handover
GET  /v1/concepts  ·  GET /v1/islands
GET  /v1/decisions                                ?status=&subsystem=&since=
GET  /v1/decisions/{key}                          (options, alternatives, supersession chain)
GET  /v1/ideas                                    ?status=deferred,rejected,open_question
GET  /v1/knowledge/unresolved                     open questions + unverified claims + deferred ideas
GET  /v1/impact                                   ?commit= | ?range=main..HEAD | ?paths=
POST /v1/simulations                              {op: remove|rename, target, to?}
GET  /v1/health  ·  GET /v1/health/report         (benchmark metrics §12.15)
POST /v1/verifications                            [verify] {doc, claim_key?, note} → lockfile entries
POST /v1/audits                                   [audit] → 202 {job}
GET  /v1/jobs/{id}
POST /v1/agent/sessions  ·  POST /v1/agent/sessions/{id}/events  ·  POST /v1/agent/sessions/{id}/end   [agent]
POST /v1/proposals                                [agent] {kind: change|decision|supersede|unverified_report}
POST /v1/proposals/check                          [agent] prior-rejection check (§12.11)
GET  /v1/events                                   SSE: generation, findings.changed, inbox.changed, job.updated
GET  /reader/v1/feed                              [companion] ?since=<generation> → changesets (§13.5)
```

Excerpt of the spec (shape only):

```yaml
openapi: 3.1.0
info: { title: RepoAtlas Knowledge API, version: 1.0.0 }
servers: [ { url: http://127.0.0.1:47821/v1 } ]
security: [ { bearer: [] } ]
paths:
  /files/documentation:
    get:
      operationId: getFileDocumentation
      parameters:
        - { name: repo, in: query, required: true, schema: { type: string } }
        - { name: path, in: query, schema: { type: string } }
        - { name: symbol, in: query, schema: { type: string } }
        - { name: snapshot, in: query, schema: { type: string, default: active } }
      responses:
        "200": { content: { application/json: { schema: { $ref: "#/components/schemas/DocumentationHits" } } } }
components:
  securitySchemes: { bearer: { type: http, scheme: bearer } }
  schemas:
    Provenance:
      type: object
      required: [basis, rule]
      properties:
        basis: { type: string, enum: [deterministic, heuristic, ai_hypothesis] }
        rule:  { type: string }
        evidence: { type: array, items: { $ref: "#/components/schemas/EvidenceRef" } }
        ai: { $ref: "#/components/schemas/AIRef" }
```

### 13.4 MCP helper (`atlas mcp`)

- An stdio MCP server built with the official Swift SDK (pinned exactly because it is pre-1.0). Claude Code registers it with `claude mcp add repoatlas -- atlas mcp`, and other agents use the equivalent config (Ava owns the tool UX and descriptions).
- **Every MCP tool maps 1:1 to an `operationId`**, implemented by calling the generated client over UDS. A unit test asserts that every tool has an operation and that the input schemas match. Examples: `search_documentation` → `search`, `get_document` → `getDocument`, `find_documentation_for_symbol` → `getFileDocumentation`, `get_capsule` → `getSubsystemCapsule`, `check_prior_decisions` → `checkProposal`, `propose_change` / `register_decision` / `supersede` → `createProposal`, `verify` → `createVerification`, `report_unverified` → `createProposal(kind: unverified_report)`.
- **Repo inference:** the MCP process's cwd → `git rev-parse --show-toplevel` → the matching registered repo. If none matches, it returns an actionable error ("Add this repository in RepoAtlas"). The active snapshot is the worktree at the cwd, so **an agent in a worktree automatically sees its own branch's knowledge**.
- **App not running:** `atlas mcp` launches the app hidden (`open -g -j`) and waits up to 5 s for the socket. If the user disabled that, it serves read-only results from a headless index.

### 13.5 Companion transport (Mac side of Theo's design)

The companion is a dumb reader, so the Mac produces a **Reader projection**: a denormalised, read-only SQLite schema (`AtlasReaderFeed`) per repo. It covers two snapshots (default + active worktree) and contains: `r_documents` (doc_uid, path, title, intent, lifecycle, freshness, validity, authority, **raw Markdown** compressed with LZFSE, summary), `r_sections`, `r_findings` (effective state, explanation), `r_timeline` (revisions joined with commit metadata and change reports), `r_edges` (direct + structural doc↔doc and doc↔file), `r_subsystems` + capsules (pre-rendered Markdown), `r_decisions`, `r_ideas`, and `r_health`.
- **Sync:** `GET /reader/v1/feed?since=<generation>` returns ordered changesets (upserts and deletes keyed by stable IDs). The iOS side applies them transactionally into its own GRDB database. A full snapshot (bootstrap) is about 15–40 MB for 5k docs after LZFSE. Images referenced by docs are fetched on demand and cached.
- **The companion's few commands** (each justified in Theo's doc) map to existing scoped routes: set a finding state (`annotate`), "I've reviewed this: mark verified" (`verify`; the Mac computes the lockfile against its HEAD), and "Run audit on my Mac" (`audit`, queued). Nothing else.
- Off-LAN relay (iCloud) is an **upload** to the user's own iCloud, so it requires a `companion_sync`/`icloud_relay` consent. That decision belongs to Theo and the synthesis.

---

## 14. CLI, CI checks, git hooks, menu bar and alerts

### 14.1 `atlas` (one binary; ArgumentParser)

```
atlas status                                     app/index state for the repo at cwd
atlas search "engine trim" [--mode hybrid] [--json]
atlas doc <path|doc_uid> [--freshness] [--history] [--json]
atlas docs-for <path|symbol>                     show me its documentation
atlas impl-for <doc>                             show me its implementation
atlas impact [--commit X | --range main..HEAD | --staged | --paths a b] [--json]
atlas simulate remove|rename <target> [--to new] [--patch]
atlas capsule <subsystem> [--budget 4000] [--format md|json]
atlas check [--base origin/main] [--fail-on critical|high|medium|never] [--rules +integrity,-orphan]
            [--format text|json|sarif|github] [--headless] [--index-dir DIR]
atlas verify <doc> [--claim KEY] [--note "..."]
atlas hooks install|uninstall [--pre-commit] [--pre-push]    explicit opt-in, shows the diff first
atlas agent-event <session-start|tool-use|session-end> --agent claude-code   (reads hook JSON on stdin)
atlas auth new|list|revoke
atlas ledger export|import [--repo .]
atlas index rebuild|stats|inspect
atlas mcp                                        stdio MCP server
```

Exit codes: `0` ok · `1` findings at or above the threshold · `2` usage · `3` index unavailable or internal error · `4` auth.

### 14.2 `atlas check` for CI (deterministic only, by design)

- **Headless mode** builds an ephemeral index (in `--index-dir`, default `$TMPDIR/atlas-<hash>`) from the checkout. No app, no AI, no network. Mac CI and, as a goal, Linux CI (§2.2) both work.
- **Diff-scoped:** when `--base` is given, it indexes both `base` and `HEAD` (the base snapshot comes from `git ls-tree`, and the content cache is shared), then reports **only findings whose fingerprint is new in HEAD**. Legacy debt never fails a PR.
- **Respects intentional exceptions** from `.repoatlas/annotations.json`, if the team chose to commit it.
- **The documentation quality gate** (ideas.md §5) is rule `agent.source_without_docs@1`. It fires when a diff touches more than N = 15 source files in subsystems that have member docs, and none of those docs changed. Default severity is `medium` (warn), **not fail**. The PR can satisfy it explicitly with a commit trailer `Docs-Not-Needed: <reason>`. The decision is explicit, as the source asks.
- **Formats:** `sarif` (GitHub code scanning; locations at doc file:line), `github` (`::warning file=…,line=…::` annotations), `json`, `text`.

```yaml
# .github/workflows/docs.yml (example we generate on request; never written silently)
jobs:
  docs:
    runs-on: macos-15            # or ubuntu-latest once the Linux build is verified
    steps:
      - uses: actions/checkout@v4
        with: { fetch-depth: 0 } # history needed for freshness & renames
      - run: brew install --cask repoatlas   # provides `atlas`
      - run: atlas check --base origin/${{ github.base_ref }} --fail-on high --format sarif > atlas.sarif
      - uses: github/codeql-action/upload-sarif@v3
        with: { sarif_file: atlas.sarif }
```

### 14.3 Git hooks (optional, opt-in, non-blocking by default)

- `atlas hooks install --pre-push` shows the exact file contents and asks for confirmation, then writes `.git/hooks/pre-push`: `atlas check --base @{push} --fail-on never --format text || true`. If a hook already exists, or `core.hooksPath` is set (husky, lefthook), it **refuses to modify it** and prints the line to add.
- Hooks are a convenience only. The app learns about commits through FSEvents on `logs/HEAD` anyway.

### 14.4 Menu bar, notifications and the daily summary

- A `MenuBarExtra` (`.window` style) shows the aggregate health ring for the selected repo, changes awaiting review, broken references, potentially stale docs, active agent sessions, and "Index: idle · 148 docs". Kenji owns the visuals. Data comes from `health_reports` and `IndexActivity`.
- Notifications use `UNUserNotificationCenter`, with categories per alert rule (§12.17) and actions "Open", "Mute rule for repo".
- The **daily summary** uses `NSBackgroundActivityScheduler` (interval 24 h, tolerance 1 h, at about 09:00 local) to compute a `health_reports` row and post one summary notification ("Telltale: 87 → 84. 3 docs drifted, 2 new investigations"). The summary is suppressed if nothing changed.

---

## 15. Performance budgets

Reference hardware: an M2 MacBook Air (8 cores, 16 GB) is the floor; M4 Pro is typical. **Reference corpus:** the entropy fixture at `--profile large` (5,000 docs, 50,000 source files, 30,000 commits, 6 branches, 2 worktrees) plus one pinned large real repo.

| Metric | Budget | How we meet it |
|---|---|---|
| Launch to an interactive window with the last state (warm) | **≤ 400 ms** (cold process ≤ 900 ms) | Open the DB read-only and restore the window from cached rows. No git, FSEvents or parsing before the first frame. Watchers start in a `.utility` task after `onAppear`. No synchronous bookmark resolution on main. |
| Cold index: first useful UI (doc list, titles, search on titles) | **≤ 3 s** | Stream `ls-files`; titles from the first 4 KB of each doc; `fts_paths` filled first |
| Cold index: all docs parsed, links resolved, FTS ready | **≤ 20 s** | 5k docs × ~3 ms parse across 6–7 workers ≈ 2.5 s CPU. Writes are batched (500 per transaction) and FTS is bulk-loaded and then `optimize`d. |
| Cold index: symbols for doc-referenced files plus subsystems | **≤ 45 s** | Lazy tiering (§6.5), tree-sitter in parallel |
| Cold index: everything incl. all symbols and default-branch history | **≤ 3 min**; full history of all tracked refs ≤ 6 min (background) | First-parent walk first, numstat in the same pass, P3 lane |
| Incremental: doc save → updated reader, findings, scores in the UI | **p95 ≤ 300 ms** (p50 ≤ 150 ms) from the write syscall | FSEvents latency 0.1 s, debounce quiet 120 ms, hash+parse ≈ 5 ms, persist ≈ 5 ms, dirty-set engines ≈ 20 ms, region-scoped observation |
| Incremental: commit → timeline row | **p95 ≤ 1 s** | `logs/HEAD` trigger → incremental `git log` (1 commit) |
| Branch switch (checkout) → UI on the new snapshot | **≤ 1.5 s** for typical diffs | `diff-tree` overlay; contents mostly cached by OID |
| Search: FTS exact | **p95 ≤ 30 ms** | Live-only FTS (history separate), bm25 weights (title 10, heading 5, path 3, body 1), `LIMIT` before joins where possible |
| Search: hybrid (FTS + vectors, RRF k = 60) | **p95 ≤ 120 ms** | Accelerate dot products over an mmapped Float16 → Float32 buffer |
| Command palette keystroke → results | **≤ 16 ms** | In-memory prefix/fuzzy index of titles, paths and symbol names (rebuilt on generation change) |
| Open a 5k-line doc → first paint | **≤ 150 ms**; scroll at 120 fps | Cached `RenderDocument`, TextKit 2 viewport layout, attachments rendered lazily |
| Memory, steady state (reference corpus, 1 window) | **≤ 400 MB** | No bodies kept in memory, LRU of 24 render docs, AST dropped after extraction, SQLite cache 64 MB |
| Memory, peak during cold index | **≤ 1.2 GB** | Bounded channels and a bounded worker count; mmap reads; no whole-repo arrays |
| Disk: `index.sqlite` for the reference corpus | **≤ 600 MB** | Overlay snapshots, content-addressed dedupe, live-only FTS |
| Idle CPU (no changes) | **< 0.5%**, zero wakeups beyond FSEvents | No polling timers apart from a 10-min reconcile with `NSBackgroundActivityScheduler` tolerance |

**Enforcement:** XCTest performance tests (`measure(metrics: [XCTClockMetric(), XCTMemoryMetric(), XCTCPUMetric()])`) run on a self-hosted Apple-silicon CI runner nightly with stored baselines. A regression over 10% fails. Signposts (§17) give the field breakdown. MetricKit `MXMetricManager` payloads (hangs, launch, memory) are logged locally and included in diagnostic bundles only with consent.

---

## 16. Testing

### 16.1 Frameworks

- **Swift Testing** (`import Testing`, `@Test`, `#expect`, parameterised `arguments:`, tags `.engines`, `.git`, `.slow`) for all package tests.
- **XCTest** only for performance (`measure`) and **XCUITest** UI tests, including `XCUIApplication().performAccessibilityAudit()` on every main screen.
- **swift-snapshot-testing** for views (Reader block rendering, finding badges, Systems page, menu bar panel). It captures light, dark, Increase Contrast and Reduce Transparency (glass fallbacks), plus large text sizes on iOS.
- The **Thread Sanitizer** runs on a nightly scheme; the Address Sanitizer runs on parser and FSEvents tests.

### 16.2 Fixture repos generated by script (`Tools/Entropy`)

`entropy --seed 42 --profile small|large --out Fixtures/entropy` builds a **real git repo** deterministically. It uses the git CLI with `GIT_AUTHOR_DATE` / `GIT_COMMITTER_DATE` / identities set per commit and agent trailers on chosen commits, and writes `expectations.json`, which lists every planted defect. Scenarios (each is a named Swift function, and tests reference them by name):

| Scenario | Plants |
|---|---|
| `architectureFamily` | `architecture.md`, `architecture-new.md`, `architecture-final.md`, `architecture-final-v2.md` (version family; v2 most linked) |
| `exactAndNearDupes` | exact copy; 70%-overlap copy; a duplicated section across two guides |
| `brokenLinks` | missing file, missing anchor, case-mismatch link, link to a renamed doc |
| `deletedReferences` | the doc references `parse_packet_v1()`, which is deleted in a later commit; a path to a removed file |
| `orphansAndIsland` | 3 orphans; a 4-doc island about "legacy telemetry" linked only among themselves |
| `adrChain` | ADR-0001 superseded by ADR-0004; a rejected option with a revisit condition |
| `completedPlan` | a plan with 95% of tasks checked, untouched for 40 days |
| `investigationWithIdeas` | alternatives considered, one deferred idea, one rejected approach |
| `agentContradiction` | `AGENTS.md` says "use polling", `ARCHITECTURE.md` says "event-driven" (an AI-only case; the deterministic suite asserts no false finding) |
| `claimValues` | two docs give `10 Hz` vs `20 Hz` for the same CAN id; literal `0x1F201` removed from source after verification |
| `manifestFacts` | install guide says Node 18; `package.json` engines `>=20` |
| `agentBurst` | Claude Code-trailered commit creating 5 docs in 10 minutes |
| `renameRewrite` | a doc renamed **and** 80% rewritten in one commit (lineage heuristic) |
| `branches` | `main`, `feature/can-decoder` (2 new docs, 1 modified, not merged), a merged branch, a linked worktree with uncommitted edits |
| `coChange` | `TRIM.md` updated after 8 of 10 changes to `engine/trim/`, then 3 changes without it |
| `nonMarkdown` | OpenAPI spec, YAML config with keys mentioned in docs, tests named after symbols, Mermaid diagram |
| `largeProfile` | scales to 5k docs and 50k source files (generated Swift/TS/Python/C), 30k commits; generated in ≤ 90 s and cached by `(seed, generator_version)` |

**Engine tests** compare findings with `expectations.json` and assert per-rule **precision and recall** (≥ 0.95 / ≥ 0.9 for deterministic rules, with exact expectations for integrity rules). Golden files hold the freshness explanation JSON for 10 chosen docs, so formula changes show up as reviewable diffs.

### 16.3 Invariant tests (the principles made executable)

1. **Rebuildable:** index the fixture twice from scratch → `atlas index inspect --dump-derived | sha256` is identical. The dump uses a sorted, ID-normalised representation, excluding timestamps.
2. **Ledger survives:** set 20 finding states, 3 verifications and 2 overrides → delete `index.sqlite` → rebuild → every one reattaches (same fingerprints and doc_uids).
3. **Read-only repo:** a test snapshot of `.git` (a recursive hash including the index file and mtimes) is unchanged after cold index, incremental updates, status and reconcile.
4. **AI off:** the full test suite passes with the `NullIntelligence` provider. No deterministic result may depend on AI.
5. **No network:** the engine test target runs with a `URLProtocol` that fails every request, and the app's privacy test asserts zero outbound connections with default settings.
6. **Incremental = cold:** apply 200 random edits (seeded) → the incremental index equals a cold index of the final state.

### 16.4 Other test layers

Git parser tests use recorded `-z` outputs and also run live against fixtures with git 2.36 and the latest git (CI matrix via Homebrew versions). FSEvents tests use a temp directory with scripted bursts and storms, and assert the debouncer, storm mode and reconcile. API tests use Hummingbird's testing client with auth, Host/Origin rejection, rate limits and SSE. MCP tests run a golden transcript through `atlas mcp` with an in-memory service. UI flows (XCUITest): add a repo (fixture path via launch argument), search, open a doc, "Why?" on a score, mark a finding intentional, switch to a branch scope, the "Not yet in main" list.

---

## 17. Diagnostics

### 17.1 Logging

The subsystem is `app.repoatlas`. Categories (`AtlasLog.<category>` wraps `Logger(subsystem:category:)`): `app`, `registry`, `watch`, `reconcile`, `git`, `indexer`, `parse`, `symbols`, `store`, `engines`, `search`, `intelligence`, `server`, `mcp`, `feed`, `render`, `editor`, `perf`. Paths and document text are logged with `privacy: .private` by default. Counts, durations and rule ids are `.public`.

### 17.2 Signposts (`OSSignposter`, visible in Instruments)

Intervals: `ColdIndex`, `Reconcile`, `GitCommand` (metadata: subcommand), `CatFileBatch`, `ParseDocument`, `ExtractSymbols`, `PersistBatch`, `DeriveEngines` (metadata: rule set and dirty-set size), `FTSQuery`, `VectorQuery`, `RenderDocument`, `MermaidRender`, `APIRequest` (route), `AIRequest` (task, provider). Events: `FSEventsBatch` (count), `StormModeEntered`, `SnapshotSwitched`. A custom Instruments package (`.instrpkg`) is a nice-to-have later.

### 17.3 The Index Inspector (debug panel)

It is enabled with `defaults write app.repoatlas.mac AtlasDebugInspector -bool YES` or ⌥-clicking the Help menu, and ships in release builds.

```
┌ Index Inspector — Telltale ─────────────────────────────────────────────────────────────┐
│ Pipeline        P0 0  P1 3  P2 1,204  P3 18,550  P4 412     workers 6/8   thermal: nominal│
│ Throughput      parse 1,850 docs/s · symbols 2,300 files/s · persist 21 tx/s            │
│ Watcher         last event id 98213344 · storm: off · dropped: 0 · last reconcile 2m ago│
│ Git             procs 2/4 · cat-file batch p50 38µs · last log walk 41 commits 120 ms   │
│ Snapshots       ● main (default) 5,012 docs · ◐ wt:agent-can +3/−0/~1 · ○ v1.2 (evicted)│
│ Store           index 412 MB · cache 88 MB · ledger 1.2 MB · gen 18,233 · WAL 6 MB       │
├──────────────────────────────────────────────────────────────────────────────────────────┤
│ [Entities] [Findings] [Slow queries] [SQL console (read-only)] [Explain…] [Events (SSE)] │
│  Slow queries (>8 ms, GRDB trace .profile):                                             │
│   41 ms  SELECT … FROM fts_sections … ORDER BY rank LIMIT 50        ← "trim" (12,004 hits)│
│  Explain: doc d_7Q2… ▸ freshness@3 JSON ▸ edges (direct 11, structural 6) ▸ evidence    │
├──────────────────────────────────────────────────────────────────────────────────────────┤
│ [Rebuild index] [Reconcile now] [Drop AI cache] [Export diagnostic bundle…]             │
└──────────────────────────────────────────────────────────────────────────────────────────┘
```

**Diagnostic bundle:** logs from `OSLogStore` (last 24 h, our subsystem only), DB stats (`dbstat`, row counts), pipeline metrics, settings (redacted), MetricKit payloads, and app and git versions. **No document content or paths** unless the user ticks "Include file paths". It is written to a zip the user can inspect. Nothing is uploaded automatically.

---

## 18. How this architecture serves the knowledge-first interface

Systems, Concepts, Decisions, Ideas, Investigations, Specifications, Plans, History and Issues are all **indexed queries**, not separate stores:

| Navigation item | Backing query |
|---|---|
| Systems | `subsystems` + `entity_members` + coverage + `doc_scores` aggregates (the "Engine Trim" page = subsystem + capsule sections) |
| Concepts | `concepts` + `MENTIONS` |
| Decisions | `decisions` (+ options and supersession chain) visible in the active snapshot, with `fts_commits` for archaeology |
| Investigations / Specifications / Plans | `snapshot_documents.intent` filters, with lifecycle and completion |
| History | `revisions` ⋈ `commits` + `ChangeReport`s + the time machine snapshots |
| Issues | `findings_effective` (unsuppressed, by severity) |
| Ideas | `ideas` by status + revisit conditions |

Every entity page has the same **"Why?" affordance**, backed by `explanation`/`derivation` JSON and evidence rows. That makes the principle "derived, explainable, rebuildable" visible in the UI.

---

## 19. Risks and verification list (do these before coding)

| Item | Risk | Action |
|---|---|---|
| GRDB exact latest 7.x, Linux support | Low | Check the GitHub releases; pin |
| swift-markdown latest tag; footnotes | Medium | Verify. If footnotes are missing, add a post-pass for `[^x]` |
| SwiftTreeSitter repo location (tree-sitter vs ChimeHQ) and grammar SPM packages for all 15 languages | Medium | Vendor grammar C sources where SPM is missing |
| Neon compatibility with TextKit 2 `NSTextView` on macOS 26 | Medium | Spike in week 1. Fallback: our own highlighter applying temporary attributes from tree-sitter captures |
| SwiftMath quality and maintenance | Medium | Spike. The KaTeX snapshot fallback is already designed |
| Hummingbird 2 UDS binding | Low/Medium | Verify. NIO bootstrap fallback |
| MCP Swift SDK pre-1.0 churn | Medium | Pin exactly; thin adapter layer |
| XcodeGen `copy: destination: executables` for embedding `atlas`; Xcode 26 project format | Low | Verify. Fallback: a "Copy Files" build phase script |
| `SWIFT_DEFAULT_ACTOR_ISOLATION` / `SWIFT_APPROACHABLE_CONCURRENCY` setting names | Low | Verify in Xcode 26 build settings |
| `NLContextualEmbedding` dimension, languages, asset download behaviour | Low | Verify; the embedder protocol hides it |
| Agent commit signatures for Codex, Cursor, Copilot | Low | Data file, updated without releases |
| Local Network privacy prompt on macOS 26 for the LAN listener; loopback exemption | Low | Verify on Tahoe |
| `/usr/bin/git` behaviour without CLT | Low | Covered by discovery order |

---

## 20. Interfaces I need from the other personas

- **Mara and Kenji:** screens should consume `@Observable` models fed by the queries in §18. Every number needs a "Why?" slot. The Scope control and "Not yet in main" are global chrome. The Reader is TextKit 2, so typography tokens must be `NSFont`/`UIFont`-expressible (no CSS).
- **Theo:** the Reader feed (§13.5) is the only data path to iOS. The companion links no engine code. Pairing produces a client certificate whose hash goes in `ledger.paired_devices`.
- **Ava:** `DocumentationIntelligence` jobs run in lane P4, keyed by `input_hash`. Outputs land in `cache.ai_analyses` and become rows with `basis = ai_hypothesis` or `tier = semantic`. They never overwrite deterministic columns. MCP tools are 1:1 with OpenAPI operations.
- **Jordan:** the zero-config path. Add a folder, and everything else is inferred. `atlas` is on `PATH` after one click. `claude mcp add repoatlas -- atlas mcp` is the whole integration.
