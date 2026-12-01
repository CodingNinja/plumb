import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

extension SyntheticTree {
    /// An inline `$tex$` span over the synthetic source.
    mutating func inlineMath(_ tex: String) -> RenderInline {
        let start = here
        markup("$\(tex)$")
        return RenderInline(range: span(from: start), data: .math(RenderMath(tex: tex)))
    }

    /// A `$$` display block over the synthetic source.
    mutating func mathBlock(_ tex: String) -> RenderBlock {
        let start = here
        markup("$$\n\(tex)\n$$")
        let range = span(from: start)
        markup("\n\n")
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .math(RenderMath(tex: tex)))
    }
}

enum MathFixtures {
    /// The demo world's display equation (fixtures-demo READER_ELEMENTS.md).
    static let pid = #"u(t) = K_p e(t) + K_i \int_0^t e(\tau)\, d\tau + K_d \frac{de(t)}{dt}"#
    static let slew = #"\text{slew} = \frac{\Delta \theta}{\Delta t} \le 3\ \text{deg/s}"#
    static let matrix = #"A = \begin{pmatrix} a & b \\ c & d \end{pmatrix}"#
    static let sum = #"\sum_{i=1}^{n} x_i^2 = \frac{n(n+1)(2n+1)}{6}"#
    static let broken = #"\frac{1}{"#

