import Foundation

/// The telltale base repository (§15.4 small shape): sources, manifests, README skeleton fragment, filler docs,
/// and the fill policy. Registered in Core/Registry.swift.
public enum TelltaleBase {
    /// Runs first in `small`, before every other scenario.
    public static let skeleton = Scenario(skeletonName, planSkeleton)

    /// Runs after every `small` scenario has planned. Tops telltale up to exactly 148 .md docs, 120 sources and
    /// exactly 420 commits on main's history (`RepoPlan.mainHistoryCount`), never touching scenario-owned paths.
    public static let fillPolicy = Scenario("fillPolicy", planFill)

    static let skeletonName = "telltaleBase"
    public static let docCount = 148
    public static let sourceCount = 120

    enum FillError: Error, CustomStringConvertible {
        case tooManyDocs(Int)
        case noFreeSlots

        var description: String {
            switch self {
            case let .tooManyDocs(count): "scenarios already leave \(count) docs at HEAD; the base needs \(TelltaleBase.docCount)"
            case .noFreeSlots: "no main-line slot is free for filler"
            }
        }
    }

    // MARK: Skeleton

    static let seedSources: [String] = [
        "Sources/CanDecoder/can_frame.c",
        "Sources/EngineTrim/TrimGovernor.swift",
        "Sources/BLE/LinkSession.swift",
        "Sources/HelmUI/HelmDisplay.swift",
        "Sources/Config/SettingsStore.swift",
    ]

    static let packageSwift = """
    // swift-tools-version: 6.0
    import PackageDescription

    let package = Package(
        name: "Telltale",
        platforms: [.macOS(.v15), .iOS(.v18)],
        products: [
            .library(name: "Telltale", targets: ["CanDecoder", "EngineTrim", "BLE", "HelmUI", "Config"]),
        ],
        targets: [
            .target(name: "CanDecoder"),
            .target(name: "Config"),
            .target(name: "EngineTrim", dependencies: ["CanDecoder", "Config"]),
            .target(name: "BLE", dependencies: ["Config"]),
            .target(name: "HelmUI", dependencies: ["EngineTrim", "BLE", "Config"]),
        ]
    )

    """

    static let makefile = """
    .PHONY: build test

    build:
    \tswift build

    test:
    \tswift test

    """

    static let gitignore = ".build/\nnode_modules/\n.DS_Store\n"

    static let packageJSON = """
    {
      "name": "telltale-dashboard",
      "version": "0.1.0",
      "private": true,
      "type": "module",
      "packageManager": "pnpm@9.12.0",
      "engines": {
        "node": ">=22"
      },
      "scripts": {
        "dev": "vite",
        "build": "vite build",
        "test": "vitest run"
      },
      "dependencies": {
        "uplot": "1.6.31"
      },
      "devDependencies": {
        "typescript": "5.6.3",
        "vite": "5.4.10",
        "vitest": "2.1.4"
      }
    }

    """

    static let pnpmLock = """
    lockfileVersion: '9.0'

    settings:
      autoInstallPeers: true
      excludeLinksFromLockfile: false

    importers:

      .:
        dependencies:
          uplot:
            specifier: 1.6.31
            version: 1.6.31
        devDependencies:
          typescript:
            specifier: 5.6.3
            version: 5.6.3
          vite:
            specifier: 5.4.10
            version: 5.4.10
          vitest:
            specifier: 2.1.4
            version: 2.1.4

    """

    static let canHeader = """
    #ifndef CAN_DECODER_H
    #define CAN_DECODER_H

    #include <stdint.h>

    #define CAN_DECODER_SCHEMA 1

    #endif

    """

    static let readme = """
    # Telltale

    Telltale collects boat telemetry (depth, heading, battery state and trim) and shows it on a helm display.

    ## Layout

    - Sources/ holds the Swift and C modules: CanDecoder, EngineTrim, BLE, HelmUI and Config.
    - tools/dashboard is the web dashboard for reviewing recorded trips.
    - The [documentation index](docs/index.md) lists every guide, note and reference.

    ## Building

    The Makefile has two targets, build and test.
    """

