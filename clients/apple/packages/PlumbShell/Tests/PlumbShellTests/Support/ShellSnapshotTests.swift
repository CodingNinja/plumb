import AppKit
import PlumbDesign
@testable import PlumbShell
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// The snapshot path of PlumbShell's tests draws real colours and copy: without Swift Build's compiled asset catalog
/// every `Color.ds.*` is clear and every reference blank (decisions/m7a2-01-shell-swiftbuild.md).
@MainActor
@Suite("Shell snapshot support")
struct ShellSnapshotTests {
    @Test("a DS colour resolves to an opaque colour in light and dark")
    func colourResolves() throws {
        for name in [NSAppearance.Name.aqua, .darkAqua] {
            let appearance = try #require(NSAppearance(named: name))
            var alpha: CGFloat = 0
            appearance.performAsCurrentDrawingAppearance {
                alpha = NSColor(Color.ds.signalAct).usingColorSpace(.sRGB)?.alphaComponent ?? 0
            }
            #expect(alpha > 0.99, "\(name.rawValue)")
        }
    }

    @Test("a hosted view drawn the way assertDSSnapshot draws it is not blank, and differs between light and dark")
    func hostedViewIsNotBlank() throws {
        let light = try render(appearance: .aqua)
        let dark = try render(appearance: .darkAqua)
        #expect(light.alpha > 0.99)
        #expect(dark.alpha > 0.99)
        #expect(light.rgb != dark.rgb, "bg.raised has a light and a dark variant")
    }

    @Test("the Today catalog is compiled into the test bundle")
    func catalogCompiled() {
        #expect(ShellText.isCompiled(table: "Today"))
        #expect(ShellText.isCompiled(table: "Triage"))
    }

    @Test("the fixed clock is fixtures-demo's as_of")
    func fixedClock() {
        #expect(ShellSnapshot.clock.now() == Date(timeIntervalSince1970: 1_792_746_000))
        #expect(ShellSnapshot.now.formatted(.iso8601) == "2026-10-23T09:00:00Z")
    }

    private func render(appearance name: NSAppearance.Name) throws -> (alpha: CGFloat, rgb: [CGFloat]) {
        let appearance = try #require(NSAppearance(named: name))
        let size = CGSize(width: 40, height: 40)
        let view = NSHostingView(rootView: Color.ds.bgRaised.frame(width: size.width, height: size.height))
        let window = NSWindow(
            contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size),
            styleMask: [.borderless],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        view.appearance = appearance
        view.frame = CGRect(origin: .zero, size: size)
        window.contentView = view
        view.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.05))
        let bitmap = try #require(view.bitmapImageRepForCachingDisplay(in: view.bounds))
        view.cacheDisplay(in: view.bounds, to: bitmap)
        window.close()
        let colour = try #require(bitmap.colorAt(x: 20, y: 20)?.usingColorSpace(.sRGB))
        return (colour.alphaComponent, [colour.redComponent, colour.greenComponent, colour.blueComponent])
    }
}
