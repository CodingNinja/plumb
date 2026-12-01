import Foundation
import Observation
import PlumbClient

/// What a peek (a hover card over a code path, a symbol or a document link) shows.
public enum PeekState<Value: Sendable>: Sendable {
    case loading
    case ready(Value)
    /// The text is not in this clone (a blob plumbd cannot read): said honestly, never an empty card.
    case notAvailable
    case failed(ReaderError)
}

extension PeekState: Equatable where Value: Equatable {}

/// The first-page extras of a source read.
public struct SourceInfo: Equatable, Sendable {
    public var contentOid: String
    public var totalLines: Int64
    public var sizeBytes: Int64
}

/// The first-page extras of a section diff read.
public struct SectionDiffInfo: Equatable, Sendable {
    public var base: DiffBase
    /// The verified baseline was asked for and there is none: the diff is against the previous commit.
    public var fellBack: Bool
    public var baseCommit: String?
    public var headCommit: String
}

/// The inspector's and the reader's secondary data for ONE open document: paged connections, history, findings and
/// implementation, the Lock tab's verification, source pages, the section diff, and peeks. Everything loads on
/// demand (nothing here is fetched while the document opens), page by page with cursors. The session makes a new
/// panels object for each document it opens.
@MainActor
@Observable
public final class ReaderPanels {
    public private(set) var target: ReaderTarget
    /// The uid the loaders ask about. A provisional uid (first scan) is replaced in place by the real one
    /// (`follow(docUID:)`), so what is loaded stays and the next page asks about the real document.
    @ObservationIgnored private let identity: PanelIdentity

    /// documents.verification: the Lock tab (lockfile, which entries diverged) and the Verify sheet's proposal.
    public internal(set) var verification: VerificationInfo?
    public private(set) var verificationError: ReaderError?
    public private(set) var isLoadingVerification = false
    /// Claim cards and finding detail already fetched (a judgment drops the finding's entry).
    public internal(set) var claims: [String: ClaimDetail] = [:]
    public internal(set) var findingDetails: [String: FindingDetail] = [:]
    /// Increments when the verified baseline moves, so a changes-since-verified view reloads.
    public internal(set) var baselineGeneration = 0

    @ObservationIgnored let backend: any ReaderBackend
    @ObservationIgnored private var connectionLoaders: [ConnectionDirection: PagedLoader<Connection, Void>] = [:]
    @ObservationIgnored private var implementationLoaders: [String: PagedLoader<ImplementationItem, Void>] = [:]
    @ObservationIgnored private var sectionDiffLoaders: [DiffBase: PagedLoader<SectionChange, SectionDiffInfo>] = [:]
    @ObservationIgnored private var peekCache: [String: PeekState<CodePeek>] = [:]
    @ObservationIgnored private var docPeekCache: [String: PeekState<DocumentDetail>] = [:]
    @ObservationIgnored private var pendingPeeks: Set<String> = []

    public private(set) var peeks: [String: PeekState<CodePeek>] = [:]
    public private(set) var docPeeks: [String: PeekState<DocumentDetail>] = [:]

    /// Paged documents.history rows (50 a page by default).
    public let history: PagedLoader<HistoryCommit, Void>
    /// Paged findings.list rows of this document.
    public let findings: PagedLoader<FindingRow, Void>
    /// documents.source lines (2000 a page by default).
    public let source: PagedLoader<SourceLine, SourceInfo>

    init(backend: any ReaderBackend, target: ReaderTarget) {
        self.backend = backend
        self.target = target
        let identity = PanelIdentity(target.docUID)
        self.identity = identity
        let scope = target.scope
        history = PagedLoader { cursor in
            let page = try await backend.documentsHistory(DocumentsHistoryParams(scope: scope, docUID: identity.docUID, cursor: cursor))
            return LoaderPage(items: page.commits, nextCursor: page.nextCursor, version: nil, info: (), indexing: page.meta.indexing)
        }
        findings = PagedLoader { cursor in
            let page = try await backend.findingsList(FindingsListParams(scope: scope, docUID: identity.docUID, cursor: cursor))
            return LoaderPage(items: page.findings, nextCursor: page.nextCursor, version: nil, info: (), indexing: page.meta.indexing)
        }
        source = PagedLoader { cursor in
            let page = try await backend.documentsSource(DocumentsSourceParams(scope: scope, docUID: identity.docUID, cursor: cursor))
            let info = SourceInfo(contentOid: page.contentOid, totalLines: page.totalLines, sizeBytes: page.sizeBytes)
            return LoaderPage(items: page.lines, nextCursor: page.nextCursor, version: page.contentOid, info: info)
        }
    }

