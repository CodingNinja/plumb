import Foundation
import PlumbClient

/// A document in the palette's catalog: what a title or path match needs.
public struct PaletteDocument: Hashable, Sendable {
    public var docUID: String
    public var path: String
    public var title: String

    public init(docUID: String, path: String, title: String) {
        self.docUID = docUID
        self.path = path
        self.title = title
    }
}

/// What the palette matches on this side, for one repository and scope: read once, kept, read again when an index run
/// ends. A part that could not be read is empty and the catalog says so (`isPartial`), so a search never fails
/// because one list did.
public struct PaletteCatalog: Sendable {
    public var documents: [PaletteDocument] = []
    public var systems: [SystemRow] = []
    public var decisions: [DecisionRow] = []
    public var ideas: [IdeaRow] = []
    /// True when a list could not be read (the daemon was busy indexing, or the connection dropped).
    public var isPartial = false

    public init() {}

    public init(documents: [PaletteDocument], systems: [SystemRow], decisions: [DecisionRow], ideas: [IdeaRow], isPartial: Bool = false) {
        self.documents = documents
        self.systems = systems
        self.decisions = decisions
        self.ideas = ideas
        self.isPartial = isPartial
    }
}

/// The palette's text search over documents and sections: `knowledge.search`, kept out of `ShellBackend` so the other
/// areas' test backends stay as they are (the same shape as `IndexActivityReading`).
public protocol KnowledgeSearching: Sendable {
    func knowledgeSearch(_ params: KnowledgeSearchParams) async throws -> KnowledgeSearchResult
    func knowledgeRecordPick(_ params: KnowledgeRecordPickParams) async throws -> KnowledgeRecordPickResult
    func knowledgeUnderstand(_ params: KnowledgeUnderstandParams) async throws -> KnowledgeUnderstandResult
}

extension PlumbClientShellBackend: KnowledgeSearching {
    public func knowledgeSearch(_ params: KnowledgeSearchParams) async throws -> KnowledgeSearchResult {
        do {
            return try await client.api.knowledgeSearch(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }

    public func knowledgeRecordPick(_ params: KnowledgeRecordPickParams) async throws -> KnowledgeRecordPickResult {
        do {
            return try await client.api.knowledgeRecordPick(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }

    public func knowledgeUnderstand(_ params: KnowledgeUnderstandParams) async throws -> KnowledgeUnderstandResult {
        do {
            return try await client.api.knowledgeUnderstand(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}

/// Where the palette gets its data. The window's source reads the daemon; tests and renders give their own.
public protocol PaletteDataSource: Sendable {
    /// Every document, system, decision and idea of `scope`.
    func catalog(scope: Scope) async -> PaletteCatalog
    /// Document, section, system, decision and idea hits for `query` in the repository checked out at `repoPath`,
    /// ranked by the daemon (prefix, fuzzy names, initials, picks). Throws `ShellError`.
    func search(query: String, repoPath: String, limit: Int) async throws -> [KnowledgeSearchHit]
    /// How `knowledge.understand` read `query` (kind, system and state words, the answer), or nil when this source
    /// cannot say (an older daemon, a demo): the palette then works as before. `plainWords` are words the person turned
    /// back into text.
    func understand(query: String, plainWords: [String], repoPath: String) async -> KnowledgeUnderstandResult?
    /// Fires each time an index run of `repoID` ends: what the catalog holds may have changed.
    func changes(repoID: String) -> AsyncStream<Void>
    /// Tells the daemon the user opened `pick` for `query`, so the same start of a query ranks it higher next time
    /// (search learning). Fire and forget: a failure only loses the learning.
    func recordPick(_ pick: PalettePick, query: String, repoPath: String) async
}

public extension PaletteDataSource {
    func recordPick(_: PalettePick, query _: String, repoPath _: String) async {}
    func understand(query _: String, plainWords _: [String], repoPath _: String) async -> KnowledgeUnderstandResult? { nil }
}

/// The window's data source over the shell backend.
public struct BackendPaletteSource: PaletteDataSource {
    private let backend: any ShellBackend
    /// The most rows of each list read for the catalog (the designed screens read the same).
    private let rowLimit = KnowledgeFetch.designedAutoLoad

    public init(backend: any ShellBackend) {
        self.backend = backend
    }

    public func catalog(scope: Scope) async -> PaletteCatalog {
        async let documents = documents(scope)
        async let systems = pages(KnowledgeFetch.systems(scope: scope, backend: backend, limit: KnowledgeFetch.designedPageLimit))
        async let decisions = pages(KnowledgeFetch.decisions(scope: scope, backend: backend, limit: KnowledgeFetch.designedPageLimit))
        async let ideas = pages(KnowledgeFetch.ideas(scope: scope, backend: backend, limit: KnowledgeFetch.designedPageLimit))
        let (docs, sys, dec, ide) = await (documents, systems, decisions, ideas)
        return PaletteCatalog(
            documents: docs.rows, systems: sys.rows, decisions: dec.rows, ideas: ide.rows,
            isPartial: docs.failed || sys.failed || dec.failed || ide.failed
        )
    }

    private func documents(_ scope: Scope) async -> (rows: [PaletteDocument], failed: Bool) {
        do {
            let result = try await backend.documentsList(DocumentsListParams(scope: scope, limit: PlumbClientShellBackend.documentsPageLimit))
            return (result.items.map { PaletteDocument(docUID: $0.docUID, path: $0.path, title: $0.title) }, false)
        } catch {
            return ([], true)
        }
    }

    private func pages<Row: Hashable & Sendable>(_ fetch: KnowledgeListModel<Row>.Fetch) async -> (rows: [Row], failed: Bool) {
        var rows: [Row] = []
        var cursor: String?
        do {
            repeat {
                let page = try await fetch(cursor)
                rows += page.rows
                cursor = page.next
            } while cursor != nil && rows.count < rowLimit && !Task.isCancelled
            return (rows, false)
        } catch {
            return (rows, true)
        }
    }

    public func search(query: String, repoPath: String, limit: Int) async throws -> [KnowledgeSearchHit] {
        guard let searching = backend as? any KnowledgeSearching else {
            throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
        }
        let result = try await searching.knowledgeSearch(
            KnowledgeSearchParams(query: query, mode: .exact, limit: Int64(limit), repoPath: repoPath)
        )
        return result.results
    }

    public func understand(query: String, plainWords: [String], repoPath: String) async -> KnowledgeUnderstandResult? {
        guard let searching = backend as? any KnowledgeSearching else { return nil }
        // A daemon that cannot understand (older, or the demo's) answers with an error: the question is plain text then.
        return try? await searching.knowledgeUnderstand(
            KnowledgeUnderstandParams(query: query, plainWords: plainWords.isEmpty ? nil : plainWords, repoPath: repoPath)
        )
    }

    public func recordPick(_ pick: PalettePick, query: String, repoPath: String) async {
        guard let searching = backend as? any KnowledgeSearching else { return }
        _ = try? await searching.knowledgeRecordPick(KnowledgeRecordPickParams(
            query: query, id: pick.id, kind: KnowledgeResultKind(rawValue: pick.kind), repoPath: repoPath,
            meta: WriteMeta(idempotencyKey: UUID().uuidString)
        ))
    }

    public func changes(repoID: String) -> AsyncStream<Void> {
        let backend = backend
        return AsyncStream { continuation in
            let task = Task {
                do {
                    for try await update in backend.subscribe(.indexProgress(repoID: repoID)) {
                        if case let .event(.indexIdleV1(idle)) = update, idle.repoID == repoID { continuation.yield() }
                    }
                } catch {}
                continuation.finish()
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }
}
