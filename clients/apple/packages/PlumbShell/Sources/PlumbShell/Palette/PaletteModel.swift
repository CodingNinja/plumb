import Foundation
import Observation
import PlumbClient

/// Where the palette searches: the window's repository and scope, read when the palette opens.
public struct PaletteContext: Equatable, Sendable {
    public var repoID: String?
    public var scope: Scope?
    /// The repository's checkout on this Mac, where the daemon's text search runs; nil without one.
    public var repoRoot: String?
    /// The repository and scope in words ("telltale · main"), for the footer.
    public var title: String
    /// False for a scope that is not the main checkout: the daemon's text search then still reads the checkout.
    public var textSearchMatchesScope: Bool

    public init(repoID: String? = nil, scope: Scope? = nil, repoRoot: String? = nil, title: String, textSearchMatchesScope: Bool = true) {
        self.repoID = repoID
        self.scope = scope
        self.repoRoot = repoRoot
        self.title = title
        self.textSearchMatchesScope = textSearchMatchesScope
    }
}

/// The command palette (APP_DESIGN 4.5.18): one field, rows grouped by kind, a selection the keyboard moves. It
/// matches Systems, Decisions, Ideas, document titles and commands on this side (from a catalog read once per
/// repository and scope, read again when an index run ends) and asks the daemon's `knowledge.search` for the text of
/// documents and sections, 80 ms after the last key, dropping answers that a newer query has overtaken. Nothing here
/// blocks the main thread: matching runs in a detached task, searching awaits the daemon.
@MainActor
@Observable
public final class PaletteModel {
    public enum Notice: Equatable, Sendable {
        /// The daemon is not reachable: matching on this side still works, text search is paused.
        case offline
        /// The repository is still being read; results may be partial.
        case indexing
        /// The text search failed for another reason.
        case searchUnavailable
    }

    /// How long a pause in typing is before the daemon is asked.
    public static let debounce: Duration = .milliseconds(80)
    /// The most recent items kept per repository.
    public static let recentLimit = 8
    static let recentsKeyPrefix = "plumb.palette.recents."

    public var query = "" {
        didSet { if query != oldValue { queryChanged() } }
    }
    public private(set) var sections: [PaletteSection] = []
    public var selection: String?
    public private(set) var prefix: PalettePrefix = .none
    /// True from a key press until the daemon has answered (or the query needs no answer).
    public private(set) var isSearching = false
    /// The number of rows once the results have settled; nil while they are still coming. VoiceOver reads it.
    public private(set) var settledCount: Int?
    public private(set) var context = PaletteContext(title: "")
    public private(set) var isCatalogLoading = false
    /// The words the palette read as filters and shows as capsules in the field, in the order typed. The field's
    /// `query` holds only the words left over.
    public private(set) var tokens: [PaletteToken] = []
    /// How the daemon read the question last (nil: plain text, or the daemon cannot say).
    public private(set) var understanding: KnowledgeUnderstandResult?
    /// The subject of a "why" question that has no recorded reason, for the calm row that says so.
    public private(set) var answerGap: String?

    /// What the window does with a chosen row; set by the host.
    @ObservationIgnored public var onActivate: @MainActor (PaletteItem, LinkClickModifiers) -> Void = { _, _ in }