    static func planSkeleton(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let first = Position.slot(0)
        repo.commit(at: first, CommitMeta(author: Identity.humans[0], message: "Initial import of telltale"))
        repo.write("Package.swift", packageSwift, at: first)
        repo.write("Makefile", makefile, at: first)
        repo.write(".nvmrc", "22\n", at: first)
        repo.write(".gitignore", gitignore, at: first)
        repo.write("tools/dashboard/package.json", packageJSON, at: first)
        repo.write("tools/dashboard/pnpm-lock.yaml", pnpmLock, at: first)
        repo.write("Sources/CanDecoder/include/can_decoder.h", canHeader, at: first)
        repo.write(TelltaleDocs.hubPath, TelltaleDocs.hub(pages: []), at: first)
        for path in seedSources {
            repo.write(path, TelltaleSources.text(path: path, seed: context.seed, revision: 0), at: first)
        }
        repo.fragment(file: "README.md", key: "00-telltale", order: 0, text: readme)
    }

    // MARK: Fill

    private enum Op {
        case doc
        case source(target: String, isC: Bool)
        case revise
    }

    /// The EngineTrim module belongs to coChange (13 planted commits, §15.4); the filler never touches it or its tests.
    static let trimTarget = "EngineTrim"

    static func isTrimPath(_ path: String) -> Bool {
        path.hasPrefix("Sources/\(trimTarget)/") || path.hasPrefix("Tests/\(trimTarget)Tests/")
    }

    static func planFill(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        repo.mainLength = Registry.telltaleCommits - repo.mergedBranchCommitCount
        let layout = try TelltaleHead.layout(of: repo)
        let owned = TelltaleHead.ownedPaths(of: repo, except: skeletonName)
        let docsAtHead = layout.paths.filter { $0.hasSuffix(".md") }.count
        let sourcesAtHead = layout.paths.filter(TelltaleSources.isSource).count
        guard docsAtHead <= docCount else { throw FillError.tooManyDocs(docsAtHead) }
        let docsToAdd = docCount - docsAtHead
        let sourcesToAdd = max(0, sourceCount - sourcesAtHead)
        let free = (0 ..< repo.mainLength).filter { !layout.busySlots.contains($0) }
        guard !free.isEmpty else { throw FillError.noFreeSlots }

        var rng = context.rng("telltale-fill")
        var ops = [Op](repeating: .doc, count: docsToAdd)
        let weights = TelltaleWords.targets.filter { $0.name != trimTarget }
        let totalWeight = weights.reduce(0) { $0 + $1.weight }
        for _ in 0 ..< sourcesToAdd {
            var roll = rng.int(in: 0 ..< totalWeight)
            for target in weights {
                if roll < target.weight {
                    ops.append(.source(target: target.name, isC: target.isC))
                    break
                }
                roll -= target.weight
            }
        }
        ops += [Op](repeating: .revise, count: max(0, free.count - ops.count))
        ops = rng.shuffled(ops)

        var taken = layout.paths.union(owned).union(Set(repo.ownedPaths))
        var revisions = [String: Int]()
        var sources = seedSources.filter { !owned.contains($0) && !isTrimPath($0) }
        var pages = [TelltaleDocs.Page]()
        var relatedInbound = [String: Int]()
        var slotWrites = [Int: Set<String>]()
        var docSlots = Set<Int>()

        for (index, op) in ops.enumerated() {
            let slot = free[index * free.count / ops.count]
            switch op {
            case .doc:
                let page = freshPage(taken: &taken, rng: &rng)
                let related = pages.isEmpty ? [] : pickRelated(pages, inbound: &relatedInbound, &rng)
                repo.write(page.path, TelltaleDocs.page(page, seed: context.seed, related: related), at: .slot(slot))
                pages.append(page)
                docSlots.insert(slot)
                slotWrites[slot, default: []].insert(page.path)
            case let .source(target, isC):
                let path = freshSource(target: target, isC: isC, taken: &taken, rng: &rng)
                repo.write(path, TelltaleSources.text(path: path, seed: context.seed, revision: 0), at: .slot(slot))
                sources.append(path)
                revisions[path] = 0
                slotWrites[slot, default: []].insert(path)
            case .revise:
                let candidates = sources.filter { !(slotWrites[slot] ?? []).contains($0) }
                if !candidates.isEmpty {
                    let path = rng.pick(candidates)
                    let revision = (revisions[path] ?? 0) + 1
                    revisions[path] = revision
                    repo.write(path, TelltaleSources.text(path: path, seed: context.seed, revision: revision),
                               at: .slot(slot))
                    slotWrites[slot, default: []].insert(path)
                }
            }
            // Re-render the hub once per slot, after the slot's last doc.
            let lastOfSlot = index + 1 == ops.count || free[(index + 1) * free.count / ops.count] != slot
            if lastOfSlot, docSlots.contains(slot) {
                repo.write(TelltaleDocs.hubPath, TelltaleDocs.hub(pages: pages), at: .slot(slot))
                docSlots.remove(slot)
            }
        }
        repo.defaultMessage = { defaultMessage($0) }
    }

