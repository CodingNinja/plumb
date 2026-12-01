import Foundation
import Observation
import PlumbClient

/// One page of a paged read: the rows, where the next page starts, a token that must not change between pages (the
/// content oid or head commit the pages describe) and what only the first page carries (totals, base commit).
struct LoaderPage<Item: Sendable, Info: Sendable>: Sendable {
    var items: [Item]
    var nextCursor: String?
    var version: String?
    var info: Info
    /// The first page's `_meta.indexing`: the repository's first index is still running, so an empty page may only be
    /// not indexed yet (b2-16).
    var indexing: IndexProgress?
}

/// A list the inspector loads page by page with `next_cursor` and a limit (S9, S10): never an offset, never every
/// row at once. A page of another version (the file changed between pages) throws `stale_snapshot` and the list
/// starts over on the next `load()`. Used for connections, history, findings, implementation, source and the
/// section diff.
@MainActor
@Observable
public final class PagedLoader<Item: Sendable, Info: Sendable> {
    public private(set) var items: [Item] = []
    /// What the first page carried besides rows (for example the source's line total).
    public private(set) var info: Info?
    public private(set) var isLoading = false
    /// The page after the last one loaded exists.
    public private(set) var hasMore = false
    public private(set) var error: ReaderError?
    /// A first page has been loaded since the last reset.
    public private(set) var hasLoaded = false
    /// The first page said the repository's first index is still running (`_meta.indexing`): an empty list is
    /// "not indexed yet", not "none" (b2-16).
    public private(set) var indexing: IndexProgress?

    @ObservationIgnored private let fetch: @Sendable (String?) async throws -> LoaderPage<Item, Info>
    @ObservationIgnored private var nextCursor: String?
    @ObservationIgnored private var version: String?
    @ObservationIgnored private var generation = 0
    @ObservationIgnored private var task: Task<Void, Never>?

    init(fetch: @escaping @Sendable (String?) async throws -> LoaderPage<Item, Info>) {
        self.fetch = fetch
    }

    /// Loads the first page when nothing is loaded yet (a no-op afterwards or while loading).
    public func load() async {
        guard !hasLoaded, !isLoading else {
            await settled()
            return
        }
        await run(cursor: nil, replacing: true)
    }

    /// Loads the page after the last one.
    public func loadMore() async {
        guard hasMore, !isLoading, let nextCursor else {
            await settled()
            return
        }
        await run(cursor: nextCursor, replacing: false)
    }

    /// Loads the first page again, keeping what is shown until it lands (a refresh when the index moves on: the
    /// indexing state stays up meanwhile instead of flashing "Reading...").
    public func refresh() async {
        guard !isLoading else {
            await settled()
            return
        }
        await run(cursor: nil, replacing: true, keepError: true)
    }

    /// Forgets the rows and loads the first page again.
    public func reload() async {
        reset()
        await run(cursor: nil, replacing: true)
    }

    /// Forgets everything; nothing in flight lands afterwards.
    public func reset() {
        generation += 1
        task?.cancel()
        task = nil
        items = []
        info = nil
        isLoading = false
        hasMore = false
        hasLoaded = false
        indexing = nil
        error = nil
        nextCursor = nil
        version = nil
    }

    /// Waits for the request in flight, if any.
    public func settled() async {
        await task?.value
    }

    /// Changes the rows already loaded (a judgment changed a state) without a request.
    func update(_ transform: (inout [Item]) -> Void) {
        transform(&items)
    }

    private func run(cursor: String?, replacing: Bool, keepError: Bool = false) async {
        generation += 1
        let mine = generation
        isLoading = true
        if !keepError {
            error = nil
        }
        let fetch = fetch
        let task = Task { [weak self] in
            do {
                let page = try await fetch(cursor)
                self?.accept(page, generation: mine, replacing: replacing)
            } catch {
                self?.fail(error, generation: mine)
            }
        }
        self.task = task
        await withTaskCancellationHandler { await task.value } onCancel: { task.cancel() }
    }

    private func accept(_ page: LoaderPage<Item, Info>, generation mine: Int, replacing: Bool) {
        guard mine == generation else { return }
        isLoading = false
        error = nil
        if !replacing, let version, let pageVersion = page.version, version != pageVersion {
            // The file changed between pages: what is shown is a mix of two versions, so start over.
            error = ReaderError(kind: .staleSnapshot, messageKey: "error.stale_snapshot")
            items = []
            info = nil
            hasLoaded = false
            hasMore = false
            nextCursor = nil
            self.version = nil
            return
        }
        if replacing {
            items = page.items
            info = page.info
            version = page.version
            indexing = page.indexing
        } else {
            items += page.items
        }
        nextCursor = page.nextCursor
        hasMore = page.nextCursor != nil
        hasLoaded = true
    }

    private func fail(_ failure: any Error, generation mine: Int) {
        guard mine == generation else { return }
        isLoading = false
        let mapped = ReaderError(failure)
        if mapped.kind == .cancelled {
            return
        }
        indexing = nil
        error = mapped
    }
}

extension PagedLoader {
    /// The "Still indexing" state to show instead of the list (b2-16): the read failed with plumb_code `indexing`, or
    /// it loaded nothing while `_meta.indexing` said the first index is still running. Nil otherwise: rows, a real
    /// empty list and real failures keep their own states.
    var indexingProgress: IndexProgress? {
        if let progress = error?.indexProgress {
            return progress
        }
        if hasLoaded, items.isEmpty, !hasMore, let indexing {
            return indexing
        }
        return nil
    }
}