    @ObservationIgnored private let source: any PaletteDataSource
    @ObservationIgnored private let contextProvider: @MainActor () -> PaletteContext
    @ObservationIgnored private let commandsProvider: @MainActor () -> [PaletteItem]
    @ObservationIgnored private let offlineProvider: @MainActor () -> Bool
    @ObservationIgnored private let indexingProvider: @MainActor () -> Bool
    @ObservationIgnored private let defaults: UserDefaults
    @ObservationIgnored private var commands: [PaletteItem] = []
    @ObservationIgnored private var catalog = PaletteCatalog()
    @ObservationIgnored private var catalogKey: CatalogKey?
    @ObservationIgnored private var catalogTask: Task<Void, Never>?
    @ObservationIgnored private var changesTask: Task<Void, Never>?
    @ObservationIgnored private var localTask: Task<Void, Never>?
    @ObservationIgnored private var searchTask: Task<Void, Never>?
    @ObservationIgnored private var generation = 0
    @ObservationIgnored private var localItems: [PaletteItem] = []
    @ObservationIgnored private var remote: [PaletteItem] = []
    @ObservationIgnored private var terms: [String] = []
    @ObservationIgnored private var searchFailed = false
    /// Words the person turned back into text: the daemon does not read them as filters again.
    @ObservationIgnored private var plainWords: Set<String> = []
    @ObservationIgnored private var understood: PaletteUnderstood?
    /// True while the model itself rewrites the field (tokens forming): that is not a new query.
    @ObservationIgnored private var isCommitting = false
    @ObservationIgnored private var localReady = true

    private struct CatalogKey: Equatable {
        var repoID: String
        var scope: Scope
    }

    public init(
        source: any PaletteDataSource,
        context: @escaping @MainActor () -> PaletteContext,
        commands: @escaping @MainActor () -> [PaletteItem],
        isOffline: @escaping @MainActor () -> Bool = { false },
        isIndexing: @escaping @MainActor () -> Bool = { false },
        defaults: UserDefaults = .standard
    ) {
        self.source = source
        contextProvider = context
        commandsProvider = commands
        offlineProvider = isOffline
        indexingProvider = isIndexing
        self.defaults = defaults
    }

    isolated deinit {
        catalogTask?.cancel()
        changesTask?.cancel()
        localTask?.cancel()
        searchTask?.cancel()
    }

    // MARK: Lifecycle

    /// Called when the panel appears: reads the window's place, the commands that are enabled now, the recent items,
    /// and the catalog if this repository and scope have none yet.
    public func open() {
        context = contextProvider()
        commands = commandsProvider()
        tokens = []
        plainWords = []
        resetUnderstanding()
        query = ""
        queryChanged()
        loadCatalogIfNeeded()
    }

    /// Called when the panel goes away: nothing keeps running for a closed palette (the catalog stays).
    public func close() {
        localTask?.cancel()
        searchTask?.cancel()
        generation += 1
        isSearching = false
    }

    // MARK: State for the view

    public var hasQuery: Bool { !query.trimmingCharacters(in: .whitespaces).isEmpty || !tokens.isEmpty }
    public var hasTokens: Bool { !tokens.isEmpty }

    /// Everything asked, as the daemon reads it: the filters' words, then the text in the field.
    var fullQuery: String { tokenPrefix + query }
    private var tokenPrefix: String { tokens.isEmpty ? "" : tokens.map(\.words).joined(separator: " ") + " " }
    /// What the person asked in words, for the "no results" line.
    public var displayQuery: String { fullQuery.trimmingCharacters(in: .whitespaces) }

    /// The line under the field that says how the question was read; nil when it was not understood.
    public var readBack: String? { understanding.flatMap(PaletteReadBack.line) }
    /// The same, for VoiceOver.
    public var readBackSpoken: String? { understanding.flatMap(PaletteReadBack.spoken) }
    /// True when a count in the line may be low (a list was cut short, or the repository is still being read).
    public var readBackIsPartial: Bool { understanding?.partial ?? false }

