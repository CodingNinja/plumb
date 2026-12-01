import CoreGraphics
import Foundation
import PlumbDesign

/// A rendered diagram: a one-page vector PDF whose page box is the SVG's box, in points.
public struct MermaidDiagram: Sendable, Equatable {
    public var pdf: Data
    public var size: CGSize
    public var cacheKey: String
    public var fromCache: Bool
}

/// Why a diagram has no picture. `message` is what the failure caption shows after "Diagram couldn't render:".
public enum MermaidError: Error, Sendable, Equatable, CustomStringConvertible {
    /// Mermaid rejected the source (a parse error); the message is its first line.
    case invalidDiagram(String)
    /// The page, script or PDF step failed.
    case renderer(String)

    public var message: String {
        switch self {
        case let .invalidDiagram(message), let .renderer(message): message
        }
    }

    public var description: String { message }

    /// True when drawing again could work: the renderer failed, not the diagram's own text.
    public var canRetry: Bool {
        if case .renderer = self { true } else { false }
    }
}

/// Mermaid source to vector PDF (APP_DESIGN §10.3), on the shared offscreen web view: the bundled, pinned
/// `mermaid.min.js` renders the SVG with the design-system theme, its box is measured, and `createPDF` crops to that
/// box. Results are cached by `sha256(source + theme + version)`.
@MainActor
public final class MermaidRenderer {
    /// The bundled Mermaid release (Resources/Mermaid/LICENSE records its sha256 and licence).
    public static let mermaidVersion = "12.3.0"
    /// Bumped when the glue script or the box and PDF logic changes what a diagram looks like, so old cache entries
    /// stop matching.
    static let pipelineRevision = 1
    public static let rendererVersion = "mermaid-\(mermaidVersion)/pipeline-\(pipelineRevision)"

    public static let shared = MermaidRenderer()

    private let web: OffscreenWebRenderer
    private let cache: any DiagramCache
    private var inFlight: [String: Task<MermaidDiagram, Error>] = [:]
    private var knownSizes: [String: CGSize] = [:]

    public init(web: OffscreenWebRenderer = .shared, cache: any DiagramCache = FileDiagramCache.standard()) {
        self.web = web
        self.cache = cache
    }

    public static func cacheKey(source: String, theme: MermaidTheme) -> String {
        DiagramCacheKey.make(source: source, theme: theme.cacheIdentity, rendererVersion: rendererVersion)
    }

    /// What decides a diagram's size: its source, the text size and the renderer. Not the colours, so light and dark
    /// share one reserved size.
    public static func sizeKey(source: String, fontSize: CGFloat) -> String {
        DiagramCacheKey.make(source: source, theme: "size;font=\(fontSize)", rendererVersion: rendererVersion)
    }

    /// The size a diagram had when it was last drawn, from memory or from the cache directory (a few bytes), so layout
    /// can reserve the room before the picture exists (ENG-06). Nil the first time a diagram is ever drawn.
    public func knownSize(sizeKey: String) -> CGSize? {
        if let size = knownSizes[sizeKey] { return size }
        guard let size = cache.size(forKey: sizeKey) else { return nil }
        knownSizes[sizeKey] = size
        return size
    }

    /// Notes the measured size of a diagram so the next launch can reserve it.
    public func rememberSize(_ size: CGSize, sizeKey: String) {
        guard knownSizes[sizeKey] != size else { return }
        knownSizes[sizeKey] = size
        let cache = cache
        Task.detached { await cache.storeSize(size, forKey: sizeKey) }
    }

    /// The diagram for `source` in `theme`: from the cache when it is there, else rendered and stored. Callers asking
    /// for the same diagram at the same time share one render.
    public func render(source: String, theme: MermaidTheme) async throws -> MermaidDiagram {
        let key = Self.cacheKey(source: source, theme: theme)
        // Reading the file and parsing its PDF happen off the main actor.
        if let size = await Self.cachedSize(key: key, cache: cache) {
            return MermaidDiagram(pdf: size.pdf, size: size.size, cacheKey: key, fromCache: true)
        }
        if let running = inFlight[key] {
            return try await running.value
        }
        let task = Task { @MainActor in try await self.renderUncached(source: source, theme: theme, key: key) }
        inFlight[key] = task
        defer { inFlight[key] = nil }
        return try await task.value
    }

