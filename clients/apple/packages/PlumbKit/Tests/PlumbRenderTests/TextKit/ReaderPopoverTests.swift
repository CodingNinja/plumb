import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import SwiftUI
import Testing

/// b2-10: the claim popover floats over the page and never moves the text or the scroll position; a wide table's pins stand
/// beside the table, not under it.
@MainActor
@Suite("Reader popovers and scroll")
struct ReaderPopoverTests {
    // MARK: Placement

    @Test func thePopoverPrefersTheGutterSideAndFlipsOnlyWhenThereIsNoRoom() {
        let screen = CGRect(x: 0, y: 0, width: 1600, height: 1000)
        let pinWithRoom = CGRect(x: 600, y: 500, width: 8, height: 8)
        #expect(ReaderTextView.popoverEdge(anchor: pinWithRoom, popoverWidth: 360, visibleScreen: screen) == .minX)
        let pinAtTheScreenEdge = CGRect(x: 120, y: 500, width: 8, height: 8)
        #expect(ReaderTextView.popoverEdge(anchor: pinAtTheScreenEdge, popoverWidth: 360, visibleScreen: screen) == .maxX)
    }

    // MARK: Opening one changes nothing

    private func scrolledHarness() async throws -> (GutterHarness, GutterFixture) {
        let fixture = try await GutterFixture.make(fillerParagraphs: 60)
        let harness = GutterHarness(size: CGSize(width: 1000, height: 600))
        try harness.install(fixture)
        harness.gutter.show([fixture.claim("c-late", .aiUnchecked, on: "filler30"), fixture.claim("c-early", .supported, on: "alpha")])
        harness.text.window.orderBack(nil)
        harness.text.settle()
        return (harness, fixture)
    }

    @Test func openingAndClosingAPopoverLeavesTheTextAndTheScrollPositionAlone() async throws {
        let (harness, fixture) = try await scrolledHarness()
        defer { harness.close() }
        let overlay = try #require(harness.gutter.shown.first { $0.id == "c-late" })
        #expect(harness.reader.scrollTo(sourceOffset: Int(fixture.spans["filler30"]?.startOffset ?? 0)))
        harness.text.settle()
        let text = harness.text.storage.string
        let origin = harness.reader.scrollView.contentView.bounds.origin
        let neighbour = try #require(harness.text.fragment(at: "Filler paragraph 31"))
        let neighbourY = neighbour.layoutFragmentFrame.minY
        let height = harness.reader.nsTextView.frame.height

        let rect = try #require(harness.gutter.pinRect(of: overlay))
        #expect(rect.maxX <= harness.reader.nsTextView.textContainerOrigin.x, "the pin is in the gutter, left of the text")
        #expect(harness.reader.showPopover(Text(verbatim: "claim"), id: "claim.c-late") { harness.gutter.pinRect(of: overlay) })
        harness.text.settle()
        #expect(harness.reader.popoverIDs == ["claim.c-late"])
        #expect(harness.text.storage.string == text)
        #expect(harness.reader.scrollView.contentView.bounds.origin == origin, "opening a popover never scrolls")
        #expect(try #require(harness.text.fragment(at: "Filler paragraph 31")).layoutFragmentFrame.minY == neighbourY, "nothing below it moved")
        #expect(harness.reader.nsTextView.frame.height == height, "the page did not grow")
        #expect(harness.reader.accessoryIDs.isEmpty, "no card is inserted into the text")

        harness.reader.closePopover(id: "claim.c-late")
        harness.text.settle()
        #expect(harness.reader.popoverIDs.isEmpty)
        #expect(harness.reader.scrollView.contentView.bounds.origin == origin)
        #expect(harness.reader.nsTextView.frame.height == height)
    }

    @Test func aPopoverClosesWhenItsPinScrollsAway() async throws {
        let (harness, fixture) = try await scrolledHarness()
        defer { harness.close() }
        let overlay = try #require(harness.gutter.shown.first { $0.id == "c-early" })
        #expect(harness.reader.showPopover(Text(verbatim: "claim"), id: "claim.c-early") { harness.gutter.pinRect(of: overlay) })
        harness.reader.repositionPopovers()
        #expect(harness.reader.popoverIDs == ["claim.c-early"], "its pin is still on screen")
        #expect(harness.reader.scrollTo(sourceOffset: Int(fixture.spans["filler50"]?.startOffset ?? 0)))
        harness.text.settle()
        harness.reader.repositionPopovers()
        #expect(harness.reader.popoverIDs.isEmpty)
    }