    /// Questions made from this repository's own names, for the empty palette ("ideas in Helm", "why SQLite").
    public var examples: [String] {
        var out: [String] = []
        if let system = catalog.systems.first(where: { row in catalog.ideas.contains { $0.subsystem == row.key } }) {
            out.append(String(localized: ShellText.palette("palette.example.ideas \(system.title)")))
        }
        let skip: Set<String> = ["use", "the", "for", "and", "with", "to", "a", "an", "of", "in", "on", "we", "our"]
        if let decision = catalog.decisions.first {
            let words = decision.title.split(whereSeparator: { !$0.isLetter && !$0.isNumber }).map(String.init)
                .filter { !skip.contains($0.lowercased()) }.prefix(2)
            if !words.isEmpty { out.append(String(localized: ShellText.palette("palette.example.why \(words.joined(separator: " "))"))) }
        }
        return out
    }
    /// "How does billing work?" with this repository's first system, for the empty palette when AI is on (m89-15).
    public var explainExample: String? {
        catalog.systems.first.map { String(localized: ShellText.palette("palette.example.how \($0.title)")) }
    }

    /// What a "How does ___ work?" question asks about ("billing" in "how does billing work?"), else nil. The palette
    /// answers it on this Mac above the results (APP_DESIGN 11.9 `explainArea`).
    public var explainSubject: String? { Self.explainSubject(in: query) }

    nonisolated static func explainSubject(in text: String) -> String? {
        let pattern = /^\s*how\s+(?:does|do|is|are)\s+(?:the\s+)?(.+?)\s+work(?:s|ing)?\s*\??\s*$/.ignoresCase()
        guard let match = text.firstMatch(of: pattern) else { return nil }
        let subject = String(match.1).trimmingCharacters(in: .whitespacesAndNewlines)
        return subject.isEmpty ? nil : subject
    }

    public var items: [PaletteItem] { sections.flatMap(\.items) }

    /// The words the highlight marks.
    public var highlightTerms: [String] { terms }

    /// A calm line above the footer, or nil.
    public var notice: Notice? {
        if offlineProvider() { return .offline }
        if indexingProvider() { return .indexing }
        if searchFailed { return .searchUnavailable }
        return nil
    }

    /// True when a query found nothing (and nothing more is coming).
    public var showsNoResults: Bool {
        hasQuery && sections.isEmpty && !isSearching && localReady && answerGap == nil
    }

    public var isShowingRecents: Bool {
        !hasQuery && sections.first?.kind == nil && !sections.isEmpty
    }

    public var selectedItem: PaletteItem? {
        selection.flatMap { id in items.first { $0.id == id } }
    }

    // MARK: Keyboard

    public func moveSelection(by delta: Int) {
        let all = items
        guard !all.isEmpty else { return }
        guard let current = selection.flatMap({ id in all.firstIndex { $0.id == id } }) else {
            selection = (delta > 0 ? all.first : all.last)?.id
            return
        }
        selection = all[min(max(current + delta, 0), all.count - 1)].id
    }

    /// Tab and Shift-Tab: the first row of the next (or previous) section, wrapping round.
    public func jumpSection(forward: Bool) {
        guard sections.count > 1 else { return }
        let current = sections.firstIndex { section in section.items.contains { $0.id == selection } } ?? 0
        let next = (current + (forward ? 1 : sections.count - 1)) % sections.count
        selection = sections[next].items.first?.id
    }

    /// Return on the selected row, with the modifiers held.
    public func activateSelection(modifiers: LinkClickModifiers) {
        guard let item = selectedItem else { return }
        activate(item, modifiers: modifiers)
    }

    public func activate(_ item: PaletteItem, modifiers: LinkClickModifiers) {
        recordRecent(item)
        recordPick(item)
        onActivate(item, modifiers)
    }

    /// Search learning: the daemon remembers which row was opened for the words typed (fire and forget).
    private func recordPick(_ item: PaletteItem) {
        let rest = (tokens.isEmpty ? PalettePrefix.parse(query).rest : fullQuery).trimmingCharacters(in: .whitespaces)
        guard !rest.isEmpty, let root = context.repoRoot, let pick = item.pick ?? Self.pick(for: item) else { return }
        let source = source
        Task.detached(priority: .utility) { await source.recordPick(pick, query: rest, repoPath: root) }
    }

