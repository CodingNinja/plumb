import PlumbClient
import SwiftUI

/// Owns the model of the Findings screen (its lenses include Safe to archive) of the window's repository and scope (the window gives it a new
/// identity when either changes), the undo stack of its judgments on the window's own undo manager (Edit > Undo, as in
/// Mail), and the focused `TriageTarget` the Judge menu acts on.
struct FindingsHost: View {
    @State private var model: FindingsModel
    @State private var undo: JudgmentUndoController?
    @Environment(\.undoManager) private var undoManager
    private let environment: ShellEnvironment

    private let heldByQuietStart: Bool

    /// `lens` is the one the page opens on: an old route to Safe to Archive, Conflicts or Agent Files lands on its lens.
    init(scope: Scope, environment: ShellEnvironment, mode: FindingsModel.Mode, lens: FindingsLens = .all, heldByQuietStart: Bool = false) {
        self.environment = environment
        self.heldByQuietStart = heldByQuietStart
        _model = State(initialValue: FindingsModel(mode: mode, lens: lens, scope: scope, environment: environment))
    }

    var body: some View {
        FindingsScreen(
            model: model, now: environment.clock.now(), undoToast: undo?.toast, undo: { undo?.undoFromToast() }, heldByQuietStart: heldByQuietStart
        )
        .followsProfileWording()
        .focusedSceneValue(\.triageTarget, model)
        .sheet(isPresented: Binding(get: { model.reasonPrompt != nil }, set: { if !$0 { model.cancelReason() } })) {
            FindingReasonSheet(model: model)
        }
        .task { model.start() }
        .onDisappear { model.stop() }
        // The window's own undo manager exists only once the view is in a window, so the controller is made then, once
        // (a replaced controller would leave earlier judgments' undo steps with nothing to run them).
        .task(id: undoManager.map(ObjectIdentifier.init)) {
            guard undo == nil, let undoManager else { return }
            let controller = JudgmentUndoController(
                records: model.records, backend: environment.backend, clock: environment.clock, undoManager: undoManager,
                writeMeta: environment.writeMeta
            )
            controller.didSettle = { [weak model] in model?.reload() }
            undo = controller
        }
    }
}
