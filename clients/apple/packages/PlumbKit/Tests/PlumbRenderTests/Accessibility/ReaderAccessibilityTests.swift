import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// A document with headings, claims, findings and living references in a known order.
@MainActor
struct AccessibilityFixture {
    var document: RenderDocument
    var spans: [String: SourceRange]
    var blockForSpan: [String: String]

    static func make() async throws -> AccessibilityFixture {
        var tree = SyntheticTree()
        var blocks: [RenderBlock] = []
        var spans: [String: SourceRange] = [:]
        var blockForSpan: [String: String] = [:]
        func add(_ sentences: [(String, String)]) {
            let block = tree.paragraph { t in
                sentences.map { key, text in
                    let inline = t.text(text)
                    spans[key] = inline.range
                    return inline
                }
            }
            for (key, _) in sentences {
                blockForSpan[key] = block.id
            }
            blocks.append(block)
        }
        blocks.append(tree.heading(1, "Overview", anchor: "overview"))
        add([("first", "The first claim is about the broadcast trim. ")])
        add([("second", "A second claim comes from the model. ")])
        blocks.append(tree.heading(2, "Details", anchor: "details"))
        add([("finding", "A finding sits in this paragraph. ")])
        let paragraph = tree.paragraph { t in
            [t.link("the gone page", target: "docs/gone.md", status: .missingFile), t.text(" and "), t.link("the live page", target: "docs/live.md", status: .ok)]
        }
        blocks.append(paragraph)
        add([("last", "The last claim closes the page.")])
        let document = try await RenderService().build(firstPage: tree.page(blocks, anchors: [
            RenderAnchor(slug: "overview", blockID: blocks[0].id, source: .heading),
            RenderAnchor(slug: "details", blockID: blocks[3].id, source: .heading),
        ]), context: .standard, extensions: .core)
        return AccessibilityFixture(document: document, spans: spans, blockForSpan: blockForSpan)
    }

    func overlay(_ id: String, _ state: RenderOverlay.State, on key: String, basis: DSBasis = .observed, label: String? = nil) -> RenderOverlay {
        let span = spans[key]!
        return RenderOverlay(id: id, state: state, sourceRange: Int(span.startOffset) ..< Int(span.endOffset), blockID: blockForSpan[key], basis: basis, label: label)
    }

    /// Given out of order on purpose: the rotors sort into source order.
    var overlays: [RenderOverlay] {
        [
            overlay("c-last", .claim(.contradicted), on: "last"),
            overlay("f-1", .finding(.high), on: "finding", label: "Two sources disagree"),
            overlay("c-second", .claim(.aiUnchecked), on: "second", basis: .hypothesis),
            overlay("c-first", .claim(.evidenceChanged), on: "first", label: "trim_broadcast.cpp changed in abc1234"),
        ]
    }
}

@MainActor
@Suite("Reader accessibility model")
struct ReaderAccessibilityModelTests {
    @Test func headingsFollowTheDocument() async throws {
        let fixture = try await AccessibilityFixture.make()
        let headings = ReaderAccessibilityModel.headings(in: fixture.document)
        #expect(headings.map(\.label) == ["Overview", "Details"])
        #expect(headings.map(\.renderedRange.lowerBound) == headings.map(\.renderedRange.lowerBound).sorted())
    }

    @Test func claimsAndFindingsComeInSourceOrder() async throws {
        let fixture = try await AccessibilityFixture.make()
        let claims = ReaderAccessibilityModel.entries(.claims, document: fixture.document, overlays: fixture.overlays, aiEnabled: true)
        #expect(claims.map(\.id) == ["c-first", "c-second", "c-last"])
        let findings = ReaderAccessibilityModel.entries(.findings, document: fixture.document, overlays: fixture.overlays, aiEnabled: true)
        #expect(findings.map(\.id) == ["f-1"])
        #expect(claims.map(\.renderedRange.lowerBound) == claims.map(\.renderedRange.lowerBound).sorted())
    }

