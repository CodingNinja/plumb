import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// The code card and its hover controls inside the reader view.
@MainActor
@Suite("Code in the reader")
struct CodeReaderTests {
    nonisolated static let size = CGSize(width: 960, height: 700)
    static var aqua: NSAppearance? { NSAppearance(named: .aqua) }

    @MainActor
    struct Scene {
        var rig: CodeRig
        var harness: TextKitHarness
        var presenter: CodeBlockPresenter
        var copies: CopyBox

        /// bg.sunken as the bitmap path draws it (made once: a swatch is a window).
        let sunken: (Int, Int, Int)

        func frame(of text: String) -> CGRect {
            harness.fragment(at: text).map(harness.frameInTextView) ?? .zero
        }

        func pixel(_ bitmap: NSBitmapImageRep, x: CGFloat, y: CGFloat) -> (Int, Int, Int) {
            ReaderColors.pixel(bitmap, at: CGPoint(x: x, y: y), viewSize: CodeReaderTests.size)
        }

        func isSunken(_ bitmap: NSBitmapImageRep, x: CGFloat, y: CGFloat) -> Bool {
            ReaderColors.close(pixel(bitmap, x: x, y: y), sunken, tolerance: 4)
        }
    }

    static func scene(_ fixture: CodeFixtures.Fixture = CodeFixtures.swift, context: RenderContext = .standard) async throws -> Scene {
        let rig = try await CodeRig.make(fixture, context: context)
        let harness = TextKitHarness(size: size, extensions: rig.extensions, appearance: aqua)
        let copies = CopyBox()
        let presenter = rig.support.attach(to: harness.reader) { copies.copied.append($0) }
        try harness.install(rig.document, context: context)
        let appearance = try #require(aqua)
        let sunken = try #require(ColorSwatch.drawn(NSColor.ds.bgSunken, appearance: appearance))
        return Scene(rig: rig, harness: harness, presenter: presenter, copies: copies, sunken: sunken)
    }

    @Test func theCardIsBgSunkenAcrossTheWideMeasureAndOnlyBehindTheCode() async throws {
        let scene = try await Self.scene()
        defer { scene.harness.close() }
        let bitmap = try #require(scene.harness.bitmap())
        let layout = scene.harness.reader.columnLayout
        let middle = scene.frame(of: "let limit")
        let intro = scene.frame(of: "Before the code.")
        let outro = scene.frame(of: "After the code.")
        // Behind the text, in the 16pt padding left of it, and out at the wide measure's edges.
        #expect(scene.isSunken(bitmap, x: layout.columnMinX + 200, y: middle.midY - 6))
        #expect(scene.isSunken(bitmap, x: layout.columnMinX - 10, y: middle.midY))
        #expect(scene.isSunken(bitmap, x: layout.wideMinX + 2, y: middle.midY))
        #expect(scene.isSunken(bitmap, x: layout.wideMinX + layout.wideMeasure - 3, y: middle.midY))
        #expect(!scene.isSunken(bitmap, x: layout.wideMinX - 4, y: middle.midY))
        #expect(!scene.isSunken(bitmap, x: layout.columnMinX + 100, y: intro.midY))
        #expect(!scene.isSunken(bitmap, x: layout.columnMinX + 100, y: outro.midY))
    }

    @Test func theCardIsOneSurfaceAcrossLinesWithRoundedEnds() async throws {
        let scene = try await Self.scene()
        defer { scene.harness.close() }
        let bitmap = try #require(scene.harness.bitmap())
        let layout = scene.harness.reader.columnLayout
        let first = scene.frame(of: "// Trim")
        let last = scene.frame(of: "}\n")
        let x = layout.wideMinX
        // The first and last lines carry the 14pt padding inside the card.
        #expect(scene.isSunken(bitmap, x: layout.columnMinX + 300, y: first.minY + 3))
        #expect(scene.isSunken(bitmap, x: layout.columnMinX + 300, y: last.maxY - 14 - 3))
        // The corners are rounded: the extreme corner pixel is the page, the edge one line down is the card.
        #expect(!scene.isSunken(bitmap, x: x + 1, y: first.minY + 1))
        #expect(!scene.isSunken(bitmap, x: x + 1, y: last.maxY - 14 - 2))
        #expect(scene.isSunken(bitmap, x: x + 1, y: first.maxY + 5))
        // No seam between lines: a column of pixels through every line boundary is the card.
        var y = first.minY + 4
        while y < last.maxY - 18 {
            #expect(scene.isSunken(bitmap, x: layout.columnMinX + 330, y: y), "y \(y)")
            y += 1
        }
        // The 14pt block gap below the card shows the page again.
        #expect(!scene.isSunken(bitmap, x: layout.columnMinX + 300, y: last.maxY - 4))
    }