    /// The pick of a row matched on this side: systems, decisions and ideas by key (the ids the daemon's hits carry).
    nonisolated static func pick(for item: PaletteItem) -> PalettePick? {
        switch item.target {
        case let .system(key): PalettePick(id: key, kind: KnowledgeResultKind.system.rawValue)
        case let .decision(key): PalettePick(id: key, kind: KnowledgeResultKind.decision.rawValue)
        case let .idea(key): PalettePick(id: key, kind: KnowledgeResultKind.idea.rawValue)
        case let .document(docUID, _, anchor): PalettePick(
                id: anchor.map { "\(docUID)#\($0)" } ?? docUID,
                kind: (anchor == nil ? KnowledgeResultKind.doc : .section).rawValue
            )
        case .command: nil
        }
    }

    /// "Search everything": drops the prefix the query starts with.
    public func clearPrefix() {
        query = PalettePrefix.parse(query).rest.trimmingCharacters(in: .whitespaces)
    }

    // MARK: Query

    private func queryChanged() {
        if isCommitting { return }
        localTask?.cancel()
        searchTask?.cancel()
        generation += 1
        let mine = generation
        let parsed = tokens.isEmpty ? PalettePrefix.parse(query) : (prefix: PalettePrefix.none, rest: query)
        prefix = parsed.prefix
        terms = PaletteMatcher.terms(parsed.rest)
        searchFailed = false
        // An understood question keeps its rows on screen until the new reading arrives, so typing does not flicker.
        let reads = understandApplies(parsed)
        let holding = reads && (!tokens.isEmpty || understanding != nil)
        if !holding {
            remote = []
            selection = nil
        }
        settledCount = nil

        if terms.isEmpty, parsed.prefix == .none, tokens.isEmpty {
            localItems = []
            isSearching = false
            localReady = true
            resetUnderstanding()
            apply(recents())
            return
        }
        if !reads { resetUnderstanding() }
        let needsRemote = remoteApplies(parsed) || reads
        isSearching = needsRemote
        localReady = false
        let (catalog, commands, kinds, terms, prefix) = (catalog, commands, parsed.prefix.kinds, terms, parsed.prefix)
        // Document titles and paths are matched by the daemon (prefix, fuzzy, initials) whenever it is asked; this side
        // matches them only when it is not (a "/" path prefix, offline, no checkout).
        let localDocuments = !needsRemote
        if tokens.isEmpty {
            localTask = Task { [weak self] in
                let found = await Task.detached(priority: .userInitiated) {
                    Self.match(catalog: catalog, commands: commands, kinds: kinds, terms: terms, prefix: prefix, documents: localDocuments)
                }.value
                guard let self, !Task.isCancelled, mine == generation else { return }
                localItems = found
                localReady = true
                rebuild()
            }
        } else {
            // The filters already say what is asked: the rows come from the daemon's reading.
            localItems = []
            localReady = true
        }
        if needsRemote { scheduleSearch(rest: parsed.rest, generation: mine, reads: reads) }
    }

    private func remoteApplies(_ parsed: (prefix: PalettePrefix, rest: String)) -> Bool {
        guard parsed.prefix == .none, context.repoRoot != nil, !offlineProvider() else { return false }
        return terms.joined().count >= 2
    }

    /// Whether the daemon is asked to read the question: filters are there, or three letters are typed.
    private func understandApplies(_ parsed: (prefix: PalettePrefix, rest: String)) -> Bool {
        guard parsed.prefix == .none, context.repoRoot != nil, !offlineProvider() else { return false }
        return !tokens.isEmpty || parsed.rest.trimmingCharacters(in: .whitespaces).count >= 3
    }

