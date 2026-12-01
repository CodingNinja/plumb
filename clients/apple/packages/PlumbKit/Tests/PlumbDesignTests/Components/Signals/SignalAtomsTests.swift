import AppKit
@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

@Suite("Signal atoms: models and geometry")
@MainActor
struct SignalAtomsTests {
    @Test func freshnessBandsFollowTheScoreThresholds() {
        #expect(DSFreshnessBand(score: 70) == .fresh)
        #expect(DSFreshnessBand(score: 69) == .drifting)
        #expect(DSFreshnessBand(score: 40) == .drifting)
        #expect(DSFreshnessBand(score: 39) == .stale)
        #expect(DSFreshnessBand.allCases.map(\.word) == ["Up to date", "May be out of date", "Needs a look", "Not checked yet", "Kept as a record"])
    }

    @Test func spokenLabelsCarryStateNumberAndReason() {
        #expect(DSFreshnessBand.drifting.spokenLabel(reason: "3 of 8 dependencies changed since verified.", score: 42)
            == "May be out of date. Score 42 of 100. 3 of 8 dependencies changed since verified.")
        #expect(DSFreshnessBand.unknown.spokenLabel() == "Not checked yet")
        #expect(DSSeverity.critical.spokenLabel(reason: "Secret in a doc") == "Fix now. Secret in a doc")
        #expect(DSValidity.unknown.spokenLabel() == "Not checked yet")
        #expect(DSClaimState.refuted.spokenLabel(reason: "Refuted by Dana on 3 Nov") == "Claim: Refuted. Refuted by Dana on 3 Nov")
        #expect(FindingDot.spokenLabel(.high, reason: "Broken anchor") == "Thing to check: Fix soon. Broken anchor")
        #expect(EvidenceChip.spokenLabel(kind: .file, text: "Sources/App.swift:42", changedSinceVerification: true)
            == "Evidence: File Sources/App.swift:42. Changed since verified")
        #expect(ClaimMarkerStack.spokenLabel([.supported, .refuted]) == "2 claims. Supported, Refuted")
    }

    @Test func everyStateHasItsOwnWordAndSymbol() {
        #expect(Set(DSClaimState.allCases.map(\.word)).count == 7)
        #expect(Set(DSValidity.allCases.map(\.word)).count == 4)
        #expect(DSValidity.verifiedCurrent.symbol?.name == "checkmark.seal.fill")
        #expect(DSValidity.drifted.symbol?.name == "checkmark.seal")
        #expect(DSValidity.evidenceBroken.symbol?.name == "xmark.seal")
        #expect(DSValidity.suspectedInaccurate.symbol?.name == "seal")
        #expect(DSValidity.unknown.symbol == nil)
        #expect(DSFreshnessBand.drifting.symbol.name == "circle.lefthalf.filled")
        #expect(DSFreshnessBand.unknown.symbol.name == "circle.dashed")
        #expect(DSFreshnessBand.exempt.symbol.name == "clock.arrow.circlepath")
    }

    @Test func claimMarkerGrammar() {
        let all = DSClaimState.allCases
        #expect(all.count == 7)
        func summary(_ state: DSClaimState) -> [String] {
            SignalArt.shapes(for: state).map { "\($0.fill.map { "fill:\($0)" } ?? "")\($0.stroke.map { "stroke:\($0)" } ?? "")" }
        }
        #expect(summary(.supported) == ["fill:ok"])
        #expect(summary(.evidenceChanged) == ["fill:watch", "stroke:watch"])
        #expect(summary(.contradicted) == ["stroke:act", "stroke:act"])
        #expect(summary(.unsupported) == ["stroke:tertiary"])
        #expect(summary(.aiUnchecked) == ["stroke:tertiary", "stroke:tertiary", "fill:tertiary"], "a neutral ring with a question mark, not the AI sparkle")
        #expect(summary(.certaintyEscalation) == ["stroke:watch"])
        #expect(summary(.refuted) == ["stroke:act"])
        // Unsupported is the only dashed one; refuted is a 1pt outline, never a fill.
        #expect(all.filter { SignalArt.shapes(for: $0).contains { !$0.dash.isEmpty } } == [.unsupported])
        let refuted = SignalArt.shapes(for: .refuted)[0]
        #expect(refuted.lineWidth == 1 && refuted.fill == nil)
        #expect(SignalArt.shapes(for: .refuted, increaseContrast: true)[0].lineWidth == 1.5)
        for state in all {
            for shape in SignalArt.shapes(for: state) {
                let box = shape.path.boundingBoxOfPath
                #expect(box.minX >= -0.001 && box.minY >= -0.001 && box.maxX <= SignalArt.side + 0.001 && box.maxY <= SignalArt.side + 0.001)
            }
        }
    }

    @Test func findingDotShapeIsSeverity() {
        let boxes = DSSeverity.allCases.map { SignalArt.shapes(for: $0)[0].path.boundingBoxOfPath }
        #expect(boxes.allSatisfy { $0.width <= SignalArt.side && $0.height <= SignalArt.side })
        #expect(DSSeverity.allCases.map(\.tone) == [.urgent, .act, .watch, .low, .tertiary])
        #expect(DSSeverity.low.symbol.name == "exclamationmark.circle.fill")
        #expect(SignalArt.shapes(for: .info)[0].stroke == .tertiary)
    }

    @Test func markerStackShowsThreeThenMore() {
        #expect(ClaimMarkerStack.split(count: 0) == (0, 0))
        #expect(ClaimMarkerStack.split(count: 3) == (3, 0))
        #expect(ClaimMarkerStack.split(count: 4) == (3, 1))
        #expect(ClaimMarkerStack.split(count: 9) == (3, 6))
        #expect(SignalText.more(6) == "+6")
    }

    @Test func ringFillsOnceAndDrawsTheFinalValueUnderReduceMotion() {
        #expect(FreshnessRing.fillAnimation(reduceMotion: true) == nil)
        #expect(FreshnessRing.fillAnimation(reduceMotion: false) == DS.Motion.ringFill)
        #expect(FreshnessRing.fraction(band: .fresh, score: 85) == 0.85)
        #expect(FreshnessRing.fraction(band: .stale, score: 120) == 1)
        #expect(FreshnessRing.fraction(band: .unknown, score: 50) == 0)
        #expect(FreshnessRing.fraction(band: .exempt, score: nil) == 0)
        #expect(FreshnessRing.Size.allCases.map(\.side) == [16, 28, 56])
        #expect(FreshnessDot.hitSide == 20)
    }

    @Test func textKitImagesAreEightPointsAndFollowTheAppearance() throws {
        let light = try #require(NSAppearance(named: .aqua))
        let dark = try #require(NSAppearance(named: .darkAqua))
        for state in DSClaimState.allCases {
            let image = ClaimMarker.image(state, appearance: light, reason: "Why")
            #expect(image.size == NSSize(width: 8, height: 8))
            #expect(image.isTemplate == false)
            #expect(image.accessibilityDescription == state.spokenLabel(reason: "Why"))
        }
        for severity in DSSeverity.allCases {
            #expect(FindingDot.image(severity, appearance: light).size == NSSize(width: 8, height: 8))
        }
        let supportedLight = pixel(ClaimMarker.image(.supported, appearance: light))
        let supportedDark = pixel(ClaimMarker.image(.supported, appearance: dark))
        #expect(supportedLight != supportedDark)
        #expect(supportedLight.alpha > 0.9)
    }

    private func pixel(_ image: NSImage) -> (red: CGFloat, green: CGFloat, blue: CGFloat, alpha: CGFloat) {
        let scale = 4
        let rep = NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: 8 * scale, pixelsHigh: 8 * scale, bitsPerSample: 8, samplesPerPixel: 4,
            hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0
        )!
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
        image.draw(in: NSRect(x: 0, y: 0, width: 8 * scale, height: 8 * scale))
        NSGraphicsContext.restoreGraphicsState()
        let color = rep.colorAt(x: 4 * scale, y: 4 * scale)!.usingColorSpace(.deviceRGB)!
        return (color.redComponent, color.greenComponent, color.blueComponent, color.alphaComponent)
    }
}

