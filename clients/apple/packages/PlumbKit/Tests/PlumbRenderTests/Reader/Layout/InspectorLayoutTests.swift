import AppKit
import PlumbDesign
@testable import PlumbRender
import SwiftUI
import Testing

/// The inspector never asks for more width than its column gives: the tab switcher used to need about 360 pt while
/// the column is 320 pt, which pushed every value past the window's right edge. Since b2-40 the switcher is a row of
/// icon buttons (as Xcode's inspector), so there is no AppKit control to measure: the test lays the switcher out at
/// its ideal width and at the column's width and checks that every tab fits.
@MainActor
@Suite("Inspector layout")
struct InspectorLayoutTests {
    private func picker() -> some View {
        InspectorTabPicker(selection: .constant(.about)).padding(DS.Space.m)
    }

    /// The width the tab switcher needs when nothing constrains it (its ideal width).
    private func neededWidth() -> CGFloat {
        let host = NSHostingView(rootView: picker().fixedSize())
        host.layoutSubtreeIfNeeded()
        return host.fittingSize.width
    }

    /// The width the switcher takes when the column offers `width`, laid out in a real window.
    private func laidOutWidth(in width: CGFloat) async throws -> CGFloat {
        let host = NSHostingView(rootView: picker().frame(width: width, height: 80))
        let window = NSWindow(contentRect: CGRect(x: -10000, y: -10000, width: width, height: 80), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.contentView = host
        window.orderBack(nil)
        defer { window.close() }
        try await Task.sleep(for: .milliseconds(200))
        host.layoutSubtreeIfNeeded()
        return host.fittingSize.width
    }

    @Test func theSwitcherShowsEveryTab() {
        #expect(InspectorTab.allCases.count == 5, "About, Links, History, Things to check, Verification")
        #expect(neededWidth() > 5 * 28, "the five tab icons take room")
    }

    @Test func theTabSwitcherFitsTheMinimumInspectorColumn() async throws {
        let width: CGFloat = 320
        let needed = neededWidth()
        #expect(needed <= width, "the tab switcher needs \(needed) pt in a \(width) pt column")
        let laidOut = try await laidOutWidth(in: width)
        #expect(laidOut <= width + 0.5, "the tab switcher spans \(laidOut) pt in a \(width) pt column")
    }

    @Test func theTabSwitcherFitsTheWidestColumnToo() async throws {
        let width: CGFloat = 420
        #expect(try await laidOutWidth(in: width) <= width + 0.5)
    }

    @Test func theTabSwitcherFitsANarrowerColumn() async throws {
        let width: CGFloat = 260
        let needed = neededWidth()
        #expect(needed <= width, "the tab switcher needs \(needed) pt in a \(width) pt column")
        #expect(try await laidOutWidth(in: width) <= width + 0.5)
    }
}
