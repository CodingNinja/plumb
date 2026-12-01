import Observation
import SwiftUI

/// "Show this one": the palette opens the Systems, Decisions or Ideas screen and asks it to select one row. The screen
/// takes the request once its list holds the row (the list may still be loading), so the window's route stays what it
/// was and Back works as before.
@MainActor
@Observable
public final class KnowledgeFocus {
    public struct Request: Hashable, Sendable {
        public var destination: SidebarDestination
        public var key: String
    }

    public var pending: Request?

    public init() {}

    public func request(_ destination: SidebarDestination, key: String) {
        pending = Request(destination: destination, key: key)
    }
}

extension EnvironmentValues {
    @Entry var knowledgeFocus: KnowledgeFocus?
}

/// Selects the row a pending `KnowledgeFocus` request names, as soon as the list has it.
private struct FollowsKnowledgeFocus<Row: Hashable & Sendable>: ViewModifier {
    let destination: SidebarDestination
    let model: KnowledgeListModel<Row>
    let key: KeyPath<Row, String>
    let select: (ListEntry<Row>) -> Void
    @Environment(\.knowledgeFocus) private var focus

    func body(content: Content) -> some View {
        content
            .onChange(of: model.entries.count, initial: true) { apply() }
            .onChange(of: focus?.pending) { apply() }
    }

    private func apply() {
        guard let focus, let request = focus.pending, request.destination == destination,
              let entry = model.entries.first(where: { $0.row[keyPath: key] == request.key })
        else { return }
        select(entry)
        focus.pending = nil
    }
}

extension View {
    /// Makes a list screen select the row the palette asked for.
    func followsKnowledgeFocus<Row: Hashable & Sendable>(
        _ destination: SidebarDestination, model: KnowledgeListModel<Row>, key: KeyPath<Row, String>, select: @escaping (ListEntry<Row>) -> Void
    ) -> some View {
        modifier(FollowsKnowledgeFocus(destination: destination, model: model, key: key, select: select))
    }
}