    private static func freshPage(taken: inout Set<String>, rng: inout SeededRNG) -> TelltaleDocs.Page {
        while true {
            let area = rng.pick(TelltaleWords.areas)
            let slug = [rng.pick(TelltaleWords.topics), rng.pick(TelltaleWords.adjectives), rng.pick(TelltaleWords.nouns)]
                .joined(separator: "-")
            let path = "docs/\(area)/\(slug).md"
            if taken.insert(path).inserted { return TelltaleDocs.Page(path: path, slug: slug) }
        }
    }

    /// No filler page gets more than this many inbound "Related" links, so the architecture winner (7 inbound
    /// links) stays the doc with the most inbound links (§15.4; decisions/m1-09-filler-inbound-cap.md).
    static let relatedInboundCap = 3

    private static func pickRelated(_ pages: [TelltaleDocs.Page], inbound: inout [String: Int],
                                    _ rng: inout SeededRNG) -> [TelltaleDocs.Page] {
        let open = pages.filter { inbound[$0.path, default: 0] < relatedInboundCap }
        var chosen = [TelltaleDocs.Page]()
        if !open.isEmpty {
            for _ in 0 ..< rng.int(in: 1 ... 3) {
                let page = rng.pick(open)
                if !chosen.contains(where: { $0.path == page.path }) { chosen.append(page) }
            }
        }
        for page in chosen { inbound[page.path, default: 0] += 1 }
        return chosen.sorted { $0.path < $1.path }
    }

    private static func freshSource(target: String, isC: Bool, taken: inout Set<String>, rng: inout SeededRNG) -> String {
        while true {
            let words = [rng.pick(TelltaleWords.adjectives), rng.pick(TelltaleWords.nouns)]
            let path = isC ? "Sources/\(target)/\(words.joined(separator: "_")).c"
                : "Sources/\(target)/\(TelltaleWords.pascal(words)).swift"
            if taken.insert(path).inserted { return path }
        }
    }

    /// Commit subjects for slots no scenario claimed, varied by a hash of the first changed path.
    static func defaultMessage(_ paths: [String]) -> String {
        guard let path = paths.first(where: { $0 != TelltaleDocs.hubPath }) ?? paths.first else {
            return "Routine maintenance"
        }
        let name = (path.split(separator: "/").last.map(String.init) ?? path)
            .split(separator: ".").first.map(String.init) ?? path
        let variant = Int(path.utf8.reduce(UInt64(14_695_981_039_346_656_037)) { ($0 ^ UInt64($1)) &* 1_099_511_628_211 } % 3)
        if path.hasSuffix(".md") {
            return ["Add notes on \(name)", "Write up \(name)", "Document \(name)"][variant]
        }
        return ["Tune \(name)", "Extend \(name)", "Refine \(name)"][variant]
    }
}