    @Test func lineNumbersAppearOnEveryLineOnlyWhileAClaimPointsIn() async throws {
        let scene = try await Self.scene()
        defer { scene.harness.close() }
        let layout = scene.harness.reader.columnLayout
        func inkInGutter(of text: String) throws -> Int {
            let bitmap = try #require(scene.harness.bitmap())
            let frame = scene.frame(of: text)
            var ink = 0
            for y in Int(frame.minY) + 4 ..< Int(frame.maxY) - 2 {
                for x in Int(layout.columnMinX) - 24 ..< Int(layout.columnMinX) - 8 where !scene.isSunken(bitmap, x: CGFloat(x), y: CGFloat(y)) {
                    ink += 1
                }
            }
            return ink
        }
        #expect(try inkInGutter(of: "let limit") == 0)
        scene.harness.reader.setOverlays([scene.rig.claim])
        scene.presenter.overlaysChanged()
        // A claim on the block numbers all its lines, not only the lines it covers.
        for line in ["// Trim", "func trim", "let limit", "return \"ok\"", "}\n"] {
            #expect(try inkInGutter(of: line) > 8, "line \(line)")
        }
        scene.harness.reader.setOverlays([])
        scene.presenter.overlaysChanged()
        #expect(try inkInGutter(of: "let limit") == 0)
        scene.harness.reader.setOverlays([RenderOverlay(id: "hit", state: .searchHit(current: true), sourceRange: 0 ..< 3, blockID: scene.rig.codeID, basis: .observed)])
        scene.presenter.overlaysChanged()
        #expect(try inkInGutter(of: "let limit") == 0, "a search hit never shows line numbers")
    }

    @Test func theCopyButtonFollowsThePointerAndCopiesTheExactSource() async throws {
        let scene = try await Self.scene()
        defer { scene.harness.close() }
        let presenter = scene.presenter
        #expect(presenter.button.isHidden)
        let layout = scene.harness.reader.columnLayout
        let line = scene.frame(of: "let limit")
        presenter.hover(at: CGPoint(x: layout.columnMinX + 40, y: line.midY))
        #expect(!presenter.button.isHidden)
        #expect(presenter.hoveredBlockID == scene.rig.codeID)
        // At the card's top right, left of the language label, inside the card.
        let top = scene.frame(of: "// Trim")
        let card = layout.wideMinX + layout.wideMeasure
        #expect(presenter.button.frame.maxX < card && presenter.button.frame.minX > card - 120)
        #expect(presenter.button.frame.minY >= top.minY && presenter.button.frame.maxY <= top.minY + 40)
        presenter.copyClicked()
        #expect(scene.copies.copied == [CodeFixtures.swift.text + "\n"])
        presenter.hover(at: CGPoint(x: layout.columnMinX + 40, y: scene.frame(of: "Before the code.").midY))
        #expect(presenter.button.isHidden && presenter.hoveredBlockID == nil)
        #expect(presenter.button.accessibilityLabel() == "Copy code")
    }

    @Test func theLanguageLabelIsDrawnTopRightAndOnlyWhenThereIsALanguage() async throws {
        let withLabel = try await Self.scene()
        defer { withLabel.harness.close() }
        let layout = withLabel.harness.reader.columnLayout
        func labelInk(_ scene: Scene) throws -> Int {
            let bitmap = try #require(scene.harness.bitmap())
            let top = scene.frame(of: "FROB").minY.isZero ? scene.frame(of: "// Trim") : scene.frame(of: "FROB")
            var ink = 0
            for y in Int(top.minY) + 4 ..< Int(top.minY) + 18 {
                for x in Int(layout.wideMinX + layout.wideMeasure) - 80 ..< Int(layout.wideMinX + layout.wideMeasure) - 10 where !scene.isSunken(bitmap, x: CGFloat(x), y: CGFloat(y)) {
                    ink += 1
                }
            }
            return ink
        }
        #expect(try labelInk(withLabel) > 10)
        let bare = try await Self.scene(CodeFixtures.Fixture(language: "", text: "FROB the widget\nmore", tokens: []))
        defer { bare.harness.close() }
        #expect(try labelInk(bare) == 0)
    }

    @Test func selectionAndFindSeeTheCodeAsText() async throws {
        let scene = try await Self.scene()
        defer { scene.harness.close() }
        let storage = scene.harness.storage.string
        #expect(storage.contains("let limit = 42\n    return \"ok\".count + limit\n}\n"))
        #expect(storage.contains("func trim(_ id: String) -> Int {"))
    }

    // MARK: Wrap, scroll and format (lead-70)