    private func scheduleSearch(rest: String, generation mine: Int, reads: Bool) {
        guard let root = context.repoRoot else { return }
        let source = source
        let terms = terms
        let full = fullQuery
        let plain = plainWords.sorted()
        let searchesText = remoteApplies((prefix: .none, rest: rest))
        searchTask = Task { [weak self] in
            do {
                try await Task.sleep(for: Self.debounce)
                async let reading: KnowledgeUnderstandResult? = reads ? source.understand(query: full, plainWords: plain, repoPath: root) : nil
                async let found: Result<[KnowledgeSearchHit], Error>? = searchesText ? Self.attempt { try await source.search(query: rest, repoPath: root, limit: 25) } : nil
                let (read, first) = await (reading, found)
                guard let self, !Task.isCancelled, mine == generation else { return }
                var hits = first
                if let read, read.understood {
                    adopt(read)
                    // The words nothing claimed are what documents are searched for.
                    let subject = read.leftover.trimmingCharacters(in: .whitespaces)
                    if PaletteMatcher.terms(subject).joined().count < 2 {
                        hits = nil
                    } else if subject.caseInsensitiveCompare(rest.trimmingCharacters(in: .whitespaces)) != .orderedSame {
                        hits = await Self.attempt { try await source.search(query: subject, repoPath: root, limit: 25) }
                    }
                } else {
                    resetUnderstanding()
                }
                guard !Task.isCancelled, mine == generation else { return }
                switch hits {
                case let .success(list)?: remote = list.map { Self.item(for: $0, terms: terms) }
                case .failure(is CancellationError)?: return
                case .failure?: searchFailed = true
                case nil: remote = []
                }
            } catch {
                return
            }
            guard let self, !Task.isCancelled, mine == generation else { return }
            isSearching = false
            rebuild()
        }
    }

    private nonisolated static func attempt<T: Sendable>(_ work: @Sendable () async throws -> T) async -> Result<T, Error> {
        do { return .success(try await work()) } catch { return .failure(error) }
    }

    // MARK: Understanding

    private func resetUnderstanding() {
        understanding = nil
        understood = nil
        answerGap = nil
    }

    /// Takes the daemon's reading: its words become filters in the field (the settled ones only: a word still being
    /// typed could grow into another), and its rows become the answer and the sections.
    private func adopt(_ reading: KnowledgeUnderstandResult) {
        let before = tokenPrefix.unicodeScalars.count
        let have = Set(tokens.map(\.id))
        let fresh = reading.tokens.filter { $0.settled && Int($0.start) >= before && !have.contains(PaletteToken($0).id) }
        if !fresh.isEmpty { commit(fresh, offset: before) }
        understanding = reading
        let built = PaletteUnderstood(reading)
        understood = built
        answerGap = built.gap
    }

    /// Moves recognised words out of the text into capsules.
    private func commit(_ fresh: [KnowledgeUnderstandToken], offset: Int) {
        var scalars = Array(query.unicodeScalars)
        let endsWithSpace = scalars.last.map { $0.properties.isWhitespace } ?? false
        for t in fresh.sorted(by: { $0.start > $1.start }) {
            let (from, to) = (Int(t.start) - offset, Int(t.end) - offset)
            guard from >= 0, to <= scalars.count, from < to else { return }
            scalars.removeSubrange(from ..< to)
        }
        var text = String(String.UnicodeScalarView(scalars)).split(separator: " ", omittingEmptySubsequences: true).joined(separator: " ")
        if !text.isEmpty, endsWithSpace { text += " " }
        isCommitting = true
        tokens += fresh.map(PaletteToken.init)
        query = text
        isCommitting = false
    }

    // MARK: Filters

    /// Turns one filter back into the words it came from, as plain text (the daemon does not read them again).
    public func removeToken(_ id: String) {
        guard let at = tokens.firstIndex(where: { $0.id == id }) else { return }
        let removed = tokens.remove(at: at)
        plainWords.formUnion(removed.plainWords)
        resetUnderstanding()
        isCommitting = true
        query = removed.words + (query.isEmpty ? "" : " " + query)
        isCommitting = false
        queryChanged()
    }

