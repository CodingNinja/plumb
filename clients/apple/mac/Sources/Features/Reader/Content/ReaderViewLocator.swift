import AppKit
import PlumbRender
import SwiftUI

/// Finds the `ReaderTextView` the screen made, so the window can hook the pins, the Thread, the links and the hover peeks
/// to it. The screen builds its text view privately (m6b-20); this probe sits behind it and looks it up in the window.
///
/// The text view can be made after the probe last updated (the screen swaps between its loading, ready and error shapes
/// without the document changing, and SwiftUI then builds a new text view). So the probe also listens for every
/// `ReaderTextView` joining this window and reports that one: a link click always reaches the view the person sees
/// (b2-45; before, the host hooked a view that was already gone and clicks on links did nothing).
struct ReaderViewLocator: NSViewRepresentable {
    let key: LocatorKey
    let found: @MainActor (ReaderTextView?) -> Void

    func makeNSView(context _: Context) -> LocatorView {
        LocatorView()
    }

    func updateNSView(_ view: LocatorView, context _: Context) {
        let found = found
        view.found = found
        Task { @MainActor in view.report() }
    }

    static func dismantleNSView(_ view: LocatorView, coordinator _: ()) {
        let found = view.found
        view.stopListening()
        Task { @MainActor in found?(nil) }
    }

    final class LocatorView: NSView {
        var found: (@MainActor (ReaderTextView?) -> Void)?
        private var attachObserver: (any NSObjectProtocol)?

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            stopListening()
            guard let window else { return }
            attachObserver = NotificationCenter.default.addObserver(
                forName: ReaderTextView.didAttachNotification, object: nil, queue: .main
            ) { [weak self, weak window] note in
                guard let reader = note.object as? ReaderTextView, reader.window === window else { return }
                MainActor.assumeIsolated { self?.found?(reader) }
            }
            Task { @MainActor in report() }
        }

        func stopListening() {
            if let attachObserver { NotificationCenter.default.removeObserver(attachObserver) }
            attachObserver = nil
        }

        @MainActor
        func report() {
            guard let root = window?.contentView else { return }
            found?(Self.firstReader(in: root))
        }

        private static func firstReader(in view: NSView) -> ReaderTextView? {
            if let reader = view as? ReaderTextView {
                return reader
            }
            for child in view.subviews {
                if let reader = firstReader(in: child) {
                    return reader
                }
            }
            return nil
        }
    }
}
