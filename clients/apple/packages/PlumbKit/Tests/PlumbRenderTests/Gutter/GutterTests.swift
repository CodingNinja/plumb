import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

@MainActor
@Suite("Gutter layout")
struct GutterLayoutTests {
    private let gutter = CGRect(x: -28, y: 0, width: 28, height: 72)
    private let lines = [
        GutterLine(characterRange: 0 ..< 40, bounds: CGRect(x: 0, y: 0, width: 560, height: 24), markerMidY: 12),
        GutterLine(characterRange: 40 ..< 80, bounds: CGRect(x: 0, y: 24, width: 560, height: 24), markerMidY: 36),
        GutterLine(characterRange: 80 ..< 100, bounds: CGRect(x: 0, y: 48, width: 300, height: 24), markerMidY: 60),
    ]

    private func item(_ id: String, at start: Int) -> GutterItem {
        let overlay = RenderOverlay(id: id, state: .claim(.supported), sourceRange: 0 ..< 1, basis: .observed)
        return GutterItem(overlay: overlay, kind: .claim(.supported), start: start)
    }

    @Test func sentencesBeginWhereFoundationSaysTheyDo() {
        let starts = GutterLayout.sentenceStarts(in: "One. Two is here. Three.")
        #expect(starts == [0, 5, 18])
        #expect(GutterLayout.sentenceStart(of: 10, in: starts) == 5)
        #expect(GutterLayout.sentenceStart(of: 0, in: starts) == 0)
    }

    @Test func aBlockAttachmentsPinsGoToItsTopNotItsBaseline() {
        // A 200pt table sits on its line's baseline (y = 200): a pin centred there would cover the last row.
        #expect(GutterLayout.markerMidY(top: 0, baseline: 200, capHeight: 10, isBlockAttachment: false) == 195)
        let table = GutterLayout.markerMidY(top: 0, baseline: 200, capHeight: 10, isBlockAttachment: true)
        #expect(table < 30 && table > 0)
    }

    @Test func markersAlignToTheFirstLineOfTheirSentence() {
        // The claim's span starts on line 2 (offset 85), but its sentence starts on line 1 (offset 50).
        let groups = GutterLayout.groups(items: [item("a", at: 85), item("b", at: 2)], sentenceStarts: [0, 50], lines: lines, gutter: gutter) { _ in .zero }
        #expect(groups.map(\.lineIndex) == [0, 1])
        #expect(groups[1].markerRects.first?.midY == 36)
        #expect(groups[0].markerRects.first?.midY == 12)
    }

    @Test func threeMarkersFillTheGutterThenPlusN() {
        let items = (0 ..< 5).map { item("c\($0)", at: $0) }
        let groups = GutterLayout.groups(items: items, sentenceStarts: [0], lines: lines, gutter: gutter) { _ in CGSize(width: 12, height: 13) }
        #expect(groups.count == 1)
        let group = groups.first
        #expect(group?.markerRects.count == 3)
        #expect(group?.hiddenCount == 2)
        #expect(group?.hiddenItems.map(\.overlay.id) == ["c3", "c4"])
        let rects = group?.markerRects ?? []
        for rect in rects {
            #expect(rect.minX >= gutter.minX && rect.maxX <= gutter.maxX - GutterLayout.textInset, "inside the gutter, short of the text")
            #expect(rect.width == DS.Metric.gutterMarker)
        }
        for (left, right) in zip(rects, rects.dropFirst()) {
            #expect(left.maxX <= right.minX, "markers never overlap")
        }
        let more = try? #require(group?.moreRect)
        #expect((more?.maxX ?? .infinity) <= gutter.maxX - GutterLayout.textInset)
        #expect((more?.minY ?? 0) >= (rects.first?.maxY ?? .infinity), "+n sits under the row")
    }

    @Test func aFewMarkersHugTheTextSide() {
        let groups = GutterLayout.groups(items: [item("only", at: 0)], sentenceStarts: [0], lines: lines, gutter: gutter) { _ in .zero }
        #expect(groups.first?.markerRects.first?.maxX == gutter.maxX - GutterLayout.textInset)
        #expect(groups.first?.moreRect == nil)
    }

