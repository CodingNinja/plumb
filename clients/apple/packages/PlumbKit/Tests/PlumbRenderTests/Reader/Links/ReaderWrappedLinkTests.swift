import AppKit
import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// A real, styled paragraph (RenderService, not a hand-built run) with a code-span link that wraps over two lines and a
/// plain link: the text of ~/www/telltale notes/frame-backlog.md.
@MainActor
@Suite("Wrapped links")
struct ReaderWrappedLinkTests {
    static let codePath = "spec/messages/can_p/head-group.yaml"

    private func document() async throws -> RenderDocument {
        var tree = SyntheticTree()
        let paragraph = tree.paragraph { t in
            [
                t.text("Landed in "),
                t.code(Self.codePath, mention: LinkResolution(status: .ok, path: Self.codePath)),
                t.text(" 2026-11-25 (H3): cmd 0x69-0x6D, 0x6E-0x74, 0x66, 0x67, 0x3B (CAN-P), the short 0x60, then see "),
                t.link("the calibration notes", target: "docs/calibration.md", status: .ok),
                t.text(" for the rest."),
            ]
        }
        let page = tree.page([paragraph])
        return try await RenderService().build(firstPage: page, context: .standard, extensions: .core)
    }

    private func harness() async throws -> TextKitHarness {
        let harness = TextKitHarness(size: CGSize(width: 420, height: 260))
        try harness.install(await document())
        harness.window.orderFront(nil)
        return harness
    }

    @Test func aWrappedLinkHasOneTightRectPerLineAndNoneOnPlainText() async throws {
        let harness = try await harness()
        defer { harness.close() }
        let reader = harness.reader
        let installed = try #require(reader.document)
        let hit = try #require(PeekHit.at(renderedOffset: harness.range(of: Self.codePath).location + 3, in: installed))
        let rects = reader.linkGlyphRuns(of: hit.range).map(\.rect)
        #expect(rects.count == 2, "the code span wraps onto a second line: \(rects)")
        // Each rect is one line: same height, stacked, inside the column.
        #expect(rects[1].minY > rects[0].maxY - 1)
        let whole = reader.nsTextView.bounds
        for rect in rects { #expect(whole.contains(rect)) }
        // Tight: no taller than the text of its own line (a line fragment is taller than its glyphs).
        for rect in rects { #expect(rect.height < 24, "\(rect)") }
        // The glyph run of the first line starts where the first character is drawn.
        let first = try #require(reader.viewRect(of: NSRange(location: hit.range.lowerBound, length: 1)))
        #expect(abs(rects[0].minX - first.minX) < 2)
        #expect(abs(rects[0].midY - first.midY) < 6, "the rect sits on the glyphs, not above them: \(rects[0]) vs \(first)")
    }

    @Test func hoverIsAnUnderlineOnTheLinksRunsAndNothingElse() async throws {
        let harness = try await harness()
        defer { harness.close() }
        let reader = harness.reader
        let code = harness.range(of: Self.codePath)
        let rect = try #require(reader.viewRect(of: NSRange(location: code.location + 2, length: 1)))
        func underline(at offset: Int) throws -> Int? {
            var runs: [(range: Range<Int>, style: Int?)] = []
            reader.textLayoutManager.enumerateRenderingAttributes(from: reader.textLayoutManager.documentRange.location, reverse: false) { _, attributes, range in
                runs.append((reader.offset(of: range.location) ..< reader.offset(of: range.endLocation), attributes[.underlineStyle] as? Int))
                return true
            }
            return runs.first { $0.range.contains(offset) }?.style
        }
        #expect(try underline(at: code.location + 1) == nil)
        reader.updateHoveredLink(atViewPoint: NSPoint(x: rect.midX, y: rect.midY))
        #expect(try underline(at: code.location + 1) == NSUnderlineStyle.single.rawValue, "on the first line")
        #expect(try underline(at: code.location + code.length - 2) == NSUnderlineStyle.single.rawValue, "and on the wrapped line")
        #expect(try underline(at: code.location - 3) == nil, "not on the text around it")
        reader.updateHoveredLink(atViewPoint: nil)
        #expect(try underline(at: code.location + 1) == nil, "gone when the pointer leaves")
    }

    @Test func theCursorIsThePointingHandOverALinkAndTheTextCursorOtherwise() async throws {
        let harness = try await harness()
        defer { harness.close() }
        let reader = harness.reader
        func center(of text: String, offset: Int = 2) throws -> NSPoint {
            let rect = try #require(reader.viewRect(of: NSRange(location: harness.range(of: text).location + offset, length: 1)))
            return NSPoint(x: rect.midX, y: rect.midY)
        }
        #expect(try reader.cursor(atViewPoint: center(of: Self.codePath)) == .pointingHand, "a code-span link")
        #expect(try reader.cursor(atViewPoint: center(of: Self.codePath, offset: 33)) == .pointingHand, "its wrapped line")
        #expect(try reader.cursor(atViewPoint: center(of: "the calibration notes")) == .pointingHand, "a plain link")
        #expect(try reader.cursor(atViewPoint: center(of: "Landed", offset: 1)) == .iBeam, "plain text")
        #expect(reader.cursor(atViewPoint: NSPoint(x: 5, y: 240)) == .iBeam, "empty margin")
    }

    @Test(arguments: [NSAppearance.Name.aqua, .darkAqua])
    func hoverAndFocusRenderOnRealStyledText(name: NSAppearance.Name) async throws {
        let harness = try await harness()
        defer { harness.close() }
        let appearance = try #require(NSAppearance(named: name))
        harness.window.appearance = appearance
        harness.reader.appearance = appearance
        let reader = harness.reader
        let code = harness.range(of: Self.codePath)
        let view = reader.nsTextView
        let rect = try #require(reader.viewRect(of: NSRange(location: code.location + 2, length: 1)))
        reader.updateHoveredLink(atViewPoint: NSPoint(x: rect.midX, y: rect.midY))
        #expect(reader.hoveredLink != nil)
        harness.settle()
        let label = name == .aqua ? "light" : "dark"
        try render(view, as: "wrapped-link-hover-\(label)")
        reader.updateHoveredLink(atViewPoint: nil)
        reader.setFocusedLink(reader.hoveredLink)
        #expect(reader.moveLinkFocus(forward: true))
        harness.settle()
        try render(view, as: "wrapped-link-focus-\(label)")
        #expect(reader.moveLinkFocus(forward: true))
        harness.settle()
        try render(view, as: "plain-link-focus-\(label)")
    }

    private func render(_ view: NSView, as name: String) throws {
        guard let bitmap = view.bitmapImageRepForCachingDisplay(in: view.visibleRect) else { Issue.record("no bitmap"); return }
        view.cacheDisplay(in: view.visibleRect, to: bitmap)
        if let directory = ProcessInfo.processInfo.environment["PLUMB_RENDER_DIR"], let png = bitmap.representation(using: .png, properties: [:]) {
            try FileManager.default.createDirectory(atPath: directory, withIntermediateDirectories: true)
            try png.write(to: URL(fileURLWithPath: directory).appendingPathComponent("\(name).png"))
        }
    }
}
