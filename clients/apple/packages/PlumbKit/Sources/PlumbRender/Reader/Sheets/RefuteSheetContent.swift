import PlumbClient
import PlumbDesign
import SwiftUI

/// The Record as refuted sheet's content (APP_DESIGN 4.5.9, 10.19): subject, predicate and object pre-filled from the
/// claim, a required one-line reason, an optional correct statement, and the note that agents are told not to re-derive
/// it. The presentation belongs to the chrome (m6b-27); `onClose` tells it how the sheet ended.
public struct RefuteSheetContent: View {
    @State private var model: RefuteSheetModel
    @State private var showsDetails = false
    @FocusState private var reasonFocused: Bool
    private let onClose: @MainActor (ReaderSheetOutcome) -> Void

    public init(session: ReaderSession, claimID: String, onClose: @escaping @MainActor (ReaderSheetOutcome) -> Void) {
        _model = State(initialValue: RefuteSheetModel(session: session, claimID: claimID))
        self.onClose = onClose
    }

    public init(model: RefuteSheetModel, onClose: @escaping @MainActor (ReaderSheetOutcome) -> Void) {
        _model = State(initialValue: model)
        self.onClose = onClose
    }

    public var body: some View {
        SheetScaffold(
            title: Text("refute.title", tableName: "ReaderSheets", bundle: .module),
            buttons: SheetButtons(
                confirmTitle: String(localized: "refute.confirm", table: "ReaderSheets", bundle: .module),
                canConfirm: model.canConfirm,
                cancel: { onClose(.cancelled) },
                confirm: {
                    Task {
                        if await model.confirm() {
                            onClose(.confirmed)
                        }
                    }
                }
            )
        ) {
            switch model.phase {
            case .loading:
                SheetLoading(key: "refute.loading")
            case let .failed(error):
                SheetErrorLine(error: error, retry: { Task { await model.load() } })
            case .ready:
                if model.draft != nil {
                    fields
                }
            }
        }
        .task {
            if model.draft == nil {
                await model.load()
            }
        }
    }

    private var fields: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: ReaderWording.current().refuteExplain)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
            // The claim as the reader knows it, read-only; the three parts it is made of are one click away.
            Text(verbatim: "\u{201C}\(claimSentence)\u{201D}")
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelPrimary)
                .frame(maxWidth: .infinity, alignment: .leading)
                .textSelection(.enabled)
                .accessibilityIdentifier("refute.claim")
            field("refute.reason", id: "refute.reason", text: binding(\.reason), prompt: "refute.reason.prompt", focused: $reasonFocused)
            field("refute.correct", id: "refute.correct", text: binding(\.correctStatement), prompt: "refute.correct.prompt")
            DisclosureGroup(isExpanded: $showsDetails) {
                VStack(alignment: .leading, spacing: DS.Space.m) {
                    field("refute.subject", id: "refute.subject", text: binding(\.subject))
                    field("refute.predicate", id: "refute.predicate", text: binding(\.predicate))
                    field("refute.object", id: "refute.object", text: binding(\.object))
                }
                .padding(.top, DS.Space.s)
            } label: {
                Text("refute.editDetails", tableName: "ReaderSheets", bundle: .module)
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
            .accessibilityIdentifier("refute.editDetails")
            if let error = model.error {
                SheetErrorLine(error: error)
            }
        }
        .onAppear { reasonFocused = true }
    }

    private var claimSentence: String {
        guard let draft = model.draft else { return "" }
        return [draft.subject, draft.predicate, draft.object].filter { !$0.isEmpty }.joined(separator: " ")
    }

    private func binding(_ keyPath: WritableKeyPath<RefuteDraft, String>) -> Binding<String> {
        Binding(get: { model.draft?[keyPath: keyPath] ?? "" }, set: { model.draft?[keyPath: keyPath] = $0 })
    }

    private func field(
        _ key: LocalizedStringKey, id: String, text: Binding<String>, prompt: LocalizedStringKey? = nil, focused: FocusState<Bool>.Binding? = nil
    ) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            SheetFieldLabel(key: key)
            TextField(text: text, prompt: prompt.map { Text($0, tableName: "ReaderSheets", bundle: .module) }) {
                Text(key, tableName: "ReaderSheets", bundle: .module)
            }
            .textFieldStyle(.roundedBorder)
            .labelsHidden()
            .modifier(OptionalFocus(focused: focused))
            .accessibilityLabel(Text(key, tableName: "ReaderSheets", bundle: .module))
            .accessibilityIdentifier(id)
        }
    }
}

/// Focuses a field when it is given a focus binding (the reason, on open).
private struct OptionalFocus: ViewModifier {
    let focused: FocusState<Bool>.Binding?

    func body(content: Content) -> some View {
        if let focused {
            content.focused(focused)
        } else {
            content
        }
    }
}