    @Test func aiOffLeavesHypothesesOutOfTheRotors() async throws {
        let fixture = try await AccessibilityFixture.make()
        let off = ReaderAccessibilityModel.entries(.claims, document: fixture.document, overlays: fixture.overlays, aiEnabled: false)
        #expect(off.map(\.id) == ["c-first", "c-last"])
        var hypothesisFinding = fixture.overlay("f-ai", .finding(.low), on: "finding", basis: .hypothesis)
        hypothesisFinding.label = "guess"
        let findings = ReaderAccessibilityModel.entries(.findings, document: fixture.document, overlays: fixture.overlays + [hypothesisFinding], aiEnabled: false)
        #expect(findings.map(\.id) == ["f-1"])
    }

    @Test func brokenReferencesAreFindings() async throws {
        let fixture = try await AccessibilityFixture.make()
        let broken = RenderOverlay(id: "r-1", state: .reference(.broken), sourceRange: 0 ..< 1, blockID: fixture.document.blocks[4].id, basis: .observed)
        let findings = ReaderAccessibilityModel.entries(.findings, document: fixture.document, overlays: fixture.overlays + [broken], aiEnabled: true)
        #expect(findings.map(\.id) == ["f-1", "r-1"] || findings.map(\.id) == ["r-1", "f-1"])
        #expect(findings.first { $0.id == "r-1" }?.label.contains("Thing to check") == true)
    }

    @Test func everyMarkerStateHasASpokenLabelWithItsReason() throws {
        let states: [GutterMarkerKind] = DSClaimState.allCases.map { .claim($0) } + DSSeverity.allCases.map { .finding($0) } + [.brokenReference]
        for marker in states {
            let overlay = RenderOverlay(id: "x", state: .claim(.supported), sourceRange: 0 ..< 1, basis: .observed, label: "because of the commit")
            let label = ReaderAccessibilityModel.markerLabel(marker, overlay: overlay)
            #expect(label.hasSuffix("because of the commit"), "\(marker)")
            #expect(!label.hasPrefix("because"), "state first: \(marker)")
            #expect(!ReaderAccessibilityModel.shortLabel(marker).isEmpty)
            #expect(ReaderAccessibilityModel.shortLabel(marker) != "short.claim", "\(marker) has a catalogue entry")
        }
        let distinct = Set(DSClaimState.allCases.map { ReaderAccessibilityModel.shortLabel(.claim($0)) })
        #expect(distinct.count == DSClaimState.allCases.count)
    }

    @Test func hypothesisMarkersSaySoAndPositionIsSpoken() {
        let overlay = RenderOverlay(id: "a", state: .claim(.aiUnchecked), sourceRange: 0 ..< 1, basis: .hypothesis)
        let label = ReaderAccessibilityModel.markerLabel(.claim(.aiUnchecked), overlay: overlay, position: 2, of: 5)
        #expect(label.contains("AI hypothesis, not verified"))
        #expect(label.hasSuffix("2 of 5"))
    }

    @Test func livingReferencesAnnounceTheirTarget() async throws {
        let fixture = try await AccessibilityFixture.make()
        let references = ReaderAccessibilityModel.references(in: fixture.document)
        #expect(references.map { ReaderAccessibilityModel.referenceLabel($0.target) } == ["missing reference: docs/gone.md", "link to docs/live.md"])
        let broken = LinkTarget(kind: .link, rawTarget: "", resolution: LinkResolution(status: .missingFile))
        #expect(ReaderAccessibilityModel.referenceLabel(broken) == "missing reference")
    }

    @Test func keyboardOrderIsBannerHeaderTextPins() {
        #expect(ReaderAccessibility.focusOrder == [.banner, .header, .text, .pins])
        #expect(ReaderFocusRegion.banner.next() == .header)
        #expect(ReaderFocusRegion.pins.next() == nil)
        #expect(ReaderFocusRegion.text.previous() == .header)
    }

