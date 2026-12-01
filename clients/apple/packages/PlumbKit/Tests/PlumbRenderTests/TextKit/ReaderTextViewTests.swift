import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

@MainActor
@Suite("Reader text view")
struct ReaderTextViewTests {
    static let size = CGSize(width: 1440, height: 900)

    // MARK: TextKit 2, read-only

    @Test func staysOnTextKit2ReadOnlySelectableAndFindable() async throws {
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try await harness.install(ReaderTypographyTests.coreDocument())
        let textView = harness.reader.nsTextView
        #expect(textView.textLayoutManager === harness.reader.textLayoutManager)
        #expect(harness.reader.textLayoutManager.textContentManager === harness.reader.textContentStorage)
        #expect(!textView.isEditable)
        #expect(textView.isSelectable)
        #expect(harness.reader.canFind)
        #expect(harness.reader.textFinder.client === harness.reader.findClient)
        #expect(harness.reader.textLayoutManager.delegate is ReaderLayoutDelegate)
        let fragment = try #require(harness.fragment(at: "Body with"))
        #expect(fragment is ReaderLayoutFragment)
        // Still TextKit 2 after layout and drawing (the view never asked for its layoutManager).
        _ = harness.bitmap()
        #expect(textView.textLayoutManager != nil)
    }

    @Test func installedTextIsTheDocumentsBlocks() async throws {
        let document = try await ReaderTypographyTests.coreDocument()
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try harness.install(document)
        let expected = document.blocks.map { String($0.text.characters) }.joined()
        #expect(harness.storage.string == expected)
        #expect(harness.storage.length == document.renderedLength)
        #expect(harness.reader.installedBlocks == document.blocks.count)
    }