    @Test func aiOffHidesHypothesisMarkersOnly() {
        let off = GutterAIFilter(aiEnabled: false)
        let ai = RenderOverlay(id: "ai", state: .claim(.aiUnchecked), sourceRange: 0 ..< 1, basis: .hypothesis)
        let aiFinding = RenderOverlay(id: "af", state: .finding(.medium), sourceRange: 0 ..< 1, basis: .hypothesis)
        let supported = RenderOverlay(id: "s", state: .claim(.supported), sourceRange: 0 ..< 1, basis: .observed)
        let inferred = RenderOverlay(id: "i", state: .finding(.low), sourceRange: 0 ..< 1, basis: .inferred)
        let hit = RenderOverlay(id: "h", state: .searchHit(current: false), sourceRange: 0 ..< 1, basis: .observed)
        #expect([ai, aiFinding, supported, inferred, hit].filter(off.admits).map(\.id) == ["s", "i", "h"])
        #expect([ai, aiFinding, supported].allSatisfy(GutterAIFilter(aiEnabled: true).admits))
    }

    @Test func onlyClaimsFindingsAndBrokenReferencesHavePins() {
        func kind(_ state: RenderOverlay.State) -> GutterMarkerKind? {
            GutterMarkerKind(RenderOverlay(id: "x", state: state, sourceRange: 0 ..< 1, basis: .observed))
        }
        #expect(kind(.claim(.refuted)) == .claim(.refuted))
        #expect(kind(.finding(.critical)) == .finding(.critical))
        #expect(kind(.reference(.broken)) == .brokenReference)
        #expect(kind(.reference(.resolved)) == nil)
        #expect(kind(.reference(.unchecked)) == nil)
        #expect(kind(.searchHit(current: true)) == nil)
        #expect(kind(.diffHighlight(.added)) == nil)
    }
}

@MainActor
@Suite("Reader gutter")
struct ReaderGutterTests {
    // MARK: Geometry in the reader

    @Test func pinsSitInTheGutterAlignedToTheirSentenceAndNeverOverText() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show(fixture.everyMarker)
        harness.text.settle()