@Suite("Signal atoms: snapshots")
@MainActor
struct SignalAtomSnapshotTests {
    private func sheet(_ rows: [AnyView]) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            ForEach(Array(rows.enumerated()), id: \.offset) { $0.element }
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Color.ds.bgReader)
    }

    @Test func freshnessDotsAndRings() {
        let view = sheet([
            AnyView(HStack { ForEach(DSFreshnessBand.allCases, id: \.self) { FreshnessDot($0) } }),
            AnyView(HStack { ForEach(DSFreshnessBand.allCases, id: \.self) { FreshnessRing($0, size: .small, score: scoreFor($0), animatesOnAppear: false) } }),
            AnyView(HStack { ForEach(DSFreshnessBand.allCases, id: \.self) { FreshnessRing($0, size: .medium, score: scoreFor($0), animatesOnAppear: false) } }),
            AnyView(HStack { ForEach(DSFreshnessBand.allCases, id: \.self) { FreshnessRing($0, size: .large, score: scoreFor($0), animatesOnAppear: false) } }),
        ])
        assertDSSnapshot(of: view, named: "freshness", size: CGSize(width: 340, height: 220))
    }

    private func scoreFor(_ band: DSFreshnessBand) -> Int? {
        switch band {
        case .fresh: 88
        case .drifting: 55
        case .stale: 22
        case .unknown, .exempt: nil
        }
    }

    @Test func severityAndFindingDots() {
        let view = sheet([
            AnyView(HStack(spacing: DS.Space.m) { ForEach(DSSeverity.allCases, id: \.self) { SeverityGlyph($0) } }),
            AnyView(HStack(spacing: DS.Space.m) { ForEach(DSSeverity.allCases, id: \.self) { FindingDot($0) } }),
        ])
        assertDSSnapshot(of: view, named: "severity", size: CGSize(width: 160, height: 64))
    }

    @Test func validityMarks() {
        let view = sheet([
            AnyView(HStack(spacing: DS.Space.l) { ForEach(DSValidity.allCases, id: \.self) { ValidityMark($0) } }),
            AnyView(ValidityMark(.suspectedInaccurate, signalIsAI: true)),
        ])
        assertDSSnapshot(of: view, named: "validity", size: CGSize(width: 300, height: 80))
    }

    @Test func evidenceChips() {
        let view = sheet([
            AnyView(EvidenceChip(.file, text: "Sources/App.swift:42") {}),
            AnyView(EvidenceChip(.symbol, text: "Reader.layout()", changedSinceVerification: true) {}),
            AnyView(EvidenceChip(.commit, text: "a83f21d") {}),
        ])
        assertDSSnapshot(of: view, named: "evidence", size: CGSize(width: 200, height: 120))
    }

    @Test func claimMarkersAndStacks() {
        let view = sheet([
            AnyView(HStack(spacing: DS.Space.m) { ForEach(DSClaimState.allCases, id: \.self) { ClaimMarker($0) } }),
            AnyView(ClaimMarkerStack([.supported, .evidenceChanged])),
            AnyView(ClaimMarkerStack([.supported, .contradicted, .aiUnchecked, .refuted, .unsupported])),
        ])
        assertDSSnapshot(of: view, named: "claims", size: CGSize(width: 160, height: 100))
    }

    @Test func textKitImagesMatchTheViews() {
        assertDSSnapshot(
            of: { mode in ImageStrip(appearance: mode.appearance) },
            named: "textkit-images", size: CGSize(width: 140, height: 40)
        )
    }
}

/// The NSImage renderers drawn at 2x so the reference shows the same shapes the views draw.
private final class ImageStrip: NSView {
    let appearanceUsed: NSAppearance

    init(appearance: NSAppearance) {
        appearanceUsed = appearance
        super.init(frame: .zero)
    }

    @available(*, unavailable) required init?(coder: NSCoder) { nil }

    override func draw(_ dirtyRect: NSRect) {
        DSPlatformColor.ds.bgReader.setFill()
        dirtyRect.fill()
        var x: CGFloat = 8
        for state in DSClaimState.allCases {
            ClaimMarker.image(state, appearance: appearanceUsed).draw(in: NSRect(x: x, y: 8, width: 16, height: 16))
            x += 18
        }
        x = 8
        for severity in DSSeverity.allCases {
            FindingDot.image(severity, appearance: appearanceUsed).draw(in: NSRect(x: x, y: 24, width: 16, height: 16))
            x += 18
        }
    }
}
