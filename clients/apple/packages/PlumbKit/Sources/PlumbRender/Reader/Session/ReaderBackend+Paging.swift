import PlumbClient

/// A list op's pages are followed with `next_cursor` and never with offsets (S9); every page is bounded (S10), so
/// following them is a loop with a ceiling instead of one unbounded call.
public extension ReaderBackend {
    /// The most pages one paged read follows before it gives up (documents.overlays pages 2000 pins; a document
    /// with more than 200,000 pins is not a document).
    static var maxFollowedPages: Int { 100 }

    /// Every overlay of one content version. A page of another content version (the file changed between pages)
    /// throws `stale_snapshot`, so the caller starts over.
    func allOverlays(scope: Scope, docUID: String) async throws -> DocumentOverlays {
        var first: DocumentOverlays?
        var overlays: [ReaderOverlay] = []
        var cursor: String?
        for _ in 0 ..< Self.maxFollowedPages {
            let page = try await documentsOverlays(DocumentsOverlaysParams(scope: scope, docUID: docUID, cursor: cursor))
            if let first, first.contentOid != page.contentOid {
                throw ReaderError(kind: .staleSnapshot, messageKey: "error.stale_snapshot")
            }
            first = first ?? page
            overlays += page.overlays
            guard let next = page.nextCursor else {
                var all = first ?? page
                all.overlays = overlays
                all.nextCursor = nil
                return all
            }
            cursor = next
        }
        throw ReaderError(kind: .protocolViolation)
    }
}