    /// The document's real uid replaced the provisional one the panels were made with: later requests use it, and
    /// what is loaded stays on screen.
    func follow(docUID: String) {
        guard docUID != target.docUID else { return }
        target.docUID = docUID
        identity.docUID = docUID
    }

    /// Paged documents.connections rows for one direction (in, out or both).
    public func connections(_ direction: ConnectionDirection = .both) -> PagedLoader<Connection, Void> {
        if let loader = connectionLoaders[direction] {
            return loader
        }
        let backend = backend
        let scope = target.scope
        let identity = identity
        let loader = PagedLoader<Connection, Void> { cursor in
            let page = try await backend.documentsConnections(
                DocumentsConnectionsParams(scope: scope, docUID: identity.docUID, direction: direction, cursor: cursor)
            )
            return LoaderPage(items: page.edges, nextCursor: page.nextCursor, version: nil, info: (), indexing: page.meta.indexing)
        }
        connectionLoaders[direction] = loader
        return loader
    }

    /// Paged documents.implementation rows for the current section's anchor (nil: the whole document).
    public func implementation(anchor: String?) -> PagedLoader<ImplementationItem, Void> {
        let key = anchor ?? ""
        if let loader = implementationLoaders[key] {
            return loader
        }
        let backend = backend
        let scope = target.scope
        let identity = identity
        let loader = PagedLoader<ImplementationItem, Void> { cursor in
            let page = try await backend.documentsImplementation(
                DocumentsImplementationParams(scope: scope, docUID: identity.docUID, anchor: anchor, cursor: cursor)
            )
            return LoaderPage(items: page.items, nextCursor: page.nextCursor, version: nil, info: (), indexing: page.meta.indexing)
        }
        implementationLoaders[key] = loader
        return loader
    }

    /// Paged documents.sectionDiff for the changes-since-verified mode: `.verified` (the lockfile baseline, falling
    /// back to the previous commit when there is none; `info.fellBack` says so) or `.previousCommit`.
    public func sectionDiff(base: DiffBase = .verified) -> PagedLoader<SectionChange, SectionDiffInfo> {
        if let loader = sectionDiffLoaders[base] {
            return loader
        }
        let backend = backend
        let scope = target.scope
        let identity = identity
        let loader = PagedLoader<SectionChange, SectionDiffInfo> { cursor in
            let page = try await backend.documentsSectionDiff(
                DocumentsSectionDiffParams(scope: scope, docUID: identity.docUID, base: base, cursor: cursor)
            )
            let info = SectionDiffInfo(base: page.base, fellBack: page.fellBack, baseCommit: page.baseCommit, headCommit: page.headCommit)
            return LoaderPage(items: page.sections, nextCursor: page.nextCursor, version: page.headCommit, info: info)
        }
        sectionDiffLoaders[base] = loader
        return loader
    }

    /// The verified baseline moved (a Verify, or its undo): the section diff and the Lock tab start over.
    func baselineMoved() {
        baselineGeneration += 1
        // Hunks "changed since verified" and claim cards (evidence status) were read against the old baseline.
        peekCache = [:]
        peeks = [:]
        claims = [:]
        findingDetails = [:]
        for loader in sectionDiffLoaders.values {
            loader.reset()
        }
    }

    /// What was read may no longer be true: a content commit was applied, validity changed on the subscription, or
    /// another actor judged something. Claim cards, finding details, peeks and the paged secondary lists are
    /// dropped and read again on demand. A content change also drops the Lock tab's proposal (the head moved) and
    /// the history, connections, findings, implementation and section diff pages.
    func invalidateEvidence(contentChanged: Bool) {
        peekCache = [:]
        peeks = [:]
        docPeekCache = [:]
        docPeeks = [:]
        claims = [:]
        findingDetails = [:]
        guard contentChanged else { return }
        verification = nil
        history.reset()
        findings.reset()
        for loader in connectionLoaders.values {
            loader.reset()
        }
        for loader in implementationLoaders.values {
            loader.reset()
        }
        for loader in sectionDiffLoaders.values {
            loader.reset()
        }
    }

