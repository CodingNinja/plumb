import Foundation
import Observation
import PlumbClient

/// Source mode's data: the file's lines (documents.source, 2000 a page) turned into a RenderDocument, page by page.
/// The first page builds the document; each later page is built off the main actor and appended below it, so what
/// is on screen never reflows. A file over 2 MB (`ReaderState.tooLarge`) opens only this mode, with its note.
/// `generation` changes only when the document is replaced (a new context, a new version of the file), never when a
/// page is appended; the view reinstalls on a generation change and installs the new blocks otherwise.
@MainActor
@Observable
public final class SourceModeModel {
    public private(set) var document: RenderDocument?
    public private(set) var isLoading = false
    /// The file has lines the loader has not fetched yet.
    public private(set) var hasMore = false
    public private(set) var error: ReaderError?
    public private(set) var generation = 0
    /// The line count of the file, once the first page has answered.
    public private(set) var totalLines = 0
    /// The over-2-MB note, shown under the text; nil for a file Rendered mode can open too.
    public let note: String?

    @ObservationIgnored private let panels: ReaderPanels
    @ObservationIgnored private var structure: SourceStructure
    @ObservationIgnored private var context: RenderContext
    @ObservationIgnored private var meta: ResultMeta
    @ObservationIgnored private var builtLines = 0
    @ObservationIgnored private var builtOid: String?

    /// `rendered` is the Rendered mode's document (if it has one): its block kinds and ranges colour the source.
    public init(panels: ReaderPanels, rendered: RenderDocument?, context: RenderContext, note: String? = nil, meta: ResultMeta? = nil) {
        self.panels = panels
        structure = rendered.map(SourceStructure.init(document:)) ?? SourceStructure()
        self.context = context
        self.meta = meta ?? rendered?.meta.result ?? ResultMeta(snapshotID: "", generation: 0, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
        self.note = note
    }

    /// Loads the first page of lines (nothing when already loaded).
    public func load() async {
        await panels.source.load()
        await sync()
    }

    /// Loads the next page of lines and appends it.
    public func loadMore() async {
        await panels.source.loadMore()
        await sync()
    }

    /// Loads pages until the line holding `sourceOffset` is in the document (or the file ends), so a reading position
    /// from another mode can be restored.
    public func ensureLoaded(sourceOffset: Int) async {
        await load()
        while hasMore, let end = panels.source.items.last.map({ Int($0.startOffset) + $0.text.utf8.count }), end < sourceOffset {
            await loadMore()
        }
    }

    /// Builds the document again with another type context (text size, style).
    public func rebuild(context: RenderContext) async {
        self.context = context
        reset()
        await sync()
    }

    /// Takes colour from a newer render of the document (more pages arrived) and rebuilds what is shown.
    public func refreshStructure(from rendered: RenderDocument) async {
        let next = SourceStructure(document: rendered)
        guard next != structure else { return }
        structure = next
        meta = rendered.meta.result
        reset()
        await sync()
    }

    /// The installed offset of a UTF-8 source offset, nil while that line is not loaded.
    public func renderedOffset(forSourceOffset offset: Int) -> Int? {
        document?.renderedOffset(forSourceOffset: offset)
    }

    private func reset() {
        document = nil
        builtLines = 0
        builtOid = nil
        generation += 1
    }

    private func sync() async {
        let loader = panels.source
        error = loader.error
        isLoading = loader.isLoading
        guard let info = loader.info else {
            hasMore = loader.hasMore
            return
        }
        if builtOid != nil, builtOid != info.contentOid || loader.items.count < builtLines {
            reset()
        }
        totalLines = Int(info.totalLines)
        hasMore = loader.hasMore
        guard builtLines < loader.items.count else { return }
        let lines = Array(loader.items[builtLines...])
        let builder = SourceModeBuilder(
            structure: structure,
            context: context,
            docUID: panels.target.docUID,
            contentOid: info.contentOid,
            totalLines: totalLines,
            meta: meta
        )
        let current = document
        let more = loader.hasMore
        do {
            let next = try await Task.detached(priority: .userInitiated) {
                if let current {
                    return try builder.appending(lines: lines, to: current, hasMore: more)
                }
                return try builder.firstDocument(lines: lines, hasMore: more)
            }.value
            document = next
            builtLines += lines.count
            builtOid = info.contentOid
        } catch {
            self.error = ReaderError(error)
        }
    }
}

/// Changes since verified: the backend's section diff (documents.sectionDiff) against the lockfile baseline, or
/// against the previous commit when the document has none (`note` says so), built into a RenderDocument.
@MainActor
@Observable
public final class ChangesModeModel {
    public private(set) var document: RenderDocument?
    public private(set) var isLoading = false
    public private(set) var error: ReaderError?
    /// "Not verified, so shown against the previous commit"; nil when the baseline is the lockfile.
    public private(set) var note: String?
    /// The diff loaded and has no changes (the document then holds the empty-state copy).
    public private(set) var isEmpty = false
    public private(set) var changes: [SectionChange] = []
    public private(set) var info: SectionDiffInfo?

    @ObservationIgnored private let panels: ReaderPanels
    @ObservationIgnored private let rendered: RenderDocument
    @ObservationIgnored private var context: RenderContext
    @ObservationIgnored private let base: DiffBase
    @ObservationIgnored private var loadedBaseline: Int?

    public init(panels: ReaderPanels, rendered: RenderDocument, context: RenderContext, base: DiffBase = .verified) {
        self.panels = panels
        self.rendered = rendered
        self.context = context
        self.base = base
    }

    /// Loads every page of the diff and builds the document. Does nothing when the baseline has not moved since.
    public func load() async {
        if loadedBaseline == panels.baselineGeneration, document != nil {
            return
        }
        isLoading = true
        defer { isLoading = false }
        let loader = panels.sectionDiff(base: base)
        if loadedBaseline != nil, loadedBaseline != panels.baselineGeneration {
            await loader.reload()
        } else {
            await loader.load()
        }
        while loader.hasMore, loader.error == nil {
            await loader.loadMore()
        }
        error = loader.error
        guard loader.error == nil, loader.hasLoaded else { return }
        loadedBaseline = panels.baselineGeneration
        changes = loader.items
        info = loader.info
        isEmpty = loader.items.isEmpty
        note = ChangesModeBuilder.fallbackNote(for: loader.info)
        build()
    }

    /// Builds the document again with another type context.
    public func rebuild(context: RenderContext) {
        self.context = context
        if loadedBaseline != nil {
            build()
        }
    }

    /// The installed offset of a UTF-8 source offset; nil when no section holds it (the view then starts at the top).
    public func renderedOffset(forSourceOffset offset: Int) -> Int? {
        document?.renderedOffset(forSourceOffset: offset)
    }

    private func build() {
        let builder = ChangesModeBuilder(context: context, rendered: rendered)
        do {
            document = try builder.document(changes: changes, info: info)
        } catch {
            self.error = ReaderError(error)
        }
    }
}
