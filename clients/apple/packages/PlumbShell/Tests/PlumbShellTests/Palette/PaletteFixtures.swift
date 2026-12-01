import Foundation
import PlumbClient
@testable import PlumbShell

/// A hand-made repository for the palette tests and renders: a few systems, decisions, ideas and documents.
enum PaletteFixtures {
    static let scope = Scope(repoID: "r_tell", kind: .default)

    static var catalog: PaletteCatalog {
        PaletteCatalog(
            documents: [
                PaletteDocument(docUID: "d_ctl", path: "docs/engine/TRIM_CONTROL.md", title: "Trim control"),
                PaletteDocument(docUID: "d_arch", path: "docs/engine/TRIM_ARCHITECTURE.md", title: "Trim architecture"),
                PaletteDocument(docUID: "d_can", path: "docs/protocol/CAN_PROTOCOL.md", title: "CAN protocol"),
                PaletteDocument(docUID: "d_readme", path: "README.md", title: "Telltale"),
            ],
            systems: [
                SystemRow(key: "engine-trim", title: "Engine Trim", titleBasis: "path", kind: "module", status: "implemented", coverage: "documented", rootPaths: ["src/trim"], sourceFiles: 12, sourceLines: 900),
                SystemRow(key: "can", title: "CAN gateway", titleBasis: "path", kind: "module", status: "implemented", coverage: "thin", rootPaths: ["src/can"], sourceFiles: 4, sourceLines: 300),
            ],
            decisions: [
                DecisionRow(key: "D-12", title: "Poll trim at 10 Hz", status: "accepted", sourceKind: "adr", basis: .observed),
                DecisionRow(key: "D-17", title: "Persist calibration in NVRAM?", status: "deferred", sourceKind: "adr", basis: .observed),
            ],
            ideas: [IdeaRow(key: "I-3", title: "Trim autotuning", status: "proposed", basis: .observed, extractor: "rule:ideas@1")],
            isPartial: false
        )
    }

    static func hit(_ kind: KnowledgeResultKind, doc: String, path: String, title: String, heading: String? = nil, anchor: String? = nil, snippet: String, terms: [String]) -> KnowledgeSearchHit {
        KnowledgeSearchHit(
            kind: kind, id: kind == .doc ? doc : "\(doc)#\(anchor ?? "")", doc: KnowledgeDocRef(docID: doc, path: path, title: title), anchor: anchor,
            heading: heading, snippet: snippet, line: 10, why: KnowledgeWhy(terms: terms, priors: [])
        )
    }

    static func command(_ id: String, _ title: String, menu: String, shortcut: String? = nil) -> PaletteItem {
        PaletteItem(id: "command:\(id)", kind: .command, title: title, detail: menu, shortcut: shortcut, target: .command(id: id))
    }

    static var commands: [PaletteItem] {
        [
            command("go.back", "Back", menu: "Go", shortcut: "⌘["),
            command("go.safeToArchive", "Safe to Archive", menu: "Go"),
            command("view.sidebar", "Hide Sidebar", menu: "View", shortcut: "⌃⌘S"),
            command("repository.reconcile", "Reconcile Now", menu: "Repository", shortcut: "⌘R"),
        ]
    }
}

/// A source with canned answers; `delay` makes an old query slow, to prove a newer one wins.
struct StubPaletteSource: PaletteDataSource {
    var catalogValue = PaletteFixtures.catalog
    var hits: @Sendable (String) async throws -> [KnowledgeSearchHit] = { _ in [] }

    /// What `knowledge.understand` answers (nil: the daemon cannot read questions, so the words stay plain text).
    var reading: @Sendable (String) async -> KnowledgeUnderstandResult? = { _ in nil }

    func catalog(scope _: Scope) async -> PaletteCatalog { catalogValue }

    func understand(query: String, plainWords _: [String], repoPath _: String) async -> KnowledgeUnderstandResult? { await reading(query) }

    func search(query: String, repoPath _: String, limit _: Int) async throws -> [KnowledgeSearchHit] {
        try await hits(query)
    }

    func changes(repoID _: String) -> AsyncStream<Void> { AsyncStream { _ in } }
}
