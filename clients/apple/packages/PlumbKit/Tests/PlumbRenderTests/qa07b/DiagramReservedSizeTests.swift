import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// A cache that holds one fixed picture for every key and remembers sizes, so the provider runs without WebKit.
final class FixedPictureCache: DiagramCache, @unchecked Sendable {
    private let lock = NSLock()
    private let pdf: Data
    private var sizes: [String: CGSize] = [:]

    init(pdf: Data) { self.pdf = pdf }

    func data(forKey _: String) async -> Data? { pdf }
    func store(_: Data, forKey _: String) async {}
    func size(forKey key: String) -> CGSize? { lock.withLock { sizes[key] } }
    func storeSize(_ size: CGSize, forKey key: String) async { lock.withLock { sizes[key] = size } }
}

/// ENG-04 and ENG-06: a diagram reserves its room before it is drawn, never shows an empty box twice, and does not make
/// the text jump when it finishes.
@Suite("Diagram reserved size", .serialized)
@MainActor
struct DiagramReservedSizeTests {
    let pictureSize = CGSize(width: 360, height: 120)

    final class Log {
        var measured: [CGSize] = []
    }

    func makeProvider(cache: FixedPictureCache, log: Log) -> MermaidAttachmentProvider {
        MermaidAttachmentProvider(
            renderer: MermaidRenderer(cache: cache),
            onZoom: { _ in },
            onMeasured: { _, size in log.measured.append(size) }
        )
    }

    func descriptor(_ text: String) -> AttachmentDescriptor {
        var tree = SyntheticTree()
        let block = tree.mermaid(text)
        return AttachmentDescriptor(kind: .mermaid, id: block.id, placement: .block, source: .block(block), sizeHint: CGSize(width: 840, height: 96))
    }

    func settle(_ well: MermaidWellView) async throws {
        let deadline = ContinuousClock.now + .seconds(10)
        while well.state == .rendering, ContinuousClock.now < deadline { try await Task.sleep(for: .milliseconds(20)) }
    }

    @Test func aRelaunchReservesTheRememberedSizeSoNothingJumps() async throws {
        let cache = FixedPictureCache(pdf: DiagramFixtures.vectorPDF(size: pictureSize))
        let diagram = descriptor("flowchart LR\n  A[Start] --> B[Done]")

        // First launch: nothing is known, so the placeholder is reserved, and the diagram's arrival is a change.
        let firstLog = Log()
        let first = makeProvider(cache: cache, log: firstLog)
        #expect(first.size(for: diagram, width: 700, context: .standard).height == MermaidExtension.placeholderHeight)
        let well = try #require(first.makeView(for: diagram, context: .standard) as? MermaidWellView)
        try await settle(well)
        #expect(firstLog.measured == [pictureSize])
        let drawn = first.size(for: diagram, width: 700, context: .standard)
        #expect(drawn == MermaidWellView.size(forDiagram: pictureSize, width: 700))

        // The size is kept beside the picture (in the background); wait for it.
        let deadline = ContinuousClock.now + .seconds(5)
        while cache.size(forKey: MermaidRenderer.sizeKey(source: "flowchart LR\n  A[Start] --> B[Done]", fontSize: 14)) == nil, ContinuousClock.now < deadline {
            try await Task.sleep(for: .milliseconds(20))
        }

        // Second launch (a new provider and renderer over the same cache): the room is right from the first layout.
        let secondLog = Log()
        let second = makeProvider(cache: cache, log: secondLog)
        #expect(second.size(for: diagram, width: 700, context: .standard) == drawn)
        let again = try #require(second.makeView(for: diagram, context: .standard) as? MermaidWellView)
        try await settle(again)
        #expect(secondLog.measured.isEmpty, "the size did not change, so no layout is asked for")
    }

    @Test func aDiagramDrawnBeforeIsInTheWellFromTheFirstFrame() async throws {
        let cache = FixedPictureCache(pdf: DiagramFixtures.vectorPDF(size: pictureSize))
        let provider = makeProvider(cache: cache, log: Log())
        let diagram = descriptor("flowchart LR\n  A --> B")
        let first = try #require(provider.makeView(for: diagram, context: .standard) as? MermaidWellView)
        try await settle(first)
        // Scrolled away and back: a new well, but never an empty one.
        let back = try #require(provider.makeView(for: diagram, context: .standard) as? MermaidWellView)
        guard case .rendered = back.state else {
            Issue.record("the second well started empty: \(back.state)")
            return
        }
    }

    @Test func theReaderTextSizeScalesTheDiagramTextAndThereforeTheKey() {
        #expect(MermaidTheme.fontSize(forReaderBaseSize: RenderContext.defaultBaseSize) == 14)
        #expect(MermaidTheme.fontSize(forReaderBaseSize: 21) > 14)
        #expect(MermaidTheme.fontSize(forReaderBaseSize: 13) < 14)
        let small = MermaidTheme(variant: .light, fontSize: 13)
        let large = MermaidTheme(variant: .light, fontSize: 19.5)
        #expect(small.variables["fontSize"] == "13px")
        #expect(large.variables["fontSize"] == "19.5px")
        #expect(MermaidRenderer.cacheKey(source: "a", theme: small) != MermaidRenderer.cacheKey(source: "a", theme: large))
        #expect(MermaidRenderer.sizeKey(source: "a", fontSize: 13) != MermaidRenderer.sizeKey(source: "a", fontSize: 19.5))
    }

    @Test func increaseContrastPicksTheHighContrastColours() {
        #expect(MermaidTheme.variant(dark: false, increaseContrast: false) == .light)
        #expect(MermaidTheme.variant(dark: true, increaseContrast: false) == .dark)
        #expect(MermaidTheme.variant(dark: false, increaseContrast: true) == .lightHighContrast)
        #expect(MermaidTheme.variant(dark: true, increaseContrast: true) == .darkHighContrast)
        #expect(MermaidTheme(variant: .lightHighContrast).cacheIdentity != MermaidTheme(variant: .light).cacheIdentity)
    }

    @Test func aSizeFileSurvivesInTheFileCache() async throws {
        let directory = DiagramFixtures.temporaryDirectory()
        let cache = FileDiagramCache(directory: directory)
        #expect(cache.size(forKey: "abc123") == nil)
        await cache.storeSize(CGSize(width: 321.5, height: 88), forKey: "abc123")
        let files = (try? FileManager.default.contentsOfDirectory(atPath: directory.path)) ?? []
        #expect(FileDiagramCache(directory: directory).size(forKey: "abc123") == CGSize(width: 321.5, height: 88), "files: \(files)")
        #expect(cache.size(forKey: "../escape") == nil)
    }
}