    /// A compact JSON object far wider than the column.
    static let wide = CodeFixtures.Fixture(
        language: "json",
        text: "{" + (1 ... 30).map { "\"key\($0)\":\"value-\($0)\"" }.joined(separator: ",") + "}",
        tokens: []
    )

    @Test func wrappedLinesBreakOnlyWhereTheRulesAllow() async throws {
        let scene = try await Self.scene(Self.wide, context: RenderContext(wrapCode: true, codeFormat: [CodeRig.codeID(Self.wide): false]))
        defer { scene.harness.close() }
        let fragment = try #require(scene.harness.fragment(at: "{\"key1\""))
        let lines = fragment.textLineFragments
        #expect(lines.count > 2, "the line is wider than the column and wraps")
        let allowed = CodeWrap.breakOffsets(in: Self.wide.text)
        let shown = Array(fragment.textElement.map { ($0 as? NSTextParagraph)?.attributedString.string ?? "" }?.utf16 ?? "".utf16)
        for line in lines.dropFirst() {
            // Offsets in the source text: the invisible markers before the line start do not count.
            let start = line.characterRange.location
            let markers = shown[..<start].filter { $0 == 0x200B }.count
            #expect(allowed.contains(start - markers), "a wrapped line starts at source offset \(start - markers)")
        }
        // The continuation lines hang under the first line's indent plus two columns.
        let hang = try #require(lines.last).typographicBounds.minX
        #expect(hang > 10 && hang < 20, "two columns of SF Mono 13")
    }

    @Test func aTokenWiderThanTheColumnStillLaysOutAndTerminates() async throws {
        let token = CodeFixtures.Fixture(language: "sh", text: "echo " + String(repeating: "x", count: 400) + " done", tokens: [])
        let scene = try await Self.scene(token, context: RenderContext(wrapCode: true))
        defer { scene.harness.close() }
        let fragment = try #require(scene.harness.fragment(at: "echo"))
        #expect(fragment.textLineFragments.count >= 2)
        let covered = fragment.textLineFragments.reduce(0) { $0 + $1.characterRange.length }
        #expect(covered == fragment.textLineFragments.first?.attributedString.length)
    }

    @Test func aNoWrapLineScrollsThroughTheCardAndClampsAtBothEnds() async throws {
        let scene = try await Self.scene(Self.wide, context: RenderContext(wrapCode: false, codeFormat: [CodeRig.codeID(Self.wide): false]))
        defer { scene.harness.close() }
        let fragment = try #require(scene.harness.fragment(at: "{\"key1\"") as? ReaderLayoutFragment)
        #expect(fragment.textLineFragments.count == 1, "one line, however long")
        let layout = scene.harness.reader.columnLayout
        let decoration = CodeBackgroundDecoration(catalog: scene.rig.support.catalog)
        func window() -> DecorationTextWindow? {
            decoration.textWindow(for: fragment.decorationFragment(info: fragment.info, layout: layout))
        }
        let first = try #require(window())
        #expect(first.offset == 0)
        // The window is the card's inner width: the 16pt padding each side of the card.
        #expect(first.clip.width < layout.wideMeasure && first.clip.width > layout.measure - 40)
        let id = scene.rig.codeID
        scene.rig.support.catalog.setScroll(200, for: id)
        #expect(try #require(window()).offset == 200)
        scene.rig.support.catalog.setScroll(1e6, for: id)
        let end = try #require(window())
        let width = try #require(scene.rig.support.catalog.info(for: id)?.contentWidth)
        #expect(abs(end.clip.maxX - (width - end.offset)) < 0.001, "the end of the line meets the card's inner edge")
        scene.rig.support.catalog.setScroll(-50, for: id)
        #expect(try #require(window()).offset == 0)
        // Short code does not scroll at all.
        let short = try await Self.scene()
        defer { short.harness.close() }
        let shortFragment = try #require(short.harness.fragment(at: "func trim") as? ReaderLayoutFragment)
        #expect(CodeBackgroundDecoration(catalog: short.rig.support.catalog).textWindow(for: shortFragment.decorationFragment(info: shortFragment.info, layout: short.harness.reader.columnLayout)) == nil)
    }

    @Test func aSidewaysScrollMovesOnlyTheBlockAndStopsAtTheEnds() async throws {
        let scene = try await Self.scene(Self.wide, context: RenderContext(wrapCode: false, codeFormat: [CodeRig.codeID(Self.wide): false]))
        defer { scene.harness.close() }
        let id = scene.rig.codeID
        let catalog = scene.rig.support.catalog
        scene.presenter.moveScroll(of: id, by: 120, max: 500)
        #expect(catalog.scroll(for: id) == 120)
        scene.presenter.moveScroll(of: id, by: 1000, max: 500)
        #expect(catalog.scroll(for: id) == 500)
        scene.presenter.moveScroll(of: id, by: -9000, max: 500)
        #expect(catalog.scroll(for: id) == 0)
    }