    private func renderUncached(source: String, theme: MermaidTheme, key: String) async throws -> MermaidDiagram {
        let css = DSCSS.variables(for: theme.variant)
        let config = theme.configJSON
        let pdf: Data
        do {
            pdf = try await web.withDocument(Self.document) { page in
                let reply = try await page.evaluate(
                    "return await window.plumbMermaid.render(source, css, config);",
                    arguments: ["source": source, "css": css, "config": config]
                )
                let size = try Self.decode(reply)
                page.resize(to: size)
                // One timer tick after the resize, so the page has laid out at the new size before it is printed.
                _ = try await page.evaluate("await new Promise(done => setTimeout(done, 50)); return 'laid out';")
                return try await page.pdf(rect: CGRect(origin: .zero, size: size))
            }
        } catch let error as MermaidError {
            throw error
        } catch {
            throw MermaidError.renderer(String(describing: error))
        }
        let facts = await Task.detached { (Self.pageSize(of: pdf), Self.pageCount(of: pdf)) }.value
        guard let size = facts.0, facts.1 == 1 else {
            throw MermaidError.renderer("the PDF has no single page")
        }
        await cache.store(pdf, forKey: key)
        return MermaidDiagram(pdf: pdf, size: size, cacheKey: key, fromCache: false)
    }

    /// The SVG box from the glue script's reply; throws the diagram's own error for a failure reply.
    private static func decode(_ reply: String?) throws -> CGSize {
        guard let reply, let object = try? JSONSerialization.jsonObject(with: Data(reply.utf8)) as? [String: Any] else {
            throw MermaidError.renderer("the page's reply could not be read")
        }
        guard object["ok"] as? Bool == true else {
            throw MermaidError.invalidDiagram(object["message"] as? String ?? "unknown error")
        }
        guard let width = object["width"] as? Double, let height = object["height"] as? Double, width > 0, height > 0 else {
            throw MermaidError.renderer("the diagram has no size")
        }
        return CGSize(width: width, height: height)
    }

    // MARK: PDF facts

    /// A cached diagram and its page size; nil on a miss or an unreadable file. Runs off the main actor.
    private nonisolated static func cachedSize(key: String, cache: any DiagramCache) async -> (pdf: Data, size: CGSize)? {
        await Task.detached {
            guard let data = await cache.data(forKey: key), let size = pageSize(of: data) else { return nil }
            return (data, size)
        }.value
    }

    nonisolated static func pageSize(of pdf: Data) -> CGSize? {
        guard let provider = CGDataProvider(data: pdf as CFData), let document = CGPDFDocument(provider), let page = document.page(at: 1) else { return nil }
        return page.getBoxRect(.mediaBox).size
    }

    nonisolated static func pageCount(of pdf: Data) -> Int {
        guard let provider = CGDataProvider(data: pdf as CFData), let document = CGPDFDocument(provider) else { return 0 }
        return document.numberOfPages
    }

    // MARK: The page

    /// Everything the page loads comes from the bundle: the pinned Mermaid and Plumb's glue.
    static let document = OffscreenDocument(key: rendererVersion, html: pageHTML) {
        [try bundledText("mermaid.min", "js"), try bundledText("plumb-mermaid", "js")]
    }

    private static let pageHTML = """
    <!doctype html>
    <html><head><meta charset="utf-8">
    <style id="plumb-vars"></style>
    <style>
    html, body { margin: 0; padding: 0; background: transparent; }
    #plumb-out { position: absolute; left: 0; top: 0; }
    </style></head>
    <body><div id="plumb-out"></div></body></html>
    """

    nonisolated static func bundledText(_ name: String, _ fileExtension: String) throws -> String {
        let url = Bundle.module.url(forResource: name, withExtension: fileExtension, subdirectory: "Mermaid")
            ?? Bundle.module.url(forResource: name, withExtension: fileExtension)
        guard let url else { throw OffscreenWebError.resourceMissing("\(name).\(fileExtension)") }
        do {
            return try String(contentsOf: url, encoding: .utf8)
        } catch {
            throw OffscreenWebError.resourceMissing("\(name).\(fileExtension) (\(error.localizedDescription))")
        }
    }
}
