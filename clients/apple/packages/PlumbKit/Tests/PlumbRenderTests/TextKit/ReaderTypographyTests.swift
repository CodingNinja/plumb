import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// BUILD_PROMPT §6 M6 acceptance: the reader measure is at most 560pt at 15pt, the body is SF Pro 15/24, on bg.reader
/// (APP_DESIGN §5.3.2), plus the column geometry around it.
@MainActor
@Suite("Reader typography")
struct ReaderTypographyTests {
    // MARK: Column geometry

    @Test(arguments: [CGFloat(320), 600, 744, 960, 1440, 2560, 5000])
    func measureNeverExceeds560AtBase15(_ width: CGFloat) {
        let layout = ReaderColumnLayout(width: width)
        #expect(layout.measure <= 560)
        #expect(layout.wideMeasure <= 840)
        #expect(layout.wideMeasure >= layout.measure)
        if width >= 560 + 2 * (32 + 28) {
            #expect(layout.measure == 560)
        }
        // The gutter sits left of the column and the side padding left of the gutter; the column is centred.
        #expect(layout.gutterMinX >= layout.sidePadding || layout.measure == 0)
        #expect(abs(layout.columnMinX - (width - layout.columnMaxX)) <= 1)
        #expect(layout.wideMinX >= layout.sidePadding - 1 || layout.wideMeasure == layout.measure)
        #expect(abs((layout.wideMinX + layout.wideMeasure / 2) - layout.columnMidX) <= 1, "wide blocks are centred on the column")
    }

    @Test func geometryAt1440() {
        let layout = ReaderColumnLayout(width: 1440)
        #expect(layout.measure == 560)
        #expect(layout.wideMeasure == 840)
        #expect(layout.gutterWidth == 28)
        #expect(layout.columnMinX == 440)
        #expect(layout.gutterMinX == 412)
        #expect(layout.wideMinX == 300)
    }

    @Test func narrowWindowsShrinkTheColumnInsideThePadding() {
        let layout = ReaderColumnLayout(width: 600)
        #expect(layout.measure == CGFloat(480))
        #expect(layout.wideMeasure == CGFloat(536))
        let phone = ReaderColumnLayout(width: 390, idiom: .phone)
        #expect(phone.sidePadding == 20)
        #expect(phone.measure == CGFloat(294))
    }

    @Test(arguments: [CGFloat(13), 15, 18, 21])
    func measureScalesWithTheBaseSize(_ base: CGFloat) {
        let layout = ReaderColumnLayout(width: 4000, context: RenderContext(baseSize: base))
        #expect(abs(layout.measure - (560 * base / 15).rounded(.down)) < 0.01)
        #expect(abs(layout.wideMeasure - (840 * base / 15).rounded(.down)) < 0.01)
    }

    // MARK: The installed view

    @Test func textColumnIsTheMeasureAndCentred() async throws {
        let harness = TextKitHarness(size: CGSize(width: 1440, height: 900))
        defer { harness.close() }
        try await harness.install(Self.coreDocument())
        let textView = harness.reader.nsTextView
        let containerWidth = try #require(textView.textContainer?.size.width)
        #expect(containerWidth <= 560)
        #expect(containerWidth == 560)
        #expect(textView.textContainer?.lineFragmentPadding == 0)
        #expect(textView.textContainerOrigin.x == harness.reader.columnLayout.columnMinX)
        // A body line never reaches past the column.
        let body = try #require(harness.fragment(at: "Body with"))
        for line in body.textLineFragments {
            #expect(body.layoutFragmentFrame.minX + line.typographicBounds.maxX <= 560 + 0.5)
        }
    }

    @Test func bodyIsSFPro15On24() async throws {
        let harness = TextKitHarness(size: CGSize(width: 1440, height: 900))
        defer { harness.close() }
        try await harness.install(Self.coreDocument())
        let location = harness.range(of: "Body with").location
        let font = try #require(harness.storage.attribute(.font, at: location, effectiveRange: nil) as? NSFont)
        #expect(font.pointSize == 15)
        #expect(font.familyName == NSFont.systemFont(ofSize: 15).familyName, "SF Pro is the system font")
        #expect(font.fontDescriptor.symbolicTraits.contains(.bold) == false)
        let paragraph = try #require(harness.storage.attribute(.paragraphStyle, at: location, effectiveRange: nil) as? NSParagraphStyle)
        #expect(paragraph.minimumLineHeight == 24 && paragraph.maximumLineHeight == 24)
        // Laid out: every body line is 24pt.
        let fragment = try #require(harness.fragment(at: "Body with"))
        #expect(fragment.textLineFragments.count > 1)
        for line in fragment.textLineFragments {
            #expect(abs(line.typographicBounds.height - 24) < 0.01)
        }
    }

