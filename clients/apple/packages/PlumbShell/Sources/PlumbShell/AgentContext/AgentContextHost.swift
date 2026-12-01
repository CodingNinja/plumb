import PlumbClient
import SwiftUI

/// Owns the model of the Agent Context screen of the window's repository and scope, the undo stack of the judgments made
/// on its problems (on the window's own undo manager), and the focused `TriageTarget` the Judge menu acts on.
struct AgentContextHost: View {
    @State private var model: AgentContextModel
    @State private var undo: JudgmentUndoController?
    @State private var sessions: AgentSessionsModel
    @Environment(\.undoManager) private var undoManager
    private let environment: ShellEnvironment
    /// Opens "Why did it say no?" (⇧⌘R) for this repository; nil hides the button (a host with no window).
    private let whyDidItSayNo: (() -> Void)?

    init(scope: Scope, environment: ShellEnvironment, whyDidItSayNo: (() -> Void)? = nil) {
        self.environment = environment
        self.whyDidItSayNo = whyDidItSayNo
        _model = State(initialValue: AgentContextModel(scope: scope, environment: environment))
        _sessions = State(initialValue: AgentSessionsModel(repoID: scope.repoID, backend: environment.backend))
    }

    var body: some View {
        AgentContextScreen(model: model, sessions: sessions, now: environment.clock.now(), undoToast: undo?.toast, undo: { undo?.undoFromToast() })
            .followsProfileWording()
            .focusedSceneValue(\.triageTarget, model.problems)
            .toolbar {
                if let whyDidItSayNo {
                    ToolbarItem {
                        Button { whyDidItSayNo() } label: {
                            Label { Text(ShellText.agentContext("agentContext.action.whyNo")) } icon: { Image(systemName: "questionmark.bubble") }
                        }
                        .help(Text(ShellText.agentContext("agentContext.action.whyNo.help")))
                    }
                }
            }
            .sheet(isPresented: Binding(get: { model.problems.reasonPrompt != nil }, set: { if !$0 { model.problems.cancelReason() } })) {
                FindingReasonSheet(model: model.problems)
            }
            .onChange(of: model.problems.selection) { _, selection in
                if let id = selection.first, selection.count == 1 {
                    model.selected = .problem(id)
                } else if case .problem = model.selected {
                    model.selected = nil
                }
            }
            .task { model.start() }
            .onDisappear { model.stop() }
            .task(id: undoManager.map(ObjectIdentifier.init)) {
                guard undo == nil, let undoManager else { return }
                let controller = JudgmentUndoController(
                    records: model.problems.records, backend: environment.backend, clock: environment.clock, undoManager: undoManager,
                    writeMeta: environment.writeMeta
                )
                controller.didSettle = { [weak model] in model?.problems.reload() }
                undo = controller
            }
    }
}
