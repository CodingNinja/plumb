import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// ENG-05, 10, 11, 18 for formulas.
@Suite("Math blocks", .serialized)
@MainActor
struct MathBlockTests {
    let rightClick = NSEvent.mouseEvent(with: .rightMouseDown, location: .zero, modifierFlags: [], timestamp: 0, windowNumber: 0, context: nil, eventNumber: 0, clickCount: 1, pressure: 1)!

    func view(_ tex: String, width: CGFloat = 840) -> (NSView, AttachmentDescriptor) {
        var tree = SyntheticTree()
        let block = tree.mathBlock(tex)
        let descriptor = AttachmentDescriptor(kind: .math, id: block.id, placement: .block, source: .block(block), sizeHint: CGSize(width: width, height: 40))
        return (MathAttachmentProvider().makeView(for: descriptor, context: .standard), descriptor)
    }

    func titles(_ view: NSView) -> [String] { view.menu(for: rightClick)?.items.map(\.title) ?? [] }

    @Test func aFormulaIsReadAsWordsNotBackslashes() {
        let (formula, _) = view(#"\frac{a}{b}"#)
        #expect(formula.accessibilityLabel() == "Equation: a over b")
        #expect(formula.isAccessibilityElement())
    }

    @Test func aBrokenFormulaGivesAPlainSentenceAndKeepsTheRawTextInTheTooltip() {
        let (broken, _) = view(MathFixtures.broken)
        #expect(broken.accessibilityLabel() == "This formula has a mistake, so it can't be set. Its TeX is shown as written.")
        let tip = broken.toolTip ?? ""
        #expect(tip.hasPrefix("This formula has a mistake"))
        #expect(tip.contains("What the maths tool said:"))
        #expect(titles(broken) == ["Copy TeX Source"])
    }

    @Test func aFormulaOffersCopyTeXCopyImageAndSave() {
        let (formula, _) = view(#"x^2"#)
        #expect(titles(formula) == ["Copy TeX Source", "Copy Image", "Save as PDF…"])
        let board = NSPasteboard.general
        let saved = SavedPasteboard(board)
        defer { saved.restore() }
        let item = formula.menu(for: rightClick)?.items.first
        _ = item?.target?.perform(item?.action, with: nil)
        #expect(board.string(forType: .string) == "x^2")
    }

    @Test func aFormulaWiderThanThePageFadesInsteadOfBeingCutSilently() {
        let wide = (1 ... 60).map { "x_{\($0)}" }.joined(separator: " + ")
        var tree = SyntheticTree()
        let block = tree.mathBlock(wide)
        let descriptor = AttachmentDescriptor(kind: .math, id: block.id, placement: .block, source: .block(block), sizeHint: CGSize(width: 400, height: 40))
        let layout = MathLayout(attachment: descriptor, width: 400, context: .standard)
        #expect(layout?.overflows == true)
        let small = view("x", width: 400).1
        #expect(MathLayout(attachment: small, width: 400, context: .standard)?.overflows == false)
        let shown = MathAttachmentProvider().makeView(for: descriptor, context: .standard)
        #expect(shown.toolTip?.contains("wider than the page") == true)
    }

    @Test func theFormulaCacheDropsTheOldestNotEverything() {
        let limit = MathTypesetter.cacheLimit
        _ = MathTypesetter.measure(tex: "keep_me", size: 15, inline: true)
        for index in 0 ..< limit + 40 {
            _ = MathTypesetter.measure(tex: "x_{\(index)}", size: 15, inline: true)
            if index % 50 == 0 { _ = MathTypesetter.measure(tex: "keep_me", size: 15, inline: true) }
        }
        #expect(MathTypesetter.cachedCount <= limit)
        #expect(MathTypesetter.cachedCount > limit / 2, "an LRU keeps most formulas when it is full")
    }

    @Test func oneStyleSheetServesEveryFormulaOfAContext() {
        #expect(MathTypesetter.sheet(for: .standard) === MathTypesetter.sheet(for: .standard))
    }
}