    @Test func theFormatSwitchAndCopyFormattedAppearOnlyForFormattedJSON() async throws {
        let fixture = CodeFixtures.Fixture(language: "json", text: "{\"a\":1,\"b\":[1,2]}", tokens: [])
        let scene = try await Self.scene(fixture)
        defer { scene.harness.close() }
        let presenter = scene.presenter
        var actions: [CodeAction] = []
        presenter.onAction = { actions.append($0) }
        let layout = scene.harness.reader.columnLayout
        presenter.hover(at: CGPoint(x: layout.columnMinX + 40, y: scene.frame(of: "\"a\"").midY))
        #expect(!presenter.formatSwitch.isHidden && presenter.formatSwitch.selectedSegment == 1)
        #expect(!presenter.copyFormattedButton.isHidden)
        #expect(presenter.formatSwitch.frame.maxX < layout.wideMinX + layout.wideMeasure)
        // Copy gives the text as written; Copy formatted gives the pretty-printed text.
        presenter.copyClicked()
        presenter.copyFormattedClicked()
        #expect(scene.copies.copied == ["{\"a\":1,\"b\":[1,2]}\n", "{\n  \"a\": 1,\n  \"b\": [\n    1,\n    2\n  ]\n}\n"])
        presenter.formatSwitch.selectedSegment = 0
        presenter.formatSwitch.sendAction(presenter.formatSwitch.action, to: presenter.formatSwitch.target)
        #expect(actions == [.setFormatted(blockID: scene.rig.codeID, formatted: false)])
        // As written: the switch stays (it can go back), Copy formatted goes.
        let written = try await Self.scene(fixture, context: RenderContext(codeFormat: [scene.rig.codeID: false]))
        defer { written.harness.close() }
        written.presenter.hover(at: CGPoint(x: layout.columnMinX + 40, y: written.frame(of: "{\"a\"").midY))
        #expect(!written.presenter.formatSwitch.isHidden && written.presenter.formatSwitch.selectedSegment == 0)
        #expect(written.presenter.copyFormattedButton.isHidden)
        // A swift block has neither.
        let plain = try await Self.scene()
        defer { plain.harness.close() }
        plain.presenter.hover(at: CGPoint(x: layout.columnMinX + 40, y: plain.frame(of: "let limit").midY))
        #expect(plain.presenter.formatSwitch.isHidden && plain.presenter.copyFormattedButton.isHidden)
    }

    @Test func theContextMenuHasCopyFormatAndWrapEntries() async throws {
        let fixture = CodeFixtures.Fixture(language: "json", text: "{\"a\":1}", tokens: [])
        let scene = try await Self.scene(fixture)
        defer { scene.harness.close() }
        var actions: [CodeAction] = []
        scene.presenter.onAction = { actions.append($0) }
        let items = scene.presenter.menuItems(forBlockID: scene.rig.codeID)
        #expect(items.map(\.title) == ["Copy Code", "Show As Written", "Copy formatted", "Wrap Lines"])
        #expect(items.last?.state == .off)
        for name in ["Show As Written", "Wrap Lines"] {
            let item = try #require(items.first { $0.title == name })
            _ = item.target?.perform(item.action, with: item)
        }
        #expect(actions == [.setFormatted(blockID: scene.rig.codeID, formatted: false), .setWrap(true)])
        let swift = try await Self.scene()
        defer { swift.harness.close() }
        #expect(swift.presenter.menuItems(forBlockID: swift.rig.codeID).map(\.title) == ["Copy Code", "Wrap Lines"])
    }

    @Test func theFormattedViewShowsNoLineNumbersEvenWithAClaim() async throws {
        let fixture = CodeFixtures.Fixture(language: "json", text: "{\"a\":1,\"b\":2}", tokens: [])
        let probe = try await CodeRig.make(fixture)
        // A claim points in, but the reader chose Formatted: the lines are not the original lines.
        let scene = try await Self.scene(fixture, context: RenderContext(codeFormat: [probe.codeID: true]))
        defer { scene.harness.close() }
        scene.harness.reader.setOverlays([scene.rig.claim])
        scene.presenter.overlaysChanged()
        let layout = scene.harness.reader.columnLayout
        let bitmap = try #require(scene.harness.bitmap())
        let frame = scene.frame(of: "\"a\"")
        var ink = 0
        for y in Int(frame.minY) + 4 ..< Int(frame.maxY) - 2 {
            for x in Int(layout.columnMinX) - 24 ..< Int(layout.columnMinX) - 8 where !scene.isSunken(bitmap, x: CGFloat(x), y: CGFloat(y)) {
                ink += 1
            }
        }
        #expect(ink == 0)
    }
}
