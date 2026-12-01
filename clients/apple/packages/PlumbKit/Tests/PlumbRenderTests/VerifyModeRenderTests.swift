import AppKit
import Foundation
import PlumbDesign
@testable import PlumbRender
import SwiftUI
import Testing

/// b2-21: renders the Verify mode and Quick verify design mockups (design/verify-mode.md section 14) to PNG, light and
/// dark, for PO review. Writes only when VERIFY_MODE_RENDER_DIR is set (design/Renders/verify-mode/ is git-ignored); no
/// snapshot references are recorded, so this never fails a gate on pixels. Without the variable it only checks that
/// every mockup lays out at its size.
@MainActor
@Suite("Verify mode design renders")
struct VerifyModeRenderTests {
    private enum Mode: String, CaseIterable {
        case light, dark
        var appearance: NSAppearance? { NSAppearance(named: self == .light ? .aqua : .darkAqua) }
    }

    private struct Render {
        let name: String
        let size: CGSize
        let view: AnyView
    }

    private var renders: [Render] {
        let window = CGSize(width: 1504, height: 964)
        return [
            Render(name: "verify-mode-main", size: window, view: AnyView(VerifyModeScreenMock())),
            Render(name: "verify-mode-evidence", size: window, view: AnyView(VerifyModeScreenMock(variant: .evidence))),
            Render(name: "verify-mode-refute", size: window, view: AnyView(VerifyModeScreenMock(variant: .refute))),
            Render(name: "verify-mode-finish", size: window, view: AnyView(VerifyFinishScreenMock())),
            Render(name: "verify-quick", size: CGSize(width: 1344, height: 884), view: AnyView(VerifyQuickScreenMock())),
            Render(name: "verify-mode-states", size: CGSize(width: 1128, height: 780), view: AnyView(VerifyStatesBoardMock())),
        ]
    }

    @Test func everyMockupRenders() throws {
        let directory = ProcessInfo.processInfo.environment["VERIFY_MODE_RENDER_DIR"].map { URL(fileURLWithPath: $0, isDirectory: true) }
        if let directory {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        }
        for render in renders {
            for mode in Mode.allCases {
                let png = try #require(Self.png(of: render.view, size: render.size, appearance: mode.appearance), "\(render.name) did not draw")
                #expect(png.count > 10000, "\(render.name).\(mode.rawValue) looks blank")
                if let directory {
                    try png.write(to: directory.appendingPathComponent("\(render.name).\(mode.rawValue).png"))
                }
            }
        }
    }

    /// Draws `view` in an offscreen window with the appearance and returns PNG data at the window's backing scale.
    private static func png(of view: AnyView, size: CGSize, appearance: NSAppearance?) -> Data? {
        let hosting = NSHostingView(rootView: view
            .frame(width: size.width, height: size.height)
            .environment(\.locale, Locale(identifier: "en_GB"))
            .environment(\.controlActiveState, .key))
        let window = NSWindow(
            contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size),
            styleMask: [.borderless], backing: .buffered, defer: false
        )
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        window.colorSpace = .sRGB
        hosting.appearance = appearance
        hosting.frame = CGRect(origin: .zero, size: size)
        window.contentView = hosting
        defer { window.close() }
        hosting.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.2))
        hosting.layoutSubtreeIfNeeded()
        hosting.displayIfNeeded()
        guard let rep = hosting.bitmapImageRepForCachingDisplay(in: hosting.bounds) else { return nil }
        hosting.cacheDisplay(in: hosting.bounds, to: rep)
        return rep.representation(using: .png, properties: [:])
    }
}