    @Test func rotorStepsForwardBackwardAndFilters() {
        let entries = (0 ..< 4).map { ReaderRotorEntry(kind: .claims, label: "Claim \($0)", renderedRange: $0 * 10 ..< $0 * 10 + 5, id: "c\($0)") }
        #expect(ReaderAccessibility.step(entries, from: nil, forward: true, filter: nil)?.id == "c0")
        #expect(ReaderAccessibility.step(entries, from: nil, forward: false, filter: nil)?.id == "c3")
        #expect(ReaderAccessibility.step(entries, from: 10, forward: true, filter: nil)?.id == "c2")
        #expect(ReaderAccessibility.step(entries, from: 10, forward: false, filter: nil)?.id == "c0")
        #expect(ReaderAccessibility.step(entries, from: 30, forward: true, filter: nil) == nil)
        #expect(ReaderAccessibility.step(entries, from: 0, forward: true, filter: "claim 3")?.id == "c3")
    }
}

@MainActor
@Suite("Reader accessibility in the view")
struct ReaderAccessibilityViewTests {
    private func make(_ fixture: AccessibilityFixture) throws -> (harness: GutterHarness, access: ReaderAccessibility) {
        let harness = GutterHarness()
        try harness.text.install(fixture.document)
        let access = ReaderAccessibility(reader: harness.reader, gutter: harness.gutter)
        harness.gutter.show(fixture.overlays)
        harness.text.settle()
        return (harness, access)
    }