    @Test func aClickThatClosedAPopoverDoesNotOpenItAgain() async throws {
        let (harness, _) = try await scrolledHarness()
        defer { harness.close() }
        let overlay = try #require(harness.gutter.shown.first { $0.id == "c-early" })
        var instant = ContinuousClock.now
        harness.reader.now = { instant }
        let anchor: () -> CGRect? = { harness.gutter.pinRect(of: overlay) }
        #expect(harness.reader.showPopover(Text(verbatim: "claim"), id: "claim.c-early", anchor: anchor))
        // The transient popover closes on the mouse-down; the pin's own click then asks for it again.
        let entry = try #require(harness.reader.popovers["claim.c-early"])
        entry.userClosed?(entry)
        #expect(harness.reader.popoverIDs.isEmpty)
        #expect(!harness.reader.showPopover(Text(verbatim: "claim"), id: "claim.c-early", anchor: anchor), "that click closes it for good")
        instant += .seconds(2)
        #expect(harness.reader.showPopover(Text(verbatim: "claim"), id: "claim.c-early", anchor: anchor), "a later click opens it")
    }

    // MARK: The scroll anchor survives a layout change above the viewport

    @Test func aHeightChangeAboveTheViewportDoesNotShiftWhatIsOnScreen() async throws {
        let fixture = try await GutterFixture.make(fillerParagraphs: 60)
        let harness = TextKitHarness(size: CGSize(width: 1000, height: 600))
        defer { harness.close() }
        try harness.install(fixture.document)
        // A reader who scrolled down has laid out everything above.
        harness.reader.textLayoutManager.ensureLayout(for: harness.reader.textLayoutManager.documentRange)
        #expect(harness.reader.scrollTo(sourceOffset: Int(fixture.spans["filler40"]?.startOffset ?? 0)))
        harness.settle()
        let visible = try #require(harness.fragment(at: "Filler paragraph 42"))
        let before = harness.frameInTextView(visible).minY - harness.reader.scrollView.contentView.bounds.minY
        let blockID = try #require(fixture.blockIDs["filler3"])
        #expect(harness.reader.insertAccessory(Color.clear.frame(height: 300), id: "above", below: blockID))
        harness.settle()
        let after = try harness.frameInTextView(#require(harness.fragment(at: "Filler paragraph 42"))).minY - harness.reader.scrollView.contentView.bounds.minY
        #expect(abs(after - before) < 1, "the paragraph on screen stays where it was (moved \(after - before))")
        harness.reader.removeAccessory(id: "above")
        harness.settle()
        let restored = try harness.frameInTextView(#require(harness.fragment(at: "Filler paragraph 42"))).minY - harness.reader.scrollView.contentView.bounds.minY
        #expect(abs(restored - before) < 1)
    }

    // MARK: A wide table's pins

    @Test func aWideTablesPinsStandLeftOfTheTableNotUnderIt() async throws {
        let made = try await CoreBlocksDocument.make()
        let tableID = try #require(made.built.ids["code"])
        let document = try ReaderTextViewTests.document(made, replacingWithTable: tableID)
        var extensions = RenderExtensions.core
        extensions.install(WideBoxProvider())
        let text = TextKitHarness(size: CGSize(width: 1440, height: 1600), extensions: extensions)
        let gutter = ReaderGutter()
        gutter.attach(to: text.reader)
        defer { text.close() }
        try text.install(document)
        let block = try #require(document.block(id: tableID))
        let claim = RenderOverlay(id: "c-table", state: .claim(.supported), sourceRange: Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset), blockID: tableID, basis: .observed)
        gutter.show([claim])
        text.settle()
        _ = text.bitmap()

        let layout = text.reader.columnLayout
        #expect(layout.wideOverhang > layout.gutterWidth, "at this width the table overhangs the whole gutter")
        let origin = text.reader.nsTextView.textContainerOrigin
        let tableLeft = origin.x - layout.wideOverhang
        let rect = try #require(gutter.pinRect(of: claim))
        #expect(rect.maxX <= tableLeft, "the pin is left of the table's own edge (\(rect.maxX) vs \(tableLeft))")
        #expect(rect.minX >= tableLeft - layout.gutterWidth, "and inside a gutter's width of it")
        #expect(rect.minX >= 0, "inside the view")
        // A click on it finds it; a click in the column's own gutter finds nothing.
        #expect(gutter.pin(at: CGPoint(x: rect.midX, y: rect.midY))?.overlay.id == "c-table")
        #expect(gutter.pin(at: CGPoint(x: origin.x - layout.gutterWidth / 2, y: rect.midY)) == nil)
    }
}
