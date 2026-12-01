import PlumbClient

/// Follows `next_cursor` for list ops (S9, S10): every request carries an explicit limit, the walk stops when the
/// daemon sends no cursor, and a cursor that comes back unchanged is a protocol fault, never an endless loop.
enum PagedFetch {
    /// The limit used when the caller sets none.
    static let defaultLimit: Int64 = 50

    /// Fetches pages from `cursor` until the daemon stops sending `next_cursor`; returns every page in order.
    static func pages<Page: Sendable>(
        from cursor: String?,
        fetch: (_ cursor: String?) async throws -> Page,
        next: (Page) -> String?
    ) async throws -> [Page] {
        var pages: [Page] = []
        var cursor = cursor
        var seen: Set<String> = []
        while true {
            let page = try await fetch(cursor)
            pages.append(page)
            guard let following = next(page) else { return pages }
            guard seen.insert(following).inserted else {
                throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
            }
            cursor = following
        }
    }
}

extension ReposListResult {
    /// One result for a walk over every page: all rows, no cursor, the last page's snapshot meta.
    static func merged(_ pages: [ReposListResult]) -> ReposListResult {
        var result = pages[0]
        result.repos = pages.flatMap(\.repos)
        result.nextCursor = nil
        result.meta = pages[pages.count - 1].meta
        return result
    }
}

extension ScopesListResult {
    static func merged(_ pages: [ScopesListResult]) -> ScopesListResult {
        var result = pages[0]
        result.scopes = pages.flatMap(\.scopes)
        result.nextCursor = nil
        result.meta = pages[pages.count - 1].meta
        return result
    }
}

extension TodayListResult {
    static func merged(_ pages: [TodayListResult]) -> TodayListResult {
        var result = pages[0]
        result.items = pages.flatMap(\.items)
        result.nextCursor = nil
        result.meta = pages[pages.count - 1].meta
        return result
    }
}

extension FindingsListResult {
    static func merged(_ pages: [FindingsListResult]) -> FindingsListResult {
        var result = pages[0]
        result.findings = pages.flatMap(\.findings)
        result.nextCursor = nil
        result.meta = pages[pages.count - 1].meta
        return result
    }
}

extension DocumentsListResult {
    static func merged(_ pages: [DocumentsListResult]) -> DocumentsListResult {
        var result = pages[0]
        result.items = pages.flatMap(\.items)
        result.nextCursor = nil
        result.meta = pages[pages.count - 1].meta
        return result
    }
}