    @Test func rotorsAreNamedAndReturnTextRanges() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        let rotors = harness.reader.nsTextView.accessibilityCustomRotors()
        let ours = rotors.suffix(7)
        #expect(ours.map(\.label) == ["Headings", "Claims", "Things to check", "Links", "Code Blocks", "Tables", "Diagrams"])
        let claims = try #require(ours.first { $0.label == "Claims" })
        let search = NSAccessibilityCustomRotor.SearchParameters()
        search.searchDirection = .next
        let first = try #require(claims.itemSearchDelegate?.rotor(claims, resultFor: search))
        #expect(first.targetElement === harness.reader.nsTextView)
        #expect(first.targetRange.length > 0)
        let expected = access.entries(.claims)
        #expect(first.targetRange.location == expected[0].renderedRange.lowerBound)
        let following = NSAccessibilityCustomRotor.SearchParameters()
        following.searchDirection = .next
        following.currentItem = first
        let second = try #require(claims.itemSearchDelegate?.rotor(claims, resultFor: following))
        #expect(second.targetRange.location == expected[1].renderedRange.lowerBound)
        let text = harness.reader.nsTextView.string as NSString
        #expect(text.substring(with: first.targetRange).hasPrefix("The first claim"))
    }

    @Test func linksAreLinksForVoiceOverWithTheirOwnRotor() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        let entries = access.entries(.links)
        #expect(entries.map(\.label) == ["missing reference: docs/gone.md", "link to docs/live.md"])
        let references = access.markerElements().filter { $0.overlay == nil }
        #expect(references.count == 2)
        #expect(references.allSatisfy { $0.accessibilityRole() == .link })
        let rotor = try #require(harness.reader.nsTextView.accessibilityCustomRotors().first { $0.label == "Links" })
        let search = NSAccessibilityCustomRotor.SearchParameters()
        search.searchDirection = .next
        let first = try #require(rotor.itemSearchDelegate?.rotor(rotor, resultFor: search))
        #expect(first.targetRange.location == entries[0].renderedRange.lowerBound)
    }

    @Test func pressingALinkElementFollowsIt() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        var followed: [ReaderLinkAction] = []
        harness.reader.onLinkActivated = { followed.append($0.action) }
        let live = try #require(access.markerElements().last { $0.overlay == nil })
        #expect(live.accessibilityPerformPress())
        #expect(followed.count == 1)
    }

    @Test func headingsRotorLandsOnHeadings() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, _) = try make(fixture)
        defer { harness.close() }
        let headings = try #require(harness.reader.nsTextView.accessibilityCustomRotors().first { $0.label == "Headings" })
        let search = NSAccessibilityCustomRotor.SearchParameters()
        search.searchDirection = .previous
        let last = try #require(headings.itemSearchDelegate?.rotor(headings, resultFor: search))
        let text = harness.reader.nsTextView.string as NSString
        #expect(text.substring(with: last.targetRange).hasPrefix("Details"))
    }

    @Test func aiOffDropsTheHypothesisFromRotorsAndElements() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        #expect(access.entries(.claims).count == 3)
        harness.gutter.aiEnabled = false
        #expect(access.entries(.claims).map(\.id) == ["c-first", "c-last"])
        #expect(access.markerElements().filter { $0.overlay != nil }.map { $0.overlay?.id } == ["c-first", "f-1", "c-last"])
    }

    @Test func markerElementsAreChildrenWithLabelsAndFrames() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        let children = try #require(access.container.accessibilityChildren() as? [ReaderMarkerElement])
        let markers = children.filter { $0.overlay != nil }
        #expect(markers.map { $0.overlay?.id } == ["c-first", "c-second", "f-1", "c-last"])
        #expect(markers[0].accessibilityLabel()?.hasPrefix("Claim: Evidence changed. trim_broadcast.cpp changed in abc1234") == true)
        #expect(markers[1].accessibilityLabel()?.contains("AI hypothesis, not verified") == true)
        #expect(markers[2].accessibilityLabel()?.hasPrefix("Thing to check:") == true)
        let frames = markers.map { $0.accessibilityFrameInParentSpace() }
        #expect(frames.allSatisfy { $0.height > 0 && $0.width == harness.reader.columnLayout.gutterWidth })
        #expect(frames.map(\.minY) == frames.map(\.minY).sorted())
        let references = children.filter { $0.overlay == nil }
        #expect(references.map { $0.accessibilityLabel() } == ["missing reference: docs/gone.md", "link to docs/live.md"])
        #expect(harness.reader.subviews.last === access.container)
        #expect(children.firstIndex { $0.overlay == nil }! > children.lastIndex { $0.overlay != nil }!, "pins come before references")
        #expect(access.container.hitTest(CGPoint(x: 5, y: 5)) == nil)
    }

    @Test func differentiateWithoutColorAddsTextLabels() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        access.differentiateWithoutColorOverride = false
        #expect(access.markerElements().first?.accessibilityTitle() == nil)
        access.differentiateWithoutColorOverride = true
        let first = try #require(access.markerElements().first)
        #expect(first.accessibilityTitle() == "Changed")
        #expect(first.accessibilityLabel()?.hasPrefix("Changed. Claim:") == true)
    }

    @Test func pressingAMarkerActivatesThePin() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        var activated: String?
        harness.gutter.onPinActivated = { overlay, _ in activated = overlay.id }
        let element = try #require(access.element(forOverlay: "f-1"))
        #expect(element.accessibilityPerformPress())
        #expect(activated == "f-1")
    }

    @Test func pinKeysMoveTheGutterAndKeepElementIdentity() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        let first = access.nextPin()
        #expect(first?.id == "c-first")
        #expect(harness.gutter.focusedPinID == "c-first")
        let before = access.element(forOverlay: "c-first")
        #expect(access.nextPin()?.id == "c-second")
        #expect(access.previousPin()?.id == "c-first")
        #expect(access.element(forOverlay: "c-first") === before)
    }

    @Test func theReaderExposesTheMarkerGroupAfterItsText() async throws {
        let fixture = try await AccessibilityFixture.make()
        let (harness, access) = try make(fixture)
        defer { harness.close() }
        let children = (harness.reader.accessibilityChildren() ?? []).map { $0 as AnyObject }
        let scroll = try #require(children.firstIndex { $0 === harness.reader.scrollView })
        let group = try #require(children.firstIndex { $0 === access.container })
        #expect(scroll < group, "text, then pins")
    }
}