        let placed = try #require(harness.groups(at: "Alpha is the first"))
        let decoration = placed.decoration
        #expect(placed.groups.count == 2, "alpha and gamma begin on different lines")
        let lines = placed.fragment.textLineFragments
        #expect(lines.count >= 3, "the fixture paragraph wraps")
        let text = harness.text.storage.string as NSString
        let gammaOffset = text.range(of: "Gamma begins").location - text.range(of: "Alpha is the first").location
        let gammaLine = try #require(lines.firstIndex { NSLocationInRange(gammaOffset, $0.characterRange) })
        #expect(placed.groups.map(\.lineIndex) == [0, gammaLine])
        for group in placed.groups {
            let line = lines[group.lineIndex].typographicBounds
            for rect in group.markerRects {
                #expect(decoration.gutter.contains(rect), "inside the 28pt gutter")
                #expect(rect.maxX <= decoration.column.minX - GutterLayout.textInset, "never over the text")
                #expect(rect.minY >= line.minY && rect.maxY <= line.maxY, "on its sentence's first line")
            }
        }
        // In the text view, the markers are left of every glyph of the paragraph.
        let textMinX = lines.map { harness.inTextView($0.typographicBounds, of: placed.fragment).minX }.min() ?? 0
        for rect in placed.groups.flatMap(\.markerRects) {
            #expect(harness.inTextView(rect, of: placed.fragment).maxX < textMinX)
        }
    }

    @Test func fiveClaimsOnOneSentenceStackThreeThenPlusTwo() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show(fixture.everyMarker)
        harness.text.settle()
        let placed = try #require(harness.groups(at: "One sentence that carries"))
        let group = try #require(placed.groups.first)
        #expect(placed.groups.count == 1)
        #expect(group.markerRects.count == 3)
        #expect(group.hiddenCount == 2)
        #expect(group.items.map(\.overlay.id) == (0 ..< 5).map { "crowd-\($0)" })
        let more = try #require(group.moreRect)
        #expect(more.minX >= placed.decoration.gutter.minX && more.maxX <= placed.decoration.column.minX)
        #expect(more.height > 0 && more.width > 0)
    }

    @Test func blockLevelFindingSitsOnTheBlocksFirstLine() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        let blockID = try #require(fixture.blockIDs["wrapping"])
        let block = try #require(fixture.document.block(id: blockID))
        let whole = RenderOverlay(
            id: "block-finding",
            state: .finding(.medium),
            sourceRange: Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset),
            blockID: blockID,
            basis: .observed
        )
        harness.gutter.show([whole])
        harness.text.settle()
        let placed = try #require(harness.groups(at: "Alpha is the first"))
        #expect(placed.groups.map(\.lineIndex) == [0])
        #expect(placed.groups.first?.items.first?.kind == .finding(.medium))
    }

    // MARK: AI off

    @Test func aiOffDropsSparklePinsAndKeepsDeterministicOnes() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        let overlays = fixture.everyMarker + [fixture.overlay("f-ai", .finding(.low), on: "finding", basis: .hypothesis)]
        harness.gutter.show(overlays)
        harness.gutter.aiEnabled = false
        let shownIDs = Set(harness.reader.overlays.map(\.id))
        #expect(!shownIDs.contains("c-ai"))
        #expect(!shownIDs.contains("f-ai"))
        #expect(!shownIDs.contains("crowd-4"), "the fifth crowded claim is AI-extracted")
        #expect(shownIDs.isSuperset(of: ["c-supported", "c-refuted", "c-contradicted", "f-high", "r-broken"]))
        harness.text.settle()
        let refuted = try #require(harness.groups(at: "Refuted."))
        #expect(refuted.groups.flatMap(\.items).contains { $0.kind == .claim(.refuted) })
        let ai = try #require(harness.groups(at: "AI extracted."))
        #expect(ai.groups.isEmpty, "the sparkle pin is gone")
        harness.gutter.aiEnabled = true
        #expect(harness.reader.overlays.contains { $0.id == "c-ai" })
    }

    // MARK: Claims lens

    @Test func lensTogglesUnderlinesAndTintsWithoutReRendering() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show(fixture.everyMarker)
        let storage = harness.text.storage
        let content = harness.reader.textContentStorage
        let before = NSAttributedString(attributedString: storage)
        let documentID = harness.reader.document?.id
        let blocks = harness.reader.installedBlocks
        let supported = harness.text.range(of: "Supported.").location
        let unsupported = harness.text.range(of: "Unsupported.").location
        #expect(attributes(harness, at: supported)[ClaimsLensStyle.underlineKey] == nil, "default reading has no in-text highlights")
        #expect(attributes(harness, at: supported)[.backgroundColor] == nil)

        harness.gutter.isClaimsLensOn = true
        #expect(harness.reader.overlayStyle is ClaimsLensStyle)
        #expect(attributes(harness, at: supported)[ClaimsLensStyle.underlineKey] as? String == DSClaimState.supported.rawValue)
        #expect(attributes(harness, at: unsupported)[ClaimsLensStyle.underlineKey] as? String == DSClaimState.unsupported.rawValue)
        let tint = attributes(harness, at: supported)[.backgroundColor] as? NSColor
        // The tint is a dynamic colour (lead-27): compare it as drawn, in both appearances.
        for name in [NSAppearance.Name.aqua, .darkAqua] {
            var got: NSColor?, want: NSColor?
            NSAppearance(named: name)!.performAsCurrentDrawingAppearance {
                got = tint?.usingColorSpace(.sRGB)
                want = ClaimsLensStyle.color(.supported).usingColorSpace(.sRGB)?.withAlphaComponent(ClaimsLensStyle.tintAlpha)
            }
            #expect(got != nil && want != nil && got!.isEqual(want!), "tint in \(name.rawValue)")
        }
        #expect((0.06 ... 0.10).contains(ClaimsLensStyle.tintAlpha))
        #expect(ClaimsLensStyle.isDashed(.unsupported) && ClaimsLensStyle.isDashed(.aiUnchecked) && !ClaimsLensStyle.isDashed(.supported))
        #expect(attributes(harness, at: harness.text.range(of: "A finding sits").location)[ClaimsLensStyle.underlineKey] == nil, "findings are not claims")

        harness.gutter.isClaimsLensOn = false
        #expect(attributes(harness, at: supported)[ClaimsLensStyle.underlineKey] == nil)
        #expect(attributes(harness, at: supported)[.backgroundColor] == nil)
        // Nothing was rebuilt or re-installed: the same storage objects, the same text, the same document.
        #expect(harness.text.storage === storage)
        #expect(harness.reader.textContentStorage === content)
        #expect(harness.text.storage.isEqual(to: before))
        #expect(harness.reader.document?.id == documentID)
        #expect(harness.reader.installedBlocks == blocks)
    }

    @Test func lensUnderlineDrawsBelowTheBaseline() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness(appearance: NSAppearance(named: .aqua))
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show([fixture.claim("c-refuted", .refuted, on: "refuted")])
        let fragment = try #require(harness.text.fragment(at: "Refuted."))
        let line = try #require(fragment.textLineFragments.last)
        let text = harness.text.storage.string as NSString
        let local = text.range(of: "Refuted.").location - text.range(of: "Supported. ").location
        let x = line.typographicBounds.minX + line.locationForCharacter(at: local + 2).x
        let y = line.typographicBounds.minY + line.glyphOrigin.y + ClaimsLensStyle.underlineOffset + ClaimsLensStyle.underlineThickness / 2
        // Not scrolled, so text view points are the reader's top-left points (what the bitmap helper reads).
        let inReader = harness.inTextView(CGRect(x: x, y: y, width: 0, height: 0), of: fragment).origin
        let background = ReaderColors.resolved(NSColor.ds.bgReader, in: NSAppearance(named: .aqua) ?? NSAppearance())

        let offRep = try #require(harness.text.bitmap())
        let off = ReaderColors.pixel(offRep, at: inReader, viewSize: harness.reader.bounds.size)
        #expect(ReaderColors.close(off, background, tolerance: 12), "no underline with the lens off: \(off)")
        harness.gutter.isClaimsLensOn = true
        let onRep = try #require(harness.text.bitmap())
        let on = ReaderColors.pixel(onRep, at: inReader, viewSize: harness.reader.bounds.size)
        #expect(!ReaderColors.close(on, background, tolerance: 30), "the act underline is drawn 3pt below the baseline: \(on)")
        #expect(on.0 > on.2, "signal.act is red: \(on)")
    }

    private func attributes(_ harness: GutterHarness, at offset: Int) -> [NSAttributedString.Key: Any] {
        guard let range = harness.reader.textRange(offset ..< offset + 1) else {
            return [:]
        }
        var found: [NSAttributedString.Key: Any] = [:]
        harness.reader.textLayoutManager.enumerateRenderingAttributes(from: range.location, reverse: false) { manager, attributes, run in
            let content = harness.reader.textContentStorage
            let lower = content.offset(from: content.documentRange.location, to: run.location)
            let upper = content.offset(from: content.documentRange.location, to: run.endLocation)
            if lower <= offset, offset < upper {
                found = attributes
                return false
            }
            _ = manager
            return lower <= offset
        }
        return found
    }

    // MARK: Navigation

    @Test func nextAndPreviousPinFollowSourceOrderAndWrap() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        // Shuffled: the pins come back in source order; claims on the same span keep the session's order.
        let crowd = fixture.everyMarker.filter { $0.id.hasPrefix("crowd-") }
        harness.gutter.show(fixture.everyMarker.filter { !$0.id.hasPrefix("crowd-") }.reversed() + crowd)
        let order = harness.gutter.pinsInSourceOrder.map(\.id)
        let expected = ["c-alpha", "c-gamma"] + (0 ..< 5).map { "crowd-\($0)" } +
            ["c-supported", "c-changed", "c-contradicted", "c-unsupported", "c-ai", "c-escalation", "c-refuted", "f-high", "r-broken"]
        #expect(order == expected)
        var visited: [String] = []
        for _ in expected {
            visited.append(harness.gutter.nextPin()?.id ?? "")
        }
        #expect(visited == expected)
        #expect(harness.gutter.nextPin()?.id == "c-alpha", "wraps to the first pin")
        #expect(harness.gutter.previousPin()?.id == "r-broken", "wraps back to the last")
        #expect(harness.gutter.previousPin()?.id == "f-high")
        #expect(harness.gutter.focusedPinID == "f-high")
    }

    @Test func navigationScrollsAFarPinIntoViewAndActivates() async throws {
        let far = [("farClaim", [("far", "The far paragraph makes a claim at the end of the page.")])]
        let fixture = try await GutterFixture.make(fillerParagraphs: 60, trailing: far)
        let harness = GutterHarness(size: CGSize(width: 1000, height: 600))
        defer { harness.close() }
        try harness.install(fixture)
        let claim = fixture.claim("far-claim", .supported, on: "far")
        harness.gutter.show([claim])
        var activated: [(String, GutterBlockRange)] = []
        harness.gutter.onPinActivated = { overlay, block in activated.append((overlay.id, block)) }
        #expect(harness.gutter.nextPin()?.id == "far-claim")
        harness.text.settle()
        let fragment = try #require(harness.text.fragment(at: "The far paragraph"))
        let frame = harness.text.frameInTextView(fragment)
        let visible = harness.reader.scrollView.contentView.bounds
        #expect(visible.minY > 0, "it scrolled")
        #expect(visible.intersects(frame), "the pin's paragraph is on screen")
        #expect(harness.gutter.activateFocusedPin())
        #expect(activated.map(\.0) == ["far-claim"])
        let block = try #require(fixture.document.block(id: fixture.blockIDs["farClaim"] ?? ""))
        #expect(activated.first?.1 == GutterBlockRange(
            blockID: block.id,
            sourceRange: Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset),
            renderedRange: block.renderedRange
        ))
    }

    /// The daemon names a claim's innermost block (a list item's paragraph); the reader has only top-level blocks, so
    /// the pin draws, steps and opens its card in the top-level block that holds its span (m6b-28).
    @Test func aClaimOnAnInnerBlockIDPinsInItsTopLevelBlock() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        var claim = fixture.claim("inner", .unsupported, on: "alpha")
        let top = try #require(fixture.document.block(for: claim))
        claim.blockID = "\(top.id).item-1.p"
        #expect(fixture.document.block(id: claim.blockID ?? "") == nil, "the inner id is not a reader block")
        #expect(fixture.document.block(for: claim)?.id == top.id)
        harness.gutter.show([claim])
        harness.text.settle()
        var activated: [GutterBlockRange] = []
        harness.gutter.onPinActivated = { _, block in activated.append(block) }
        #expect(harness.gutter.nextPin()?.id == "inner")
        #expect(harness.gutter.activateFocusedPin())
        #expect(activated.map(\.blockID) == [top.id])
        let placed = try #require(harness.groups(at: "Alpha is the first"))
        #expect(placed.groups.flatMap(\.shownItems).map(\.overlay.id) == ["inner"], "the pin is laid out in the margin")
    }

    @Test func noPinsMeansNoNavigation() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show([fixture.overlay("hit", .searchHit(current: true), on: "alpha")])
        #expect(harness.gutter.nextPin() == nil)
        #expect(harness.gutter.previousPin() == nil)
        #expect(!harness.gutter.activateFocusedPin())
    }

    // MARK: Hit-testing

    @Test func clickingAPinReportsItsOverlayAndBlock() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show(fixture.everyMarker)
        harness.text.settle()
        let placed = try #require(harness.groups(at: "One sentence that carries"))
        let group = try #require(placed.groups.first)
        let second = harness.inTextView(group.markerRects[1], of: placed.fragment)
        let hit = try #require(harness.gutter.pin(at: CGPoint(x: second.midX, y: second.midY)))
        #expect(hit.overlay.id == "crowd-1")
        #expect(!hit.isMore)
        #expect(hit.block.blockID == fixture.blockIDs["stack"])
        // A few points off the marker vertically still hits it (20pt target).
        #expect(harness.gutter.pin(at: CGPoint(x: second.midX, y: second.midY + 7))?.overlay.id == "crowd-1")
        let more = harness.inTextView(try #require(group.moreRect), of: placed.fragment)
        let moreHit = try #require(harness.gutter.pin(at: CGPoint(x: more.midX, y: more.midY)))
        #expect(moreHit.isMore)
        #expect(moreHit.overlay.id == "crowd-3", "+n opens the first claim it hides")
        // On the text itself, nothing: clicks go to the text view.
        let textPoint = CGPoint(x: placed.decoration.column.minX + 40, y: second.midY)
        #expect(harness.gutter.pin(at: harness.inTextView(CGRect(origin: textPoint, size: .zero), of: placed.fragment).origin) == nil)

        var activated: [String] = []
        harness.gutter.onPinActivated = { overlay, _ in activated.append(overlay.id) }
        harness.gutter.activate(hit)
        #expect(activated == ["crowd-1"])
        #expect(harness.gutter.focusedPinID == "crowd-1")
    }

    @Test func theHitViewTakesClicksOnlyOnPins() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show(fixture.everyMarker)
        harness.text.settle()
        let textView = harness.reader.nsTextView
        let hitView = try #require(textView.subviews.compactMap { $0 as? GutterHitView }.first)
        let placed = try #require(harness.groups(at: "Alpha is the first"))
        let marker = harness.inTextView(try #require(placed.groups.first?.markerRects.first), of: placed.fragment)
        let inScroll = textView.superview.map { textView.convert(CGPoint(x: marker.midX, y: marker.midY), to: $0) } ?? .zero
        #expect(textView.hitTest(inScroll) === hitView)
        let onText = textView.superview.map { textView.convert(CGPoint(x: marker.maxX + 60, y: marker.midY), to: $0) } ?? .zero
        #expect(textView.hitTest(onText) !== hitView)
    }

    // MARK: Staged updates and fades

    /// A clock the test owns: fades read it, so assertions never depend on how long the machine takes.
    private final class TestClock {
        var instant = ContinuousClock.now
        func advance(_ by: Duration) {
            instant += by
        }
    }

    @Test func stagedPinsOnScreenWaitForTheScrollStopAndOffScreenOnesFadeIn() async throws {
        let far = [("farClaim", [("far", "The far paragraph makes a claim at the end of the page.")])]
        let fixture = try await GutterFixture.make(fillerParagraphs: 60, trailing: far)
        let harness = GutterHarness(size: CGSize(width: 1000, height: 600))
        defer { harness.close() }
        try harness.install(fixture)
        let clock = TestClock()
        harness.gutter.now = { clock.instant }
        let base = [fixture.claim("c-alpha", .supported, on: "alpha")]
        harness.gutter.show(base)
        harness.text.settle()
        let onScreen = fixture.claim("c-gamma", .contradicted, on: "gamma")
        let offScreen = fixture.claim("far-claim", .supported, on: "far")
        let changed = fixture.claim("c-alpha", .evidenceChanged, on: "alpha")

        harness.gutter.stage([changed, onScreen, offScreen])
        let ids = harness.reader.overlays.map(\.id)
        #expect(harness.gutter.hasStagedChanges)
        #expect(!ids.contains("c-gamma"), "on screen: waits for the scroll stop")
        #expect(harness.reader.overlays.first { $0.id == "c-alpha" }?.state == .claim(.supported), "an on-screen state change waits too")
        #expect(ids.contains("far-claim"), "off screen: applies now")
        #expect(harness.gutter.isFading("far-claim"))
        #expect(!harness.gutter.isFading("c-gamma"))

        harness.gutter.applyStagedChanges()
        #expect(!harness.gutter.hasStagedChanges)
        #expect(Set(harness.reader.overlays.map(\.id)) == ["c-alpha", "c-gamma", "far-claim"])
        #expect(harness.reader.overlays.first { $0.id == "c-alpha" }?.state == .claim(.evidenceChanged))
        #expect(!harness.gutter.isFading("c-gamma"), "pins applied at the scroll stop appear without a fade")
        clock.advance(ReaderGutter.fadeDuration)
        #expect(!harness.gutter.isFading("far-claim"), "a fade ends after its duration")

        // A removal on screen also waits.
        harness.gutter.stage([offScreen])
        #expect(harness.reader.overlays.contains { $0.id == "c-alpha" })
        harness.gutter.applyStagedChanges()
        #expect(harness.reader.overlays.map(\.id) == ["far-claim"])
    }

    @Test func reduceMotionAppliesOffScreenPinsWithoutAFade() async throws {
        let far = [("farClaim", [("far", "The far paragraph makes a claim at the end of the page.")])]
        let fixture = try await GutterFixture.make(fillerParagraphs: 60, trailing: far)
        let harness = GutterHarness(size: CGSize(width: 1000, height: 600))
        defer { harness.close() }
        try harness.install(fixture)
        harness.reader.dsAppearance = DSAppearance(reduceMotion: true)
        harness.gutter.show([])
        harness.text.settle()
        harness.gutter.stage([fixture.claim("far-claim", .supported, on: "far")])
        #expect(harness.reader.overlays.map(\.id) == ["far-claim"])
        #expect(!harness.gutter.isFading("far-claim"))
    }

    @Test func aFadeRampsOverItsDurationAndRepaintsItsParagraph() async throws {
        let far = [("farClaim", [("far", "The far paragraph makes a claim at the end of the page.")])]
        let fixture = try await GutterFixture.make(fillerParagraphs: 60, trailing: far)
        let harness = GutterHarness(size: CGSize(width: 1000, height: 600))
        defer { harness.close() }
        try harness.install(fixture)
        let clock = TestClock()
        harness.gutter.now = { clock.instant }
        harness.gutter.show([])
        harness.text.settle()
        let farBlock = try #require(fixture.blockIDs["farClaim"])
        harness.gutter.stage([fixture.claim("far-claim", .supported, on: "far")])
        let start = harness.gutter.fadeAlpha("far-claim", blockID: farBlock)
        #expect(start == 0, "drawn at the start of its fade: \(start)")
        clock.advance(ReaderGutter.fadeDuration / 2)
        #expect(harness.gutter.fadeAlpha("far-claim", blockID: farBlock) == 0.5, "halfway through")
        let frame = try #require(harness.gutter.pendingFadeFrame, "a fragment drawn mid-fade asks for another frame")
        await frame.value
        #expect(harness.gutter.lastRepaint == [farBlock], "the frame repaints that paragraph only")
        clock.advance(ReaderGutter.fadeDuration)
        #expect(!harness.gutter.isFading("far-claim"))
        #expect(harness.gutter.fadeAlpha("far-claim", blockID: farBlock) == 1)
        #expect(harness.gutter.pendingFadeFrame == nil, "a finished fade asks for no more frames")
    }

    @Test func theHitViewStaysAboveViewsAddedLater() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show(fixture.everyMarker)
        // A wide block attachment's view is added after attach and overhangs into the gutter.
        let overhang = NSView(frame: harness.reader.nsTextView.bounds)
        harness.reader.nsTextView.addSubview(overhang)
        let hitView = try #require(harness.gutter.hitView)
        #expect(harness.reader.nsTextView.subviews.last === overhang)
        _ = harness.text.bitmap()
        await Task.yield()
        let deadline = ContinuousClock.now + .seconds(30)
        while harness.reader.nsTextView.subviews.last !== hitView, ContinuousClock.now < deadline {
            try await Task.sleep(for: .milliseconds(10))
        }
        #expect(harness.reader.nsTextView.subviews.last === hitView, "the hit view is raised after a draw")
        let fragment = try #require(harness.groups(at: "Alpha is the first"))
        let group = try #require(fragment.groups.first)
        let rect = harness.inTextView(try #require(group.markerRects.first), of: fragment.fragment)
        let point = harness.reader.nsTextView.convert(CGPoint(x: rect.midX, y: rect.midY), to: harness.reader.nsTextView.superview)
        #expect(harness.reader.nsTextView.superview?.hitTest(point) === hitView, "a click on the pin reaches the gutter")
    }

    @Test func focusChangesRepaintOnlyThePinsParagraphs() async throws {
        let fixture = try await GutterFixture.make()
        let harness = GutterHarness()
        defer { harness.close() }
        try harness.install(fixture)
        harness.gutter.show(fixture.everyMarker)
        _ = harness.text.bitmap()
        #expect(harness.gutter.drawCount > 0, "the gutter draws its fragments")
        #expect(harness.gutter.nextPin()?.id == "c-alpha")
        let alpha = harness.text.range(of: "Alpha is the first").location
        let wrapping = try #require(fixture.blockIDs["wrapping"])
        let stack = try #require(fixture.blockIDs["stack"])
        #expect(harness.gutter.lastRepaint == [wrapping])
        #expect(repaintMark(harness, at: alpha) != nil, "through a draw-nothing rendering attribute")
        harness.gutter.nextPin()
        harness.gutter.nextPin()
        #expect(harness.gutter.focusedPinID == "crowd-0")
        #expect(harness.gutter.lastRepaint == [wrapping, stack], "the paragraph that lost the focus and the one that got it")
    }

    private func repaintMark(_ harness: GutterHarness, at offset: Int) -> Int? {
        attributes(harness, at: offset)[ReaderGutter.repaintKey] as? Int
    }
}
