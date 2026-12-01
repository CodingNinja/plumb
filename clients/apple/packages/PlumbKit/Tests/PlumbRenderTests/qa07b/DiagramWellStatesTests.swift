import AppKit
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// ENG-04, 05, 10, 11, 13: the well says what is happening, fails in plain words, can be reached and copied.
@Suite("Diagram well states", .serialized)
@MainActor
struct DiagramWellStatesTests {
    let rightClick = NSEvent.mouseEvent(with: .rightMouseDown, location: .zero, modifierFlags: [], timestamp: 0, windowNumber: 0, context: nil, eventNumber: 0, clickCount: 1, pressure: 1)!
    let pdf = DiagramFixtures.vectorPDF(size: CGSize(width: 320, height: 72))

    func rendered() -> MermaidWellView {
        let well = MermaidWellView(state: .rendered(pdf: pdf, size: CGSize(width: 320, height: 72)), context: .standard, width: 400)
        well.diagramSource = "flowchart LR\n  A --> B"
        well.diagramLabel = MermaidDescription.label(for: well.diagramSource)
        return well
    }

    func titles(_ menu: NSMenu?) -> [String] { menu?.items.filter { !$0.isSeparatorItem }.map(\.title) ?? [] }

    func progressNote(in well: MermaidWellView) -> NSTextField? {
        well.subviews.compactMap { $0 as? NSTextField }.first { $0.stringValue == "Drawing diagram…" }
    }

    @Test func aDiagramStillBeingDrawnSaysSoAfterAShortWait() async throws {
        let well = MermaidWellView(state: .rendering, context: .standard, width: 400)
        #expect(progressNote(in: well)?.isHidden == true, "a quick draw never flashes a spinner")
        #expect(well.accessibilityLabel() == "Drawing diagram")
        // On a busy machine the timer can run late, so wait for it rather than for a fixed time. The deadline only
        // catches a note that never shows: snapshot suites running in parallel hold the main actor for seconds at a
        // time, and a 10 s wait failed under that load (fp-06e).
        let deadline = ContinuousClock.now + .seconds(30)
        while progressNote(in: well)?.isHidden != false, ContinuousClock.now < deadline { try await Task.sleep(for: .milliseconds(25)) }
        #expect(progressNote(in: well)?.isHidden == false)
        well.state = .rendered(pdf: pdf, size: CGSize(width: 320, height: 72))
        #expect(progressNote(in: well)?.isHidden == true)
    }

    @Test func aDrawnDiagramIsDescribedAndFocusable() {
        let well = rendered()
        #expect(well.accessibilityLabel() == "Flowchart")
        #expect(well.accessibilityHelp() == "Press Return to open it larger.")
        #expect(well.acceptsFirstResponder)
        #expect(well.isAccessibilityElement())
        #expect(well.accessibilityCustomActions()?.map(\.name) == ["Zoom diagram", "Copy Image"])
        var zoomed = 0
        well.onZoom = { zoomed += 1 }
        #expect(well.accessibilityPerformPress())
        #expect(zoomed == 1)
    }

    @Test func aDiagramThatIsNotDrawnCannotTakeFocus() {
        #expect(!MermaidWellView(state: .rendering, context: .standard, width: 400).acceptsFirstResponder)
    }

    @Test func aMistakeInTheDiagramIsAPlainSentenceWithTheRawTextInTheTooltip() {
        let well = MermaidWellView(state: .failed(source: "flowchart LR\n A --> ((", message: "Parse error on line 2: Expecting 'SQE'", canRetry: false), context: .standard, width: 400)
        #expect(well.accessibilityLabel() == "This diagram has a mistake, so it can't be drawn. Its code is shown above as written.")
        #expect(well.toolTip?.contains("Parse error on line 2") == true)
        #expect(!(well.accessibilityLabel() ?? "").contains("Parse error"))
        #expect(!well.subviews.contains { ($0 as? NSButton)?.title == "Try Again" && !$0.isHidden })
    }

    @Test func aRendererFaultOffersTryAgain() {
        let well = MermaidWellView(state: .failed(source: "a --> b", message: "the page did not load: timed out", canRetry: true), context: .standard, width: 400)
        let retry = well.subviews.compactMap { $0 as? NSButton }.first { $0.title == "Try Again" }
        #expect(retry?.isHidden == false)
        #expect(well.accessibilityLabel()?.hasPrefix("Plumb couldn't draw this diagram just now.") == true)
        var retried = 0
        well.onRetry = { retried += 1 }
        retry?.performClick(nil)
        #expect(retried == 1)
        // The retry button makes the well taller than the same failure without it.
        let without = MermaidWellView.size(for: .failed(source: "a --> b", message: "x", canRetry: false), width: 400, context: .standard)
        #expect(well.intrinsicContentSize.height > without.height)
        #expect(titles(well.menu(for: rightClick)) == ["Try Again", "Copy Details"])
    }

    @Test func theContextMenuHasTheCopyAndSaveItems() {
        let well = rendered()
        #expect(titles(well.menu(for: rightClick)) == ["Zoom diagram", "Copy Image", "Save as PDF…", "Copy Diagram Source"])
    }

    @Test func copyImageWritesAPDFAndAPNG() throws {
        let board = NSPasteboard.general
        let saved = SavedPasteboard(board)
        defer { saved.restore() }
        rendered().copyImage()
        #expect(board.data(forType: .pdf) == pdf)
        let png = try #require(board.data(forType: .png))
        #expect(NSBitmapImageRep(data: png)?.pixelsWide == 640)
    }

    @Test func spaceAndReturnOpenTheDiagramLarger() throws {
        let well = rendered()
        var zoomed = 0
        well.onZoom = { zoomed += 1 }
        for key in [" ", "\r"] {
            let event = try #require(NSEvent.keyEvent(
                with: .keyDown, location: .zero, modifierFlags: [], timestamp: 0, windowNumber: 0, context: nil,
                characters: key, charactersIgnoringModifiers: key, isARepeat: false, keyCode: 0
            ))
            well.keyDown(with: event)
        }
        #expect(zoomed == 2)
    }

    @Test func theBorderIsOnlyForIncreaseContrast() throws {
        let aqua = try #require(NSAppearance(named: .aqua))
        #expect(ReaderWellBorder.isOn(for: aqua, override: true))
        #expect(!ReaderWellBorder.isOn(for: aqua, override: false))
    }
}

/// Renders of the new states (recorded for this task only), four modes each.
@Suite("Diagram well renders", .serialized)
@MainActor
struct DiagramWellRenderTests {
    @Test func aFailureThatCanBeTriedAgainInFourModes() {
        let state = MermaidWellState.failed(source: "flowchart LR\n  A --> B", message: "the page did not load: timed out", canRetry: true)
        let size = MermaidWellView.size(for: state, width: 400, context: .standard)
        assertDSSnapshot(of: { _ in
            MermaidWellView(state: state, context: .standard, width: 400)
        }, named: "well-retry", size: size)
    }

    @Test func aWellWithIncreasedContrastHasABorderInFourModes() {
        let pdf = DiagramFixtures.vectorPDF(size: CGSize(width: 320, height: 72))
        assertDSSnapshot(of: { _ in
            let well = MermaidWellView(state: .rendered(pdf: pdf, size: CGSize(width: 320, height: 72)), context: .standard, width: 400)
            well.contrastOverride = true
            return well
        }, named: "well-bordered", size: CGSize(width: 400, height: 104))
    }
}
