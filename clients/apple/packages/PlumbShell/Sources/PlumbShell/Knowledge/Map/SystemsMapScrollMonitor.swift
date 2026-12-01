import AppKit
import SwiftUI

/// Two-finger scrolling pans the map and Option or Command with the scroll wheel zooms, as in Maps and Preview.
/// SwiftUI has no scroll event outside a `ScrollView`, so a small background view listens for scroll events over its
/// own bounds. It never takes clicks or focus (hit testing passes through it).
struct MapScrollMonitor: NSViewRepresentable {
    /// Called with the pointer's place in the view (top-left origin), the scroll amounts, and whether to zoom.
    let handler: @MainActor (_ location: CGPoint, _ dx: CGFloat, _ dy: CGFloat, _ zoom: Bool) -> Void

    func makeNSView(context: Context) -> MonitorView {
        let view = MonitorView()
        view.handler = handler
        return view
    }

    func updateNSView(_ view: MonitorView, context: Context) {
        view.handler = handler
    }

    final class MonitorView: NSView {
        var handler: (@MainActor (CGPoint, CGFloat, CGFloat, Bool) -> Void)?
        private var monitor: Any?

        override var isFlipped: Bool { true }
        override func hitTest(_ point: NSPoint) -> NSView? { nil }

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            if let monitor { NSEvent.removeMonitor(monitor) }
            monitor = nil
            guard window != nil else { return }
            monitor = NSEvent.addLocalMonitorForEvents(matching: .scrollWheel) { [weak self] event in
                guard let self, event.window === window else { return event }
                let point = convert(event.locationInWindow, from: nil)
                guard bounds.contains(point) else { return event }
                // The scroll belongs to the map unless something above it (the side panel) is under the pointer.
                if let hit = window?.contentView?.hitTest(event.locationInWindow), hit.enclosingScrollView != nil { return event }
                let precise = event.hasPreciseScrollingDeltas
                let scale: CGFloat = precise ? 1 : 10
                let zoom = event.modifierFlags.contains(.option) || event.modifierFlags.contains(.command)
                MainActor.assumeIsolated {
                    self.handler?(point, event.scrollingDeltaX * scale, event.scrollingDeltaY * scale, zoom)
                }
                return nil
            }
        }

        isolated deinit {
            if let monitor { NSEvent.removeMonitor(monitor) }
        }
    }
}