    @Test func installRejectsAnotherDocumentsText() async throws {
        let document = try await ReaderTypographyTests.coreDocument()
        let pages = try CoreFixtures.longDocPages.prefix(1).map(CoreFixtures.page)
        let other = try await RenderService().build(firstPage: pages[0], context: .standard, extensions: .core)
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        let prepared = try ReaderInstallableText.prepare(other, context: .standard, extensions: .core)
        #expect(throws: ReaderInstallError.documentMismatch) {
            try harness.reader.install(prepared, document: document)
        }
    }

    // MARK: Pages

    @Test func laterPagesAppendBelowWithoutReplacingTheText() async throws {
        let pages = try CoreFixtures.longDocPages.map(CoreFixtures.page)
        let service = RenderService()
        var document = try await service.build(firstPage: pages[0], context: .standard, extensions: .core)
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try await harness.reader.install(document, context: .standard)
        let storage = harness.storage
        let firstText = storage.string
        let firstBlocks = harness.reader.installedBlocks
        for page in pages.dropFirst() {
            document = try await service.append(page, to: document, context: .standard, extensions: .core)
            try await harness.reader.install(document, context: .standard)
        }
        #expect(harness.storage === storage)
        #expect(harness.reader.installedBlocks == document.blocks.count)
        #expect(harness.reader.installedBlocks > firstBlocks)
        #expect(harness.storage.length == document.renderedLength)
        #expect(harness.storage.string.hasPrefix(firstText))
        // A stale append (the view already holds every block) is refused.
        let stale = try ReaderInstallableText.prepare(document, fromBlock: firstBlocks, context: .standard, extensions: .core)
        #expect(throws: ReaderInstallError.staleAppend) {
            try harness.reader.install(stale, document: document)
        }
    }

    // MARK: Overlays

    @Test func overlaysAreRenderingAttributesAndToggleWithoutReinstalling() async throws {
        let made = try await CoreBlocksDocument.make()
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try harness.install(made.document)
        let block = try #require(made.document.block(id: made.built.ids["inlines"] ?? ""))
        let span = try #require(BuiltText(block).plumb(AttributeScopes.PlumbAttributes.SourceRangeAttribute.self, at: "Body with"))
        let storage = harness.storage
        let before = NSAttributedString(attributedString: storage)
        let hit = RenderOverlay(id: "hit", state: .searchHit(current: true), sourceRange: Int(span.startOffset) ..< Int(span.endOffset), basis: .observed)
        let diff = RenderOverlay(id: "diff", state: .diffHighlight(.added), sourceRange: Int(span.startOffset) ..< Int(span.endOffset), basis: .observed)

        harness.reader.setOverlays([hit])
        let location = harness.range(of: "Body with").location
        #expect(renderingBackground(harness, at: location) != nil)
        #expect(renderingBackground(harness, at: harness.range(of: "First bullet").location) == nil)

        harness.reader.setOverlays([diff])
        // The tint is dynamic (it resolves in the appearance it is drawn in: qa-07a2 ENG-14), so compare it resolved.
        let expected = ReaderOverlayStyle.diffColor(.added).usingColorSpace(.sRGB)?.withAlphaComponent(ReaderOverlayStyle.diffAlpha)
        #expect(renderingBackground(harness, at: location)?.usingColorSpace(.sRGB) == expected)

        harness.reader.setOverlays([])
        #expect(renderingBackground(harness, at: location) == nil)
        // The text storage is the same object with the same content: nothing was re-rendered or re-installed.
        #expect(harness.storage === storage)
        #expect(harness.storage.isEqual(to: before))
    }

    @Test func overlayStyleIsReplaceable() async throws {
        struct Underlines: ReaderOverlayStyling {
            @MainActor func renderingAttributes(for overlay: RenderOverlay) -> [NSAttributedString.Key: Any]? {
                overlay.kind == .claim ? [.underlineStyle: NSUnderlineStyle.single.rawValue] : nil
            }
        }
        let made = try await CoreBlocksDocument.make()
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try harness.install(made.document)
        let block = try #require(made.document.block(id: made.built.ids["inlines"] ?? ""))
        let span = try #require(BuiltText(block).plumb(AttributeScopes.PlumbAttributes.SourceRangeAttribute.self, at: "Body with"))
        let claim = RenderOverlay(id: "c1", state: .claim(.supported), sourceRange: Int(span.startOffset) ..< Int(span.endOffset), basis: .observed)
        harness.reader.setOverlays([claim])
        let location = harness.range(of: "Body with").location
        #expect(renderingAttributes(harness, at: location)[.underlineStyle] == nil, "the standard style leaves claims to the gutter and the lens")
        harness.reader.overlayStyle = Underlines()
        #expect(renderingAttributes(harness, at: location)[.underlineStyle] as? Int == NSUnderlineStyle.single.rawValue)
    }

    private func renderingAttributes(_ harness: TextKitHarness, at offset: Int) -> [NSAttributedString.Key: Any] {
        guard let range = harness.reader.textRange(offset ..< offset + 1) else {
            return [:]
        }
        var found: [NSAttributedString.Key: Any] = [:]
        harness.reader.textLayoutManager.enumerateRenderingAttributes(from: range.location, reverse: false) { _, attributes, attributeRange in
            if attributeRange.contains(range.location) {
                found = attributes
                return false
            }
            return attributeRange.location.compare(range.location) != .orderedDescending
        }
        return found
    }

    private func renderingBackground(_ harness: TextKitHarness, at offset: Int) -> NSColor? {
        renderingAttributes(harness, at: offset)[.backgroundColor] as? NSColor
    }

    // MARK: Decorations

    @Test func decorationsSeeTheGutterColumnAndTheirOverlays() async throws {
        let made = try await CoreBlocksDocument.make()
        let recorder = RecordingDecoration()
        var extensions = RenderExtensions.core
        extensions.install(recorder)
        let harness = TextKitHarness(size: Self.size, extensions: extensions)
        defer { harness.close() }
        try harness.install(made.document)
        let blockID = try #require(made.built.ids["inlines"])
        let block = try #require(made.document.block(id: blockID))
        let marker = RenderOverlay(id: "f1", state: .finding(.high), sourceRange: Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset), blockID: blockID, basis: .observed)
        harness.reader.setOverlays([marker])
        _ = harness.bitmap()
        let drawn = try #require(recorder.drawn.first { $0.fragment.blockID == blockID })
        #expect(drawn.fragment.gutter.width == 28)
        #expect(drawn.fragment.gutter.maxX == drawn.fragment.column.minX)
        #expect(drawn.fragment.column.width == 560)
        #expect(drawn.fragment.wideColumn.width == 840)
        #expect(abs(drawn.fragment.wideColumn.midX - drawn.fragment.column.midX) <= 1)
        #expect(drawn.fragment.blockKind == .paragraph)
        #expect(drawn.overlays.map(\.id) == ["f1"])
        #expect(!recorder.drawn.contains { $0.fragment.blockID != blockID && !$0.overlays.isEmpty }, "overlays reach their own block only")
        // The rendering surface reaches the gutter so markers are not clipped.
        let fragment = try #require(harness.fragment(at: "Body with"))
        #expect(fragment.renderingSurfaceBounds.minX <= drawn.fragment.gutter.minX)
    }

    @Test func quoteBarsAndTheRuleAreDrawnByTheFragment() async throws {
        let made = try await CoreBlocksDocument.make()
        let size = CGSize(width: 960, height: 1400)
        let harness = TextKitHarness(size: size, appearance: NSAppearance(named: .aqua))
        defer { harness.close() }
        try harness.install(made.document)
        let quote = try #require(harness.fragment(at: "A nested quote."))
        let frame = harness.frameInTextView(quote)
        let bitmap = try #require(harness.bitmap())
        let aqua = try #require(NSAppearance(named: .aqua))
        let bar = try #require(ColorSwatch.drawn(NSColor.ds.separatorStrong, appearance: aqua))
        let column = harness.reader.columnLayout.columnMinX
        let quoteIndent = DSReaderTypography().quoteIndent
        for level in 0 ..< 2 {
            let point = CGPoint(x: column + CGFloat(level) * quoteIndent + 1, y: frame.midY)
            #expect(ReaderColors.close(ReaderColors.pixel(bitmap, at: point, viewSize: size), bar, tolerance: 6), "bar \(level + 1)")
        }
        let background = try #require(ColorSwatch.drawn(NSColor.ds.bgReader, appearance: aqua))
        #expect(ReaderColors.close(ReaderColors.pixel(bitmap, at: CGPoint(x: column + 8, y: frame.midY), viewSize: size), background))
    }

    // MARK: Attachments

    @Test func taskMarkersAreHostedByViewProviders() async throws {
        let made = try await CoreBlocksDocument.make()
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try harness.install(made.document)
        var attachments: [ReaderTextAttachment] = []
        harness.storage.enumerateAttribute(.attachment, in: NSRange(location: 0, length: harness.storage.length)) { value, _, _ in
            if let attachment = value as? ReaderTextAttachment {
                attachments.append(attachment)
            }
        }
        #expect(Set(attachments.map(\.descriptor.kind)) == [.taskOpen, .taskDone])
        let location = try #require(harness.reader.textRange(0 ..< 0)?.location)
        let provider = try #require(attachments.first?.viewProvider(for: harness.reader.nsTextView, location: location, textContainer: harness.reader.nsTextView.textContainer))
        #expect(provider is ReaderAttachmentViewProvider)
        provider.loadView()
        #expect(provider.view is ReaderAttachmentHostView)
        // Laid out, the markers' views are in the text view.
        _ = harness.bitmap()
        let hosts = TextKitHarness.descendants(of: harness.reader.nsTextView, as: ReaderAttachmentHostView.self)
        #expect(hosts.count >= 2)
    }

    @Test func blockAttachmentsOverhangToTheWideMeasure() async throws {
        let made = try await CoreBlocksDocument.make()
        let tableID = try #require(made.built.ids["code"])
        let document = try Self.document(made, replacingWithTable: tableID)
        var extensions = RenderExtensions.core
        extensions.install(WideBoxProvider())
        let harness = TextKitHarness(size: CGSize(width: 1440, height: 1600), extensions: extensions)
        defer { harness.close() }
        try harness.install(document)
        _ = harness.bitmap()
        let host = try #require(TextKitHarness.descendants(of: harness.reader.nsTextView, as: ReaderAttachmentHostView.self).first { $0.placement == .block })
        host.layoutSubtreeIfNeeded()
        let content = host.content.convert(host.content.bounds, to: harness.reader)
        let layout = harness.reader.columnLayout
        #expect(content.width == layout.wideMeasure)
        #expect(abs(content.minX - layout.wideMinX) <= 1)
        #expect(content.height == WideBoxProvider.height)
        // A click in the overhang reaches the attachment's view.
        let overhang = harness.reader.nsTextView.convert(CGPoint(x: layout.wideMinX + 4, y: content.midY), from: harness.reader)
        let hit = harness.reader.nsTextView.hitTest(harness.reader.nsTextView.convert(overhang, to: harness.reader.nsTextView.superview))
        #expect(hit === host.content)
    }

    /// A resize that changes only the wide measure (the measure stays 560) must re-place and re-measure wide blocks.
    @Test func blockAttachmentsFollowAResizeThatOnlyChangesTheWideMeasure() async throws {
        let made = try await CoreBlocksDocument.make()
        let tableID = try #require(made.built.ids["code"])
        let document = try Self.document(made, replacingWithTable: tableID)
        var extensions = RenderExtensions.core
        extensions.install(WideBoxProvider())
        let harness = TextKitHarness(size: CGSize(width: 1440, height: 1600), extensions: extensions)
        defer { harness.close() }
        try harness.install(document)
        _ = harness.bitmap()
        let wide = harness.reader.columnLayout.wideMeasure
        harness.window.setContentSize(CGSize(width: 800, height: 1600))
        harness.reader.setFrameSize(CGSize(width: 800, height: 1600))
        harness.settle()
        _ = harness.bitmap()
        let layout = harness.reader.columnLayout
        #expect(layout.measure == 560)
        #expect(layout.wideMeasure < wide)
        let host = try #require(TextKitHarness.descendants(of: harness.reader.nsTextView, as: ReaderAttachmentHostView.self).first { $0.placement == .block })
        host.layoutSubtreeIfNeeded()
        let content = host.content.convert(host.content.bounds, to: harness.reader)
        #expect(content.width == layout.wideMeasure)
        #expect(content.minX >= layout.sidePadding - 1)
        #expect(content.maxX <= layout.width - layout.sidePadding + 1)
    }

    /// The core-blocks document with one block's text replaced by a block attachment character.
    static func document(_ made: CoreBlocksDocument.Made, replacingWithTable blockID: String) throws -> RenderDocument {
        let blocks = made.document.blocks.map { block -> RenderDocument.Block in
            guard block.id == blockID, let wire = made.built.page.blocks.first(where: { $0.id == blockID }) else {
                return block
            }
            let descriptor = AttachmentDescriptor(kind: .table, id: blockID, placement: .block, source: .block(wire))
            var text = AttributedString("\u{FFFC}\n")
            text.plumb.blockID = blockID
            text.plumb.blockKind = .table
            text.plumb.sourceRange = block.sourceRange
            let character = text.startIndex ..< text.index(afterCharacter: text.startIndex)
            text[character].plumb.attachment = descriptor
            return RenderDocument.Block(id: block.id, kind: .table, sourceRange: block.sourceRange, sectionPath: block.sectionPath, text: text, attachment: descriptor)
        }
        return try RenderDocument(firstPage: made.built.page, blocks: blocks)
    }

    // MARK: Inline accessories

    @Test func accessoriesOpenBelowABlockWithoutChangingTheText() async throws {
        let made = try await CoreBlocksDocument.make()
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try harness.install(made.document)
        let blockID = try #require(made.built.ids["inlines"])
        let text = harness.storage.string
        let nextBefore = try harness.frameInTextView(#require(harness.fragment(at: "Lists"))).minY
        let body = try #require(harness.fragment(at: "Body with"))
        let bodyBottom = try harness.frameInTextView(body).minY + #require(body.textLineFragments.last).typographicBounds.maxY

        #expect(harness.reader.insertAccessory(Color.clear.frame(height: 80), id: "card", below: blockID))
        harness.settle()
        #expect(harness.reader.accessoryIDs == ["card"])
        #expect(harness.storage.string == text, "no character is inserted")
        let host = try #require(harness.reader.accessoryView(id: "card"))
        #expect(host.frame.height == 80)
        #expect(host.frame.width == harness.reader.columnLayout.measure)
        #expect(host.frame.minY >= bodyBottom)
        let nextWith = try harness.frameInTextView(#require(harness.fragment(at: "Lists"))).minY
        #expect(nextWith >= host.frame.maxY, "the next block moves below the accessory")
        #expect(nextWith - nextBefore >= 80)
        let children = harness.reader.nsTextView.accessibilityChildren() ?? []
        #expect(children.contains { ($0 as? NSView) === host }, "the card is reachable by VoiceOver and UI tests")

        harness.reader.removeAccessory(id: "card")
        harness.settle()
        #expect(harness.reader.accessoryIDs.isEmpty)
        #expect(host.superview == nil)
        let nextAfter = try harness.frameInTextView(#require(harness.fragment(at: "Lists"))).minY
        #expect(abs(nextAfter - nextBefore) < 0.5)
        #expect(!harness.reader.insertAccessory(Color.clear, id: "nowhere", below: "no-such-block"))
    }

    // MARK: Scrolling and reading position

    @Test func anchorsAndReadingPositionScroll() async throws {
        let pages = try CoreFixtures.longDocPages.map(CoreFixtures.page)
        let service = RenderService()
        var document = try await service.build(firstPage: pages[0], context: .standard, extensions: .core)
        for page in pages.dropFirst() {
            document = try await service.append(page, to: document, context: .standard, extensions: .core)
        }
        let harness = TextKitHarness(size: CGSize(width: 1200, height: 800))
        defer { harness.close() }
        try harness.install(document)
        let first = Int(document.blocks[0].sourceRange.startOffset) ..< Int(document.blocks[0].sourceRange.endOffset)
        #expect(first.contains(harness.reader.readingPosition), "at the top, the reading position is in the first block")

        // An anchor deep in the document (a later page).
        let lateBlocks = Set(document.blocks.suffix(document.blocks.count / 2).map(\.id))
        let anchor = try #require(document.anchors.anchors.first { lateBlocks.contains($0.blockID) })
        let target = try #require(document.block(anchor: anchor.slug))
        #expect(harness.reader.scrollTo(anchor: anchor.slug))
        harness.settle()
        let position = harness.reader.readingPosition
        let span = Int(target.sourceRange.startOffset) ..< Int(target.sourceRange.endOffset)
        #expect(span.contains(position), "reading position \(position) inside the anchor's block \(span)")
        #expect(harness.reader.scrollView.contentView.bounds.minY > 1000)

        // Setting the reading position scrolls back to it.
        let middle = document.blocks[document.blocks.count / 3]
        harness.reader.readingPosition = Int(middle.sourceRange.startOffset)
        harness.settle()
        let back = harness.reader.readingPosition
        let middleSpan = Int(middle.sourceRange.startOffset) ..< Int(middle.sourceRange.endOffset)
        #expect(middleSpan.contains(back), "reading position \(back) inside \(middleSpan)")
        #expect(!harness.reader.scrollTo(anchor: "no-such-anchor"))
    }

    @Test func scrollStopReportsTheReadingPosition() async throws {
        let pages = try CoreFixtures.longDocPages.prefix(1).map(CoreFixtures.page)
        let document = try await RenderService().build(firstPage: pages[0], context: .standard, extensions: .core)
        let harness = TextKitHarness(size: CGSize(width: 1200, height: 800))
        defer { harness.close() }
        try harness.install(document)
        var reported: [Int] = []
        harness.reader.onScrollStop = { reported.append($0) }
        let block = document.blocks[document.blocks.count / 2]
        #expect(harness.reader.scrollTo(sourceOffset: Int(block.sourceRange.startOffset)))
        // Wall-clock wait behind every main-actor test the run queues (not the 150 ms stop delay itself).
        let deadline = ContinuousClock.now + .seconds(30)
        while reported.isEmpty, ContinuousClock.now < deadline {
            try await Task.sleep(for: .milliseconds(20))
        }
        #expect(reported.count == 1, "one callback per scroll stop")
        let span = Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset)
        #expect(reported.first.map(span.contains) == true)
    }

    // MARK: Accessibility hook

    @Test func customRotorsComeFromTheInstalledProvider() async throws {
        final class Delegate: NSObject, NSAccessibilityCustomRotorItemSearchDelegate {
            func rotor(_: NSAccessibilityCustomRotor, resultFor _: NSAccessibilityCustomRotor.SearchParameters) -> NSAccessibilityCustomRotor.ItemResult? {
                nil
            }
        }
        let document = try await ReaderTypographyTests.coreDocument()
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try harness.install(document)
        struct OneRotor: ReaderAccessibilityRotorProviding {
            let delegate: Delegate
            func customRotors(for reader: ReaderTextView) -> [NSAccessibilityCustomRotor] {
                [NSAccessibilityCustomRotor(label: "Headings \(reader.installedBlocks)", itemSearchDelegate: delegate)]
            }
        }
        let without = harness.reader.nsTextView.accessibilityCustomRotors().map(\.label)
        harness.reader.accessibilityRotorProvider = OneRotor(delegate: Delegate())
        let with = harness.reader.nsTextView.accessibilityCustomRotors().map(\.label)
        #expect(with == without + ["Headings \(document.blocks.count)"])
    }
}

/// Records what the reader's fragments hand a decoration.
@MainActor
final class RecordingDecoration: FragmentDecoration {
    struct Call {
        var fragment: DecorationFragment
        var overlays: [RenderOverlay]
    }

    nonisolated let layer = DecorationLayer.gutter
    private(set) var drawn: [Call] = []

    func applies(to _: DecorationFragment, overlays _: [RenderOverlay]) -> Bool {
        true
    }

    func drawingBounds(for fragment: DecorationFragment) -> CGRect {
        fragment.gutter
    }

    func draw(_ fragment: DecorationFragment, overlays: [RenderOverlay], appearance _: DSAppearance, in _: CGContext) {
        drawn.append(Call(fragment: fragment, overlays: overlays))
    }
}

/// A block attachment that fills whatever width it gets, at a fixed height.
struct WideBoxProvider: RenderAttachmentProvider {
    static let height: CGFloat = 120
    let kind = AttachmentKind.table

    @MainActor func size(for _: AttachmentDescriptor, width: CGFloat, context _: RenderContext) -> CGSize {
        CGSize(width: width, height: Self.height)
    }

    @MainActor func makeView(for _: AttachmentDescriptor, context _: RenderContext) -> NSView {
        NSView()
    }
}
