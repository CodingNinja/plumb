import Foundation
import PlumbClient
import PlumbDesign

/// An LRU of built documents (APP_DESIGN §8.5: RenderService keeps 24). Keyed by what was rendered (the render id:
/// document, content, renderer version and snapshot from `_meta`) and the RenderContext it was built for.
public struct RenderDocumentCache: Sendable {
    public struct Key: Sendable, Hashable {
        public var id: RenderDocument.ID
        public var context: RenderContext

        public init(id: RenderDocument.ID, context: RenderContext) {
            self.id = id
            self.context = context
        }
    }

    public let capacity: Int
    private var entries: [Key: RenderDocument] = [:]
    /// Least recently used first.
    public private(set) var order: [Key] = []

    public init(capacity: Int) {
        self.capacity = max(1, capacity)
    }

    public var count: Int { order.count }

    /// The document for `key`, which becomes the most recently used.
    public mutating func document(for key: Key) -> RenderDocument? {
        guard let document = entries[key] else { return nil }
        touch(key)
        return document
    }

    /// Stores `document` as the most recently used, evicting the least recently used past the capacity.
    public mutating func insert(_ document: RenderDocument, for key: Key) {
        if entries.updateValue(document, forKey: key) == nil {
            order.append(key)
        } else {
            touch(key)
        }
        while order.count > capacity {
            entries[order.removeFirst()] = nil
        }
    }

    public func contains(_ key: Key) -> Bool {
        entries[key] != nil
    }

    private mutating func touch(_ key: Key) {
        if let index = order.firstIndex(of: key) {
            order.remove(at: index)
        }
        order.append(key)
    }
}

/// Builds RenderDocuments from documents.render pages off the main actor (APP_DESIGN §8.5, §10.3; AM1 §7): the
/// first page builds the document and later pages append below it, so first paint never waits for the rest. The
/// main actor only installs the result. Swift never parses markdown: every block, run, link state and source span
/// comes from the render tree.
public actor RenderService: RenderBuilding {
    public static let defaultCapacity = 24

    private var cache: RenderDocumentCache
    /// Style sheets per context (fonts are made once per variant); bounded like the cache.
    private var sheets: [RenderContext: RenderStyleSheet] = [:]

    /// Which extensions built the cached documents. The cache key holds no extension set, so a different set empties
    /// the cache (and the style sheets) instead of serving documents built with the old one.
    private var extensionIdentity: String?

    public init(capacity: Int = RenderService.defaultCapacity) {
        cache = RenderDocumentCache(capacity: capacity)
    }

    public func build(firstPage page: RenderPage, context: RenderContext, extensions: RenderExtensions) throws -> RenderDocument {
        adopt(extensions)
        let key = RenderDocumentCache.Key(id: RenderDocument.ID(page: page), context: context)
        if let cached = cache.document(for: key) {
            return cached
        }
        let builder = RenderTreeBuilder(sheet: sheet(for: context), extensions: extensions, anchors: AnchorTable(page.anchors))
        let document = try RenderDocument(firstPage: page, blocks: builder.blocks(for: page))
        cache.insert(document, for: key)
        return document
    }

    public func append(_ page: RenderPage, to document: RenderDocument, context: RenderContext, extensions: RenderExtensions) throws -> RenderDocument {
        adopt(extensions)
        let key = RenderDocumentCache.Key(id: document.id, context: context)
        if let cached = cache.document(for: key), cached.blocks.count > document.blocks.count,
           let first = page.blocks.first, cached.block(id: first.id) != nil {
            // Already appended (the same document was built and paged before): the cached one has this page.
            return cached
        }
        let builder = RenderTreeBuilder(sheet: sheet(for: context), extensions: extensions, anchors: document.anchors)
        var appended = document
        try appended.append(page: page, blocks: builder.blocks(for: page))
        cache.insert(appended, for: key)
        return appended
    }

    /// The cached document, if any (it becomes the most recently used).
    public func cachedDocument(id: RenderDocument.ID, context: RenderContext) -> RenderDocument? {
        cache.document(for: RenderDocumentCache.Key(id: id, context: context))
    }

    /// Cache keys, least recently used first.
    public var cachedKeys: [RenderDocumentCache.Key] { cache.order }

    /// Empties the cache and the style sheets when the extension set differs from the one the cache was built with.
    private func adopt(_ extensions: RenderExtensions) {
        let identity = Self.identity(of: extensions)
        guard identity != extensionIdentity else { return }
        if extensionIdentity != nil {
            cache = RenderDocumentCache(capacity: cache.capacity)
            sheets.removeAll()
        }
        extensionIdentity = identity
    }

    /// The claimed block kinds with their builder types, the provider kinds, and the decoration types.
    private static func identity(of extensions: RenderExtensions) -> String {
        let builders = extensions.builders.map { "\($0.key.rawValue)=\(type(of: $0.value))" }.sorted()
        let providers = extensions.attachmentProviders.map { "\($0.key.rawValue)=\(type(of: $0.value))" }.sorted()
        let decorations = extensions.decorations.map { "\(type(of: $0))" }
        return [builders.joined(separator: ","), providers.joined(separator: ","), decorations.joined(separator: ",")].joined(separator: "|")
    }

    private func sheet(for context: RenderContext) -> RenderStyleSheet {
        if let sheet = sheets[context] {
            return sheet
        }
        if sheets.count >= RenderService.defaultCapacity {
            sheets.removeAll()
        }
        let sheet = RenderStyleSheet(context: context)
        sheets[context] = sheet
        return sheet
    }
}

public extension RenderDocument {
    /// One `.reference(.broken)` overlay per broken living reference (missing file, anchor, symbol or command,
    /// renamed, case mismatch, ambiguous): the reader draws its gutter FindingDot from these (APP_DESIGN §4.5.9).
    /// Built from the runs' link targets, so it needs no daemon round trip; ids are stable for the same document.
    var livingReferenceOverlays: [RenderOverlay] {
        var overlays: [RenderOverlay] = []
        for block in blocks {
            var current: (target: LinkTarget, range: Range<Int>)?
            func flush() {
                guard let found = current else { return }
                overlays.append(RenderOverlay(
                    id: "reference.\(block.id).\(found.range.lowerBound)",
                    state: .reference(.broken),
                    sourceRange: found.range,
                    blockID: block.id,
                    basis: .observed
                ))
                current = nil
            }
            for run in block.text.runs {
                guard let target = run[AttributeScopes.PlumbAttributes.LinkTargetAttribute.self], target.livingReference == .broken,
                      let source = run[AttributeScopes.PlumbAttributes.SourceRangeAttribute.self]
                else {
                    flush()
                    continue
                }
                let range = Int(source.startOffset) ..< Int(source.endOffset)
                if let found = current, found.target == target {
                    current = (target, min(found.range.lowerBound, range.lowerBound) ..< max(found.range.upperBound, range.upperBound))
                } else {
                    flush()
                    current = (target, range)
                }
            }
            flush()
        }
        return overlays
    }
}