    /// Delete in an empty field: the last filter becomes text, as Mail's search tokens do.
    @discardableResult
    public func removeLastToken() -> Bool {
        guard query.isEmpty, let last = tokens.last else { return false }
        removeToken(last.id)
        return true
    }

    /// Esc with filters in the field: all of them become plain words again. A second Esc closes the palette.
    @discardableResult
    public func removeAllTokens() -> Bool {
        guard !tokens.isEmpty else { return false }
        let words = tokens.map(\.words)
        for t in tokens { plainWords.formUnion(t.plainWords) }
        tokens = []
        resetUnderstanding()
        isCommitting = true
        query = ([words.joined(separator: " "), query].filter { !$0.isEmpty }).joined(separator: " ")
        isCommitting = false
        queryChanged()
        return true
    }

    /// A row for one daemon hit, with the daemon's ranking (the order of `hits`), highlights and pick.
    nonisolated static func item(for hit: KnowledgeSearchHit, terms: [String]) -> PaletteItem {
        let doc = hit.doc
        let path = doc?.path ?? ""
        let docUID = doc?.docID ?? hit.id
        let matched = hit.why.terms
        let pick = PalettePick(id: hit.id, kind: hit.kind.rawValue)
        let ranges = hit.highlights
        func palette(_ list: [KnowledgeRange]?) -> [PaletteRange]? {
            list.map { $0.map { PaletteRange(start: Int($0.start), end: Int($0.end)) } }
        }
        switch hit.kind {
        case .system, .decision, .idea:
            let title = hit.heading ?? hit.id
            let (kind, target): (PaletteKind, PaletteTarget) = switch hit.kind {
            case .system: (.system, .system(key: hit.id))
            case .decision: (.decision, .decision(key: hit.id))
            default: (.idea, .idea(key: hit.id))
            }
            return PaletteItem(
                id: "\(kindPrefix(kind)):\(hit.id)", kind: kind, title: title, matched: matched, target: target,
                titleRanges: palette(ranges?.heading), pick: pick
            )
        default:
            break
        }
        if hit.kind == .section, let heading = hit.heading, !heading.isEmpty {
            let snippet = Self.tidy(hit.snippet)
            return PaletteItem(
                id: "section:\(hit.id)", kind: .document, title: heading, detail: path.isEmpty ? doc?.title : path,
                snippet: snippet, matched: matched,
                target: .document(docUID: docUID, path: path, anchor: hit.anchor),
                // Tidying a snippet moves its characters, so its ranges hold only when tidying changed nothing.
                titleRanges: palette(ranges?.heading), snippetRanges: snippet == hit.snippet ? palette(ranges?.snippet) : nil,
                pick: pick
            )
        }
        return PaletteItem(
            id: "doc:\(docUID)", kind: .document, title: doc?.title ?? path, detail: path, snippet: nil, matched: matched,
            target: .document(docUID: docUID, path: path, anchor: nil),
            titleRanges: doc?.title == nil ? palette(ranges?.path) : palette(ranges?.title), pick: pick
        )
    }

    /// The id prefix of a row of `kind` matched on this side ("system:<key>"), so a daemon hit replaces it.
    nonisolated static func kindPrefix(_ kind: PaletteKind) -> String {
        switch kind {
        case .system: "system"
        case .document: "doc"
        case .decision: "decision"
        case .idea: "idea"
        case .command: "command"
        }
    }

