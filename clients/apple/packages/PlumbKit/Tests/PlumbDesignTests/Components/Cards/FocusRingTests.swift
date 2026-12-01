import AppKit
@testable import PlumbDesign
import SwiftUI
import Testing

/// V5: does the custom ring appear when the card really has keyboard focus, and where? Hosts the card in a key window,
/// focuses it through `@FocusState`, and samples the pixels where the ring must be (3pt, from 2pt outside the card).
@Suite("Focus ring (V5)")
@MainActor
struct FocusRingTests {
    private struct Harness: View {
        @FocusState private var focused: Bool

        var body: some View {
            KnowledgeCard(
                KnowledgeCardModel(title: "T", summary: "S", intentTitle: "Architecture", family: .reference, symbol: .architecture)
            )
            .focused($focused)
            .padding(24)
            .frame(width: 320, height: 200)
            .background(Color.white)
            .onAppear { focused = true }
        }
    }

    private func settle() {
        for _ in 0 ..< 20 { RunLoop.main.run(until: Date().addingTimeInterval(0.05)) }
    }

    private func capture(_ host: NSView) throws -> NSBitmapImageRep {
        let rep = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
        host.cacheDisplay(in: host.bounds, to: rep)
        return rep
    }

    /// A pixel is "ring blue" when it is clearly more blue than red.
    private func isAccent(_ rep: NSBitmapImageRep, x: Int, y: Int) -> Bool {
        let scale = Double(rep.pixelsWide) / 320
        guard let color = rep.colorAt(x: Int(Double(x) * scale), y: Int(Double(y) * scale))?.usingColorSpace(.deviceRGB) else { return false }
        return color.blueComponent - color.redComponent > 0.2
    }

    @Test func ringAppearsWhileFocusedAndGoesWhenFocusLeaves() throws {
        let host = NSHostingView(rootView: Harness())
        host.frame = NSRect(x: 0, y: 0, width: 320, height: 200)
        let window = NSWindow(contentRect: host.frame, styleMask: [.titled], backing: .buffered, defer: false)
        window.appearance = NSAppearance(named: .aqua)
        window.contentView = host
        window.makeKeyAndOrderFront(nil)
        settle()
        // The card's left edge is at x = 24; the ring covers 2...5pt outside it (x = 19...22) and leaves the 2pt gap clear.
        let focused = try capture(host)
        #expect(isAccent(focused, x: 20, y: 100))
        #expect(!isAccent(focused, x: 23, y: 100))
        window.makeFirstResponder(nil)
        settle()
        #expect(!isAccent(try capture(host), x: 20, y: 100))
        window.orderOut(nil)
    }
}
