import Foundation

/// The open reader windows, so a finding opened for a document that already has a window marks its span there (the
/// route's identity ignores the evidence, so SwiftUI only focuses the window). Holds the models weakly: a window that
/// closes drops out.
@MainActor
final class ReaderWindowRegistry {
    static let shared = ReaderWindowRegistry()

    private struct Entry {
        weak var model: ReaderWindowModel?
    }

    private var entries: [Entry] = []

    func register(_ model: ReaderWindowModel) {
        entries.removeAll { $0.model == nil }
        entries.append(Entry(model: model))
    }

    /// The window that shows exactly this route (what `openWindow` focuses for an equal route).
    func window(for route: DocumentRoute) -> ReaderWindowModel? {
        entries.removeAll { $0.model == nil }
        return entries.lazy.compactMap(\.model).first { $0.route == route }
    }

    /// Hands the route's evidence to the window that already shows the route; false when there is none (the new
    /// window the route opens marks it itself).
    @discardableResult
    func deliverEvidence(of route: DocumentRoute) -> Bool {
        guard let evidence = route.evidence, let window = window(for: route) else { return false }
        window.showEvidence(evidence)
        return true
    }
}