    /// A snippet on one line, without the daemon's line breaks or list marks.
    nonisolated static func tidy(_ snippet: String) -> String {
        snippet.split(whereSeparator: \.isNewline).map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }.joined(separator: " ")
    }

    // MARK: Local matching (off the main thread)

    private nonisolated static let limits: [PaletteKind: Int] = [.system: 4, .document: 6, .decision: 4, .idea: 4, .command: 5]
    private nonisolated static let narrowedLimit = 30

    nonisolated static func match(
        catalog: PaletteCatalog, commands: [PaletteItem], kinds: Set<PaletteKind>?, terms: [String], prefix: PalettePrefix,
        documents: Bool = true
    ) -> [PaletteItem] {
        func wanted(_ kind: PaletteKind) -> Bool { kinds?.contains(kind) ?? true }
        func top(_ items: [PaletteItem], _ kind: PaletteKind) -> [PaletteItem] {
            let limit = kinds == nil ? limits[kind, default: 5] : narrowedLimit
            return Array(items.sorted { $0.score > $1.score }.prefix(limit))
        }
        var out: [PaletteItem] = []
        if wanted(.system) {
            out += top(catalog.systems.compactMap { row in
                PaletteMatcher.score(title: row.title, path: row.rootPaths.first, terms: terms).map {
                    PaletteItem(
                        id: "system:\(row.key)", kind: .system, title: row.title, detail: KnowledgeText.systemStatus(row.status),
                        matched: terms, score: $0, target: .system(key: row.key)
                    )
                }
            }, .system)
        }
        if wanted(.document), documents {
            out += top(catalog.documents.compactMap { doc in
                PaletteMatcher.score(title: prefix == .paths ? doc.path : doc.title, path: doc.path, terms: terms).map {
                    PaletteItem(
                        id: "doc:\(doc.docUID)", kind: .document, title: doc.title, detail: doc.path, matched: terms, score: $0,
                        target: .document(docUID: doc.docUID, path: doc.path, anchor: nil)
                    )
                }
            }, .document)
        }
        if wanted(.decision) {
            out += top(catalog.decisions.compactMap { row in
                PaletteMatcher.score(title: row.title, terms: terms).map {
                    PaletteItem(
                        id: "decision:\(row.key)", kind: .decision, title: row.title, detail: KnowledgeText.decisionStatus(row.status),
                        matched: terms, score: $0, target: .decision(key: row.key)
                    )
                }
            }, .decision)
        }
        if wanted(.idea), prefix == .none {
            out += top(catalog.ideas.compactMap { row in
                PaletteMatcher.score(title: row.title, terms: terms).map {
                    PaletteItem(
                        id: "idea:\(row.key)", kind: .idea, title: row.title, detail: KnowledgeText.ideaStatus(row.status),
                        matched: terms, score: $0, target: .idea(key: row.key)
                    )
                }
            }, .idea)
        }
        if wanted(.command) {
            // With a bare ">" every command is listed, in menu order.
            let matched = commands.compactMap { command -> PaletteItem? in
                guard let score = PaletteMatcher.score(title: command.title, path: command.detail, terms: terms) else { return nil }
                var command = command
                command.score = terms.isEmpty ? 0 : score
                command.matched = terms
                return command
            }
            out += terms.isEmpty ? matched : top(matched, .command)
        }
        return out
    }

    // MARK: Merge

    /// Joins this side's rows and the daemon's, one section per kind in the panel's order. Within a kind the daemon's
    /// rows come first, in its order (it ranks prefix, fuzzy and initials matches and past picks); a row this side also
    /// matched is shown once, as the daemon's (it carries the highlight and the pick).
    private func rebuild() {
        if let built = understood, understanding != nil, prefix == .none {
            rebuildUnderstood(built)
            return
        }
        var byKind: [PaletteKind: [PaletteItem]] = [:]
        var seen = Set<String>()
        for item in remote where seen.insert(item.id).inserted {
            byKind[item.kind, default: []].append(item)
        }
        for item in localItems where seen.insert(item.id).inserted {
            byKind[item.kind, default: []].append(item)
        }
        if kinds == nil {
            for kind in [PaletteKind.system, .decision, .idea] { byKind[kind] = byKind[kind].map { Array($0.prefix(Self.limits[kind, default: 4])) } }
            byKind[.document] = byKind[.document].map { Array($0.prefix(10)) }
        }
        // Commands keep their menu order for a bare ">" and are ranked otherwise (the matcher already sorted them).
        apply(PaletteKind.allCases.compactMap { kind in
            byKind[kind].flatMap { $0.isEmpty ? nil : PaletteSection(kind: kind, items: $0) }
        })
    }

    /// An understood question: the answer first, then what fits it by kind, then documents that mention its words.
    private func rebuildUnderstood(_ built: PaletteUnderstood) {
        var sections: [PaletteSection] = []
        var seen = Set<String>()
        if let answer = built.answer {
            sections.append(PaletteSection(kind: answer.kind, items: [answer], isAnswer: true))
            seen.insert(answer.id)
        }
        for kind in [PaletteKind.system, .decision, .idea] {
            let rows = built.rows.filter { $0.kind == kind && seen.insert($0.id).inserted }
            if !rows.isEmpty { sections.append(PaletteSection(kind: kind, items: rows)) }
        }
        let documents = remote.filter { $0.kind == .document && seen.insert($0.id).inserted }.prefix(10)
        if !documents.isEmpty { sections.append(PaletteSection(kind: .document, items: Array(documents))) }
        apply(sections)
    }

    private var kinds: Set<PaletteKind>? { prefix.kinds }

    private func apply(_ built: [PaletteSection]) {
        sections = built
        let all = built.flatMap(\.items)
        if selection == nil || !all.contains(where: { $0.id == selection }) {
            selection = all.first?.id
        }
        if !isSearching, localReady || !hasQuery { settledCount = all.count }
    }

    // MARK: Catalog

    private func loadCatalogIfNeeded() {
        guard let repoID = context.repoID, let scope = context.scope else {
            catalog = PaletteCatalog()
            catalogKey = nil
            changesTask?.cancel()
            return
        }
        let key = CatalogKey(repoID: repoID, scope: scope)
        guard key != catalogKey else { return }
        catalogKey = key
        catalog = PaletteCatalog()
        changesTask?.cancel()
        let source = source
        changesTask = Task { [weak self] in
            for await _ in source.changes(repoID: repoID) {
                guard let self else { return }
                reloadCatalog(key)
            }
        }
        reloadCatalog(key)
    }

    private func reloadCatalog(_ key: CatalogKey) {
        catalogTask?.cancel()
        isCatalogLoading = true
        let source = source
        catalogTask = Task { [weak self] in
            let loaded = await source.catalog(scope: key.scope)
            guard let self, !Task.isCancelled, catalogKey == key else { return }
            catalog = loaded
            isCatalogLoading = false
            if hasQuery || prefix != .none { queryChanged() }
        }
    }

    // MARK: Recent items

    private var recentsKey: String { Self.recentsKeyPrefix + (context.repoID ?? "all") }

    func recents() -> [PaletteSection] {
        guard let data = defaults.data(forKey: recentsKey), let saved = try? JSONDecoder().decode([PaletteItem].self, from: data) else { return [] }
        let live = Dictionary(commands.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        let items = saved.compactMap { item -> PaletteItem? in
            guard item.kind == .command else { return item }
            return live[item.id]
        }
        return items.isEmpty ? [] : [PaletteSection(kind: nil, items: items)]
    }

    func recordRecent(_ item: PaletteItem) {
        var kept = item
        kept.snippet = nil
        kept.titleRanges = nil
        kept.snippetRanges = nil
        kept.answer = nil
        kept.matched = []
        kept.score = 0
        var saved = (defaults.data(forKey: recentsKey).flatMap { try? JSONDecoder().decode([PaletteItem].self, from: $0) }) ?? []
        saved.removeAll { $0.id == kept.id }
        saved.insert(kept, at: 0)
        saved = Array(saved.prefix(Self.recentLimit))
        if let data = try? JSONEncoder().encode(saved) { defaults.set(data, forKey: recentsKey) }
    }
}
