import AppKit
@testable import PlumbShell
import SwiftUI
import Testing

/// The lens capsules fit the room they have (stk-03): at full width every capsule shows its symbol and name; narrower,
/// the capsules get smaller, then drop their symbols (the names stay, ui-01); narrower still, they wrap onto another
/// line. Nothing is cut off at the pane's edge.
@Suite("Category bar: fits its room")
struct CategoryBarFitTests {
    private static let items = [
        CategoryItem(id: "all", title: "All", symbol: "signpost.right.and.left"),
        CategoryItem(id: "accepted", title: "Accepted", symbol: "checkmark.circle"),
        CategoryItem(id: "discussion", title: "Under discussion", symbol: "bubble.left.and.bubble.right"),
        CategoryItem(id: "possible", title: "Possible", symbol: "questionmark.circle"),
        CategoryItem(id: "replaced", title: "Replaced", symbol: "arrow.triangle.swap"),
    ]

    @Test("the flow layout keeps every capsule inside the width, in order, moving to a new line only when one is full")
    func flow() {
        let sizes = [CGSize(width: 40, height: 20), CGSize(width: 60, height: 20), CGSize(width: 90, height: 20), CGSize(width: 50, height: 20)]
        let wide = CategoryFlow.frames(sizes: sizes, width: 1000, spacing: 8)
        #expect(Set(wide.map(\.minY)) == [0])
        let narrow = CategoryFlow.frames(sizes: sizes, width: 130, spacing: 8)
        #expect(narrow.allSatisfy { $0.maxX <= 130 })
        #expect(narrow.map(\.minY) == [0, 0, 28, 28] || narrow.map(\.minY) == [0, 0, 28, 56])
        #expect(zip(narrow, narrow.dropFirst()).allSatisfy { $0.minY < $1.minY || $0.maxX <= $1.minX })
        // One capsule wider than the room gets a line of its own rather than vanishing.
        let tiny = CategoryFlow.frames(sizes: sizes, width: 50, spacing: 8)
        #expect(tiny.count == sizes.count && Set(tiny.map(\.minY)).count == sizes.count)
    }

    /// Pictures of the bar at four widths, for a person to look at. Runs only with PLUMB_RENDER_LENSES set to a folder.
    @MainActor @Test("render the lens header at four widths (280 is the narrowest list pane), light and dark")
    func render() async {
        guard let out = ProcessInfo.processInfo.environment["PLUMB_RENDER_LENSES"] else { return }
        for width in [1000, 560, 400, 280] {
            for (name, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
                let file = URL(fileURLWithPath: out).appending(path: "lenses-\(width).\(name).png")
                await snap(file, appearance, CGSize(width: CGFloat(width), height: 220)) {
                    LensHeader(title: "Decisions", subtitle: "6 decisions", items: Self.items, selection: .constant("all"), horizontalPadding: 16) {
                        Button {} label: { Label("Unstack", systemImage: "square.stack") }
                        Button {} label: { Label("Filter", systemImage: "line.3.horizontal.decrease.circle") }
                        Button {} label: { Label("More", systemImage: "ellipsis.circle") }
                    }
                    .frame(maxHeight: .infinity, alignment: .top)
                }
            }
        }
    }

    @MainActor private func snap(_ file: URL, _ appearanceName: NSAppearance.Name, _ size: CGSize, @ViewBuilder _ content: () -> some View) async {
        let appearance = NSAppearance(named: appearanceName)
        let host = NSHostingView(rootView: content().frame(width: size.width, height: size.height).background(Color(nsColor: .windowBackgroundColor)))
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        host.appearance = appearance
        host.frame = CGRect(origin: .zero, size: size)
        window.contentView = host
        window.orderFrontRegardless()
        for _ in 0 ..< 20 {
            try? await Task.sleep(for: .milliseconds(25))
            host.layoutSubtreeIfNeeded()
            host.displayIfNeeded()
        }
        defer { window.close() }
        guard let rep = host.bitmapImageRepForCachingDisplay(in: host.bounds) else { return }
        host.cacheDisplay(in: host.bounds, to: rep)
        try? FileManager.default.createDirectory(at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
        try? rep.representation(using: .png, properties: [:])?.write(to: file)
    }
}