    /// The formulas of the V12 check: fractions, sub/superscripts, matrices, sums, an integral and text.
    static let v12: [String] = [pid, slew, matrix, sum, #"e^{i\pi} + 1 = 0"#, #"\sqrt{a^2 + b^2}"#, #"x_{n+1} = x_n - \frac{f(x_n)}{f'(x_n)}"#]

    static var extensions: RenderExtensions {
        var extensions = RenderExtensions.core
        extensions.install(MathExtension())
        extensions.install(MathAttachmentProvider())
        return extensions
    }

    /// The page of the snapshots: inline math in a sentence, two display equations, a matrix and a broken formula.
    static func page() -> RenderPage {
        var tree = SyntheticTree()
        let first = tree.paragraph { tree in
            [tree.text("Inline math such as "), tree.inlineMath("f = 1 / T"), tree.text(" sits in a sentence, and "), tree.inlineMath(#"\sum_{i=1}^{n} x_i^2"#), tree.text(" shares its baseline.")]
        }
        let equation = tree.mathBlock(pid)
        let between = tree.quoteParagraph("A matrix follows, then a formula that does not parse.")
        let matrixBlock = tree.mathBlock(matrix)
        let broken = tree.mathBlock(Self.broken)
        let last = tree.paragraph { tree in [tree.text("After the formulas: "), tree.inlineMath(#"\frac{"#), tree.text(" is broken inline.")] }
        return tree.page([first, equation, between, matrixBlock, broken, last])
    }
}

/// Math through SwiftMath (V12, APP_DESIGN §10.3, §5.3.2): the extension, the inline baseline, the provider's sizes, the honest failure.
@Suite("Math", .serialized)
@MainActor
struct MathTests {
    // MARK: V12

    @Test func theV12FormulasTypesetWithAnAscentAndAWidth() {
        for tex in MathFixtures.v12 {
            for inline in [true, false] {
                let result = MathTypesetter.measure(tex: tex, size: 15.75, inline: inline)
                guard case let .set(width, ascent, descent) = result else {
                    Issue.record("\(tex) did not typeset: \(result)")
                    continue
                }
                #expect(width > 10, "\(tex)")
                #expect(ascent > 4, "\(tex)")
                #expect(descent >= 0, "\(tex)")
            }
        }
    }

    @Test func displayStyleIsTallerThanTextStyleForAFraction() {
        let text = MathTypesetter.measure(tex: #"\frac{a}{b}"#, size: 16, inline: true)
        let display = MathTypesetter.measure(tex: #"\frac{a}{b}"#, size: 16, inline: false)
        #expect(display.height > text.height)
    }

    @Test func latinModernMathIsTheFontAndItsLicencesShip() throws {
        let font = try #require(MathTypesetter.font(size: 15.75))
        #expect(font.fontSize == 15.75)
        // SwiftMath's resource bundle carries the font; PlumbRender's own bundle carries the licence text.
        let products = Bundle.module.bundleURL.deletingLastPathComponent()
        let swiftMath = try #require(Bundle(url: products.appendingPathComponent("SwiftMath_SwiftMath.bundle")))
        let fonts = try #require(swiftMath.url(forResource: "mathFonts", withExtension: "bundle"))
        #expect(FileManager.default.fileExists(atPath: fonts.appendingPathComponent("latinmodern-math.otf").path))
        #expect(FileManager.default.fileExists(atPath: fonts.appendingPathComponent("GUST-FONT-LICENSE.txt").path))
        #expect(Bundle.module.url(forResource: "LICENSE-LatinModernMath-GUST", withExtension: "txt") != nil)
        #expect(Bundle.module.url(forResource: "LATIN-MODERN-MATH", withExtension: "txt") != nil)
    }

    @Test func aParseFailureCarriesSwiftMathsMessage() {
        guard case let .failed(message) = MathTypesetter.measure(tex: MathFixtures.broken, size: 15, inline: false) else {
            Issue.record("a dangling brace must not typeset")
            return
        }
        #expect(!message.isEmpty)
    }

    // MARK: The block extension

    @Test func theExtensionBuildsOneCentredAttachmentLine() async throws {
        var tree = SyntheticTree()
        let before = tree.quoteParagraph("Before.")
        let equation = tree.mathBlock(MathFixtures.pid)
        let page = tree.page([before, equation])

        let document = try await RenderService().build(firstPage: page, context: .standard, extensions: MathFixtures.extensions)
        let block = try #require(document.block(id: equation.id))
        #expect(block.kind == .math)
        #expect(String(block.text.characters) == "\u{FFFC}\n")
        let attachment = try #require(block.attachment)
        #expect(attachment.kind == .math)
        #expect(attachment.placement == .block)
        #expect(attachment.mathSource?.tex == MathFixtures.pid)
        #expect(attachment.mathSource?.isInline == false)
        #expect(attachment.sourceRange == equation.range)
        let run = try #require(block.text.runs.first)
        #expect(run.plumb.attachment == attachment)
        #expect(run.plumb.blockKind == .math)
        #expect(run.plumb.sourceRange == equation.range)
        let bridged = try NSAttributedString(block.text, including: \.plumb)
        let paragraph = try #require(bridged.attribute(.paragraphStyle, at: 0, effectiveRange: nil) as? NSParagraphStyle)
        #expect(paragraph.alignment == .center)
        #expect(paragraph.maximumLineHeight == 0)
    }

    @Test func theExtensionRefusesOtherKinds() {
        var tree = SyntheticTree()
        let paragraph = tree.quoteParagraph("Text.")
        #expect(throws: MathExtension.BuildError.notMath(kind: "paragraph")) {
            try MathExtension().build(paragraph, context: .standard, inlines: RenderInlineBuilder())
        }
    }

    // MARK: Inline

    @Test func inlineMathIsAnAttachmentOnlyWhenAProviderIsInstalled() async throws {
        var tree = SyntheticTree()
        let paragraph = tree.paragraph { tree in [tree.text("See "), tree.inlineMath("x^2"), tree.text(" here.")] }
        let page = tree.page([paragraph])

        let without = try await RenderService().build(firstPage: page, context: .standard, extensions: .core)
        #expect(String(without.blocks[0].text.characters) == "See x^2 here.\n")

        let with = try await RenderService().build(firstPage: page, context: .standard, extensions: MathFixtures.extensions)
        let block = with.blocks[0]
        #expect(String(block.text.characters) == "See \u{FFFC} here.\n")
        let attachments = block.text.runs.compactMap(\.plumb.attachment)
        #expect(attachments.count == 1)
        let attachment = try #require(attachments.first)
        #expect(attachment.kind == .math)
        #expect(attachment.placement == .inline)
        #expect(attachment.mathSource?.tex == "x^2")
        #expect(attachment.mathSource?.isInline == true)
        #expect(attachment.id.hasPrefix(block.id))
        // The source map still maps the formula's span.
        #expect(with.renderedRange(for: attachment.sourceRange) != nil)
    }

    @Test func theAttachmentBoundsCarryTheDescentSoTheFormulaSitsOnTheBaseline() throws {
        let provider = MathAttachmentProvider()
        var tree = SyntheticTree()
        let inline = tree.inlineMath(#"\sum_{i=1}^{n} x_i^2"#)
        let descriptor = AttachmentDescriptor(kind: .math, id: "b@0", placement: .inline, source: .inline(inline))
        let size = provider.size(for: descriptor, width: 560, context: .standard)
        let descent = provider.baselineDescent(for: descriptor, context: .standard)
        #expect(descent > 0)
        #expect(size.height > descent)

        let attachment = ReaderTextAttachment(descriptor: descriptor, provider: provider, renderContext: .standard)
        let font = NSFont.systemFont(ofSize: 15)
        let bounds = attachment.bounds(attributes: [.font: font], textContainer: nil, proposedLineFragment: CGRect(x: 0, y: 0, width: 560, height: 25))
        #expect(bounds.minY == -descent)
        #expect(bounds.size == size)
    }

    @Test func aProviderWithoutABaselineStaysCentredOnTheCapHeight() {
        var tree = SyntheticTree()
        let provider = TaskMarkerAttachmentProvider(done: false)
        let descriptor = AttachmentDescriptor(kind: .taskOpen, id: "t", placement: .inline, source: .inline(tree.text("x")))
        let attachment = ReaderTextAttachment(descriptor: descriptor, provider: provider, renderContext: .standard)
        let font = NSFont.systemFont(ofSize: 15)
        let size = provider.size(for: descriptor, width: 560, context: .standard)
        let bounds = attachment.bounds(attributes: [.font: font], textContainer: nil, proposedLineFragment: CGRect(x: 0, y: 0, width: 560, height: 25))
        #expect(bounds.minY == ((font.capHeight - size.height) / 2).rounded())
    }

    // MARK: Sizes

    @Test func mathIs105TimesBodyAndBlocksTakeTheMeasure() throws {
        let sheet = RenderStyleSheet(context: .standard)
        #expect(abs(sheet.spec(.math).size - sheet.spec(.body).size * 1.05) < 0.001)

        var tree = SyntheticTree()
        let block = tree.mathBlock(MathFixtures.pid)
        let descriptor = AttachmentDescriptor(kind: .math, id: block.id, placement: .block, source: .block(block))
        let size = MathAttachmentProvider().size(for: descriptor, width: 840, context: .standard)
        #expect(size.width == 840)
        let natural = MathTypesetter.measure(tex: MathFixtures.pid, size: sheet.spec(.math).size, inline: false)
        #expect(size.height == natural.height + 2 * MathAttachmentProvider.blockPadding)
    }

    @Test func aFormulaWiderThanTheMeasureIsScaledDownToFit() {
        var tree = SyntheticTree()
        let block = tree.mathBlock(MathFixtures.pid)
        let descriptor = AttachmentDescriptor(kind: .math, id: block.id, placement: .block, source: .block(block))
        let wide = MathLayout(attachment: descriptor, width: 840, context: .standard)
        let narrow = MathLayout(attachment: descriptor, width: 200, context: .standard)
        #expect(wide?.fontSize == RenderStyleSheet(context: .standard).spec(.math).size)
        #expect((narrow?.fontSize ?? 0) < (wide?.fontSize ?? 0))
        #expect((narrow?.fontSize ?? 0) >= (wide?.fontSize ?? 0) * MathAttachmentProvider.minimumFit)
    }

    // MARK: The view

    @Test func aFormulaViewShowsTheFormulaAndAFailureShowsTheSourceWithACaption() throws {
        var tree = SyntheticTree()
        let good = tree.mathBlock(MathFixtures.pid)
        let bad = tree.mathBlock(MathFixtures.broken)
        let provider = MathAttachmentProvider()

        let goodView = provider.makeView(for: AttachmentDescriptor(kind: .math, id: good.id, placement: .block, source: .block(good), sizeHint: CGSize(width: 840, height: 40)), context: .standard)
        #expect(goodView.accessibilityLabel()?.hasPrefix("Equation: ") == true)
        #expect(goodView.accessibilityLabel()?.contains("\\") == false)
        #expect(goodView.subviews.count == 1)

        let badDescriptor = AttachmentDescriptor(kind: .math, id: bad.id, placement: .block, source: .block(bad), sizeHint: CGSize(width: 840, height: 40))
        let badView = provider.makeView(for: badDescriptor, context: .standard)
        #expect(badView.subviews.isEmpty)
        #expect(badView.accessibilityLabel() == MathFailure.caption)
        #expect(MathFailure.caption.hasPrefix("This formula has a mistake"))
        #expect(provider.size(for: badDescriptor, width: 840, context: .standard).height > 2 * MathFailure.padding)
    }

    // MARK: Snapshots (four modes each)

    @Test func theReaderShowsInlineAndBlockMathInFourModes() async throws {
        let document = try await RenderService().build(firstPage: MathFixtures.page(), context: .standard, extensions: MathFixtures.extensions)
        let size = CGSize(width: 760, height: 560)
        assertDSSnapshot(of: { mode in
            let reader = ReaderTextView(frame: CGRect(origin: .zero, size: size), extensions: MathFixtures.extensions)
            let overrides = mode.overrides
            reader.dsAppearance = DSAppearance(
                reduceMotion: overrides.reduceMotion ?? false,
                reduceTransparency: overrides.reduceTransparency ?? false,
                increaseContrast: overrides.increaseContrast ?? false,
                differentiateWithoutColor: overrides.differentiateWithoutColor ?? false
            )
            do {
                let prepared = try ReaderInstallableText.prepare(document, context: .standard, extensions: MathFixtures.extensions)
                try reader.install(prepared, document: document)
            } catch {
                Issue.record(error)
            }
            return reader
        }, named: "math-reader", size: size)
    }

    @Test func aBlockFormulaViewInFourModes() {
        var tree = SyntheticTree()
        let block = tree.mathBlock(MathFixtures.sum)
        let descriptor = AttachmentDescriptor(kind: .math, id: block.id, placement: .block, source: .block(block))
        let provider = MathAttachmentProvider()
        let size = provider.size(for: descriptor, width: 480, context: .standard)
        assertDSSnapshot(of: { _ in
            let view = provider.makeView(for: AttachmentDescriptor(kind: .math, id: block.id, placement: .block, source: .block(block), sizeHint: CGSize(width: 480, height: size.height)), context: .standard)
            view.frame = CGRect(origin: .zero, size: size)
            return view
        }, named: "math-block", size: size)
    }

    @Test func anInlineFormulaViewInFourModes() {
        var tree = SyntheticTree()
        let inline = tree.inlineMath(#"\sum_{i=1}^{n} x_i^2"#)
        let descriptor = AttachmentDescriptor(kind: .math, id: "b@0", placement: .inline, source: .inline(inline))
        let provider = MathAttachmentProvider()
        let size = provider.size(for: descriptor, width: 560, context: .standard)
        let canvas = CGSize(width: size.width + 24, height: size.height + 24)
        assertDSSnapshot(of: { _ in
            let host = NSView(frame: CGRect(origin: .zero, size: canvas))
            let view = provider.makeView(for: descriptor, context: .standard)
            view.frame = CGRect(origin: CGPoint(x: 12, y: 12), size: size)
            host.addSubview(view)
            return host
        }, named: "math-inline", size: canvas)
    }

    @Test func aFailedBlockFormulaViewInFourModes() {
        var tree = SyntheticTree()
        let block = tree.mathBlock(MathFixtures.broken)
        let descriptor = AttachmentDescriptor(kind: .math, id: block.id, placement: .block, source: .block(block))
        let provider = MathAttachmentProvider()
        let size = provider.size(for: descriptor, width: 480, context: .standard)
        assertDSSnapshot(of: { _ in
            let view = provider.makeView(for: AttachmentDescriptor(kind: .math, id: block.id, placement: .block, source: .block(block), sizeHint: CGSize(width: 480, height: size.height)), context: .standard)
            view.frame = CGRect(origin: .zero, size: size)
            return view
        }, named: "math-failed", size: size)
    }
}
