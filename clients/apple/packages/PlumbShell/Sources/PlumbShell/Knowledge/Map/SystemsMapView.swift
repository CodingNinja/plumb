import PlumbClient
import PlumbDesign
import SwiftUI

/// The Map view of Systems: the systems as labelled shapes, the connections between them as lines.
///
/// Self-contained: it asks for `systems.graph` itself (through the same client as every other list), works the picture out
/// off the main thread, and calls `open(systemKey)` when the person double-clicks a system or presses Return on it.
/// States, in words: loading, can't reach Plumb (Try Again), "the map isn't ready yet" (Check Again), "no connections
/// found", and the map itself. Under every state one quiet line says what the lines are made from.
struct SystemsMapView: View {
    @Environment(\.wordRegister) private var register
    @State private var model: SystemsMapModel
    private let documentOpening: DocumentOpening?
    private let open: (String) -> Void

    /// - Parameters:
    ///   - scope: the window's repository and scope (as `SystemsHost` has it).
    ///   - backend: the window's backend; the map asks it for `systems.graph`.
    ///   - documentOpening: how a document of the evidence opens in the reader; nil when the host has no reader.
    ///   - open: called with the system's key to open its page.
    init(scope: Scope, backend: any ShellBackend, documentOpening: DocumentOpening?, open: @escaping (String) -> Void) {
        self.init(model: SystemsMapModel(scope: scope, backend: backend), documentOpening: documentOpening, open: open)
    }

    /// The Systems screen owns the model, so the picture, the pick and the zoom survive going into a system and back.
    init(model: SystemsMapModel, documentOpening: DocumentOpening?, open: @escaping (String) -> Void) {
        _model = State(initialValue: model)
        self.documentOpening = documentOpening
        self.open = open
    }

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView.loading(SystemsMapText.resource("systems.map.loading"))
            case let .failed(error):
                StateView.failure(error) { reload() }
            case let .notComputed(text):
                withBar {
                    StateView.empty(
                        symbol: Self.symbol, title: SystemsMapText.resource("systems.map.notReady.title"),
                        message: Self.message(text, fallback: register == .plain ? "systems.plain.map.notReady.message" : "systems.map.notReady.message"),
                        action: StateAction(
                            title: SystemsMapText.resource("systems.map.notReady.action"),
                            help: SystemsMapText.resource("systems.map.notReady.action.help"), perform: { reload() }
                        )
                    )
                }
            case let .noConnections(text):
                withBar {
                    StateView.empty(
                        symbol: Self.symbol, title: SystemsMapText.resource("systems.map.none.title"),
                        message: Self.message(text, fallback: register == .plain ? "systems.plain.map.none.message" : "systems.map.none.message"), action: nil
                    )
                }
            case let .ready(ready):
                SystemsMapSurface(model: model, ready: ready, documentOpening: documentOpening, open: open)
            }
        }
        .task { await model.load() }
    }

    private static let symbol = "point.3.connected.trianglepath.dotted"

    /// Plumb's own sentence about the state when it has one; ours otherwise.
    private static func message(_ text: String, fallback: String.LocalizationValue) -> LocalizedStringResource {
        text.isEmpty ? SystemsMapText.resource(fallback) : LocalizedStringResource(stringLiteral: text)
    }

    private func withBar(@ViewBuilder _ content: () -> some View) -> some View {
        VStack(spacing: 0) {
            content()
            Divider()
            SystemsMapBar()
        }
    }

    private func reload() {
        Task { await model.load() }
    }
}
