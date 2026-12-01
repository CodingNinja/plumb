import AppKit
import SwiftUI
import Testing
@testable import Plumb

/// The reading column keeps the window's full height beside the Thread: an HSplitView alone sizes each pane to its
/// content and centres it, which showed a band in the middle of the window.
@MainActor
@Suite("Reader split layout")
struct ReaderSplitLayoutTests {
    /// The panes are measured through their frames: the split's panes are the NSSplitView's subviews.
    private func paneFrames(threadShown: Bool, size: CGSize) async throws -> [CGRect] {
        let root = ReaderSplitLayout(threadShown: threadShown) {
            Text(verbatim: "content")
        } thread: {
            Text(verbatim: "thread")
        }
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        let host = NSHostingView(rootView: root.frame(width: size.width, height: size.height))
        window.contentView = host
        window.orderBack(nil)
        try await Task.sleep(for: .milliseconds(300))
        host.layoutSubtreeIfNeeded()
        defer { window.close() }
        guard let split = Self.firstSplitView(in: host) else { return [] }
        return split.arrangedSubviews.map(\.frame)
    }

    private static func firstSplitView(in view: NSView) -> NSSplitView? {
        if let split = view as? NSSplitView { return split }
        for child in view.subviews {
            if let found = firstSplitView(in: child) { return found }
        }
        return nil
    }

    @Test func theContentKeepsTheFullHeightBesideTheThread() async throws {
        let size = CGSize(width: 1000, height: 640)
        let frames = try await paneFrames(threadShown: true, size: size)
        #expect(frames.count == 2)
        for frame in frames {
            #expect(frame.height >= size.height - 1, "a pane is \(frame.height) pt tall in a \(size.height) pt window")
        }
    }

    @Test func theContentFillsTheWindowWithoutTheThread() async throws {
        let size = CGSize(width: 800, height: 600)
        let frames = try await paneFrames(threadShown: false, size: size)
        #expect(frames.first.map { $0.height >= size.height - 1 } == true)
    }

    @Test func thePanesKeepTheirMinimumWidths() {
        #expect(ReaderSplitLayout<EmptyView, EmptyView>.contentMinWidth >= 420)
        #expect(ReaderSplitLayout<EmptyView, EmptyView>.threadMinWidth >= 260)
    }
}