    @Test(arguments: [NSAppearance.Name.aqua, .darkAqua])
    func backgroundIsBgReader(_ name: NSAppearance.Name) async throws {
        let appearance = try #require(NSAppearance(named: name))
        let row = try #require(ReaderColors.row("bg.reader"))
        let expected = ReaderColors.rgb(hex: name == .darkAqua ? row.dark : row.light)
        let size = CGSize(width: 960, height: 600)
        let harness = TextKitHarness(size: size, appearance: appearance)
        defer { harness.close() }
        try await harness.install(Self.coreDocument())
        #expect(harness.reader.backgroundColor == NSColor.ds.bgReader)
        #expect(ReaderColors.resolved(harness.reader.nsTextView.backgroundColor, in: appearance) == expected)
        // Drawn: the side padding left of the gutter, and the space below the text, show bg.reader. The reference is a
        // swatch of the token drawn the same way (bitmap caching converts dark colours, so hexes are not compared).
        let bitmap = try #require(harness.bitmap())
        let swatch = try #require(ColorSwatch.drawn(NSColor.ds.bgReader, appearance: appearance))
        for point in [CGPoint(x: 10, y: 300), CGPoint(x: 950, y: 10)] {
            let drawn = ReaderColors.pixel(bitmap, at: point, viewSize: size)
            #expect(ReaderColors.close(drawn, swatch), "drawn \(drawn) at \(point), bg.reader swatch \(swatch)")
        }
    }

    @Test func archivalDocumentsDrawOnBgReaderArchival() async throws {
        let appearance = try #require(NSAppearance(named: .aqua))
        let row = try #require(ReaderColors.row("bg.readerArchival"))
        let harness = TextKitHarness(size: CGSize(width: 960, height: 600), appearance: appearance)
        defer { harness.close() }
        try await harness.install(Self.coreDocument(RenderContext(archival: true)), context: RenderContext(archival: true))
        #expect(harness.reader.backgroundColor == NSColor.ds.bgReaderArchival)
        #expect(ReaderColors.resolved(harness.reader.nsTextView.backgroundColor, in: appearance) == ReaderColors.rgb(hex: row.light))
    }

    @Test func largerTextWidensTheColumn() async throws {
        let harness = TextKitHarness(size: CGSize(width: 1440, height: 900))
        defer { harness.close() }
        try await harness.install(Self.coreDocument(RenderContext(baseSize: 21)), context: RenderContext(baseSize: 21))
        #expect(harness.reader.nsTextView.textContainer?.size.width == 784)
    }

    static func coreDocument(_ context: RenderContext = .standard) async throws -> RenderDocument {
        try await CoreBlocksDocument.make(context: context).document
    }
}

/// The core-blocks page (m6b-04's synthetic page) built by RenderService with the core extensions.
enum CoreBlocksDocument {
    struct Made {
        var built: CoreBlocksPage.Built
        var document: RenderDocument
    }

    static func make(context: RenderContext = .standard) async throws -> Made {
        let built = CoreBlocksPage.make()
        let document = try await RenderService().build(firstPage: built.page, context: context, extensions: .core)
        return Made(built: built, document: document)
    }
}

/// A view filled with one colour, drawn through the same bitmap path as the reader.
@MainActor
final class ColorSwatch: NSView {
    let color: NSColor

    init(color: NSColor) {
        self.color = color
        super.init(frame: CGRect(x: 0, y: 0, width: 20, height: 20))
    }

    required init?(coder _: NSCoder) {
        nil
    }

    override func draw(_: NSRect) {
        color.setFill()
        bounds.fill()
    }

    static func drawn(_ color: NSColor, appearance: NSAppearance) -> (Int, Int, Int)? {
        let swatch = ColorSwatch(color: color)
        let window = NSWindow(contentRect: CGRect(x: -10000, y: -10000, width: 20, height: 20), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.colorSpace = .sRGB
        window.appearance = appearance
        swatch.appearance = appearance
        window.contentView = swatch
        defer { window.close() }
        guard let rep = swatch.bitmapImageRepForCachingDisplay(in: swatch.bounds) else {
            return nil
        }
        swatch.cacheDisplay(in: swatch.bounds, to: rep)
        return ReaderColors.pixel(rep, at: CGPoint(x: 10, y: 10), viewSize: swatch.bounds.size)
    }
}