    // MARK: Lock tab and Verify sheet

    /// documents.verification (the Lock tab's lockfile and the Verify sheet's proposal). Loaded once; `force`
    /// asks again (after a Verify, an undo, or the head moved).
    @discardableResult
    public func loadVerification(force: Bool = false) async -> VerificationInfo? {
        if verification != nil, !force {
            return verification
        }
        isLoadingVerification = true
        verificationError = nil
        defer { isLoadingVerification = false }
        do {
            let loaded = try await backend.documentsVerification(DocumentsVerificationParams(scope: target.scope, docUID: target.docUID))
            verification = loaded
            return loaded
        } catch {
            let mapped = ReaderError(error)
            if mapped.kind != .cancelled {
                verificationError = mapped
            }
            return nil
        }
    }

    // MARK: Peeks

    /// What a code peek would be cached under.
    public static func peekKey(path: String?, lineRange: LineRange?, symbol: String?) -> String {
        "\(path ?? "")|\(lineRange.map { "\($0.start)-\($0.end)" } ?? "")|\(symbol ?? "")"
    }

    /// code.peek: current lines plus the hunks changed since verified. A blob plumbd cannot read is
    /// `.notAvailable`, an honest state. Cached per path, range and symbol; `peeks[key]` follows along.
    @discardableResult
    public func codePeek(path: String? = nil, lineRange: LineRange? = nil, symbol: String? = nil) async -> PeekState<CodePeek> {
        let key = Self.peekKey(path: path, lineRange: lineRange, symbol: symbol)
        if let cached = peekCache[key], !isFailure(cached) {
            return cached
        }
        peeks[key] = .loading
        let state: PeekState<CodePeek>
        do {
            let params = CodePeekParams(scope: target.scope, path: path, lineRange: lineRange, symbol: symbol, docUID: target.docUID)
            state = try await .ready(backend.codePeek(params))
        } catch {
            state = Self.peekFailure(error)
        }
        if case let .failed(failure) = state, failure.kind == .cancelled {
            peeks[key] = nil
            return state
        }
        peekCache[key] = state
        peeks[key] = state
        return state
    }

    /// A document link's card: documents.get of the target (a doc in this scope).
    @discardableResult
    public func docPeek(docUID: String) async -> PeekState<DocumentDetail> {
        if let cached = docPeekCache[docUID], !isFailure(cached) {
            return cached
        }
        docPeeks[docUID] = .loading
        let state: PeekState<DocumentDetail>
        do {
            state = try await .ready(backend.documentsGet(DocumentsGetParams(scope: target.scope, docUID: docUID)))
        } catch {
            state = Self.peekFailure(error)
        }
        if case let .failed(failure) = state, failure.kind == .cancelled {
            docPeeks[docUID] = nil
            return state
        }
        docPeekCache[docUID] = state
        docPeeks[docUID] = state
        return state
    }

    private func isFailure(_ state: PeekState<some Sendable>) -> Bool {
        if case .failed = state {
            return true
        }
        return false
    }

    private static func peekFailure<V>(_ error: any Error) -> PeekState<V> {
        let mapped = ReaderError(error)
        return mapped.kind == .blobUnavailable ? .notAvailable : .failed(mapped)
    }
}

public extension PeekState {
    /// The sentence a card shows instead of text: nil when there is text (or it is still loading).
    var notice: String? {
        switch self {
        case .notAvailable: ReaderCatalog.required("peek.notAvailable")
        case let .failed(error): error.message
        case .loading, .ready: nil
        }
    }
}

/// The uid a panels object asks about, readable from the loaders' requests on any thread.
final class PanelIdentity: @unchecked Sendable {
    private let lock = NSLock()
    private var uid: String

    init(_ uid: String) { self.uid = uid }

    var docUID: String {
        get { lock.withLock { uid } }
        set { lock.withLock { uid = newValue } }
    }
}
