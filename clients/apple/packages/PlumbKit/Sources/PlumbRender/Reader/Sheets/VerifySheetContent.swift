import PlumbClient
import PlumbDesign
import SwiftUI

/// The Verify sheet's content (APP_DESIGN 4.5.9): what the user is confirming, the dependencies Plumb will lock with
/// kind, hash and tier, an optional note, the working-tree warning and the confirm. The `.sheet`, the ⇧⌘V shortcut and
/// the haptic belong to the chrome (m6b-27); `onClose` tells it how the sheet ended.
public struct VerifySheetContent: View {
    @State private var model: VerifySheetModel
    private let onClose: @MainActor (ReaderSheetOutcome) -> Void

    public init(session: ReaderSession, onClose: @escaping @MainActor (ReaderSheetOutcome) -> Void) {
        _model = State(initialValue: VerifySheetModel(session: session))
        self.onClose = onClose
    }

    public init(model: VerifySheetModel, onClose: @escaping @MainActor (ReaderSheetOutcome) -> Void) {
        _model = State(initialValue: model)
        self.onClose = onClose
    }

    public var body: some View {
        SheetScaffold(
            title: Text("verify.title \(model.documentTitle)", tableName: "ReaderSheets", bundle: .module),
            buttons: SheetButtons(
                confirmTitle: String(localized: "verify.confirm", table: "ReaderSheets", bundle: .module),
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
            VStack(alignment: .leading, spacing: DS.Space.l) {
                switch model.phase {
                case .loading:
                    SheetLoading(key: "verify.loading")
                case let .failed(error):
                    SheetErrorLine(error: error, retry: { Task { await model.load() } })
                case .ready:
                    if let draft = model.draft {
                        VerifyDraftBody(model: model, draft: draft)
                    }
                }
                if model.phase != .ready, case .failed = model.phase {
                    // The load error above says it already.
                } else if model.phase != .ready, let error = model.error {
                    SheetErrorLine(error: error)
                }
            }
        }
        .task {
            if model.draft == nil {
                await model.load()
            }
        }
    }
}

private struct VerifyDraftBody: View {
    let model: VerifySheetModel
    let draft: VerifyDraft

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            intro
            VStack(alignment: .leading, spacing: DS.Space.s) {
                Text("verify.lockHeader", tableName: "ReaderSheets", bundle: .module)
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
                if draft.dependencies.isEmpty {
                    Text("verify.noDependencies", tableName: "ReaderSheets", bundle: .module)
                        .font(Font.ds.callout)
                        .foregroundStyle(Color.ds.labelTertiary)
                } else {
                    ForEach(draft.dependencies, id: \.dependencyID) { dependency in
                        VerifyDependencyRow(dependency: dependency, isOn: draft.selected.contains(dependency.dependencyID)) {
                            model.toggle(dependency.dependencyID)
                        }
                    }
                }
            }
            VerifyDetails(draft: draft)
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                SheetFieldLabel(key: "verify.note.label")
                TextField(
                    text: Binding(get: { model.draft?.note ?? "" }, set: { model.draft?.note = $0 }),
                    prompt: Text(verbatim: ""),
                    axis: .vertical
                ) {
                    Text("verify.note.label", tableName: "ReaderSheets", bundle: .module)
                }
                .textFieldStyle(.roundedBorder)
                .labelsHidden()
                .lineLimit(1 ... 3)
                .accessibilityLabel(Text("verify.note.label", tableName: "ReaderSheets", bundle: .module))
                .accessibilityIdentifier("verify.note")
            }
            ForEach(Array(draft.warnings.enumerated()), id: \.offset) { _, warning in
                VerifyWarningLine(warning: warning)
            }
            if let error = model.error {
                SheetErrorLine(error: error)
            }
        }
    }

    @ViewBuilder private var intro: some View {
        if let branch = draft.branch, !branch.isEmpty {
            Text("verify.intro.branch \(branch)", tableName: "ReaderSheets", bundle: .module)
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelPrimary)
        } else {
            Text("verify.intro", tableName: "ReaderSheets", bundle: .module)
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelPrimary)
        }
    }
}

/// One dependency: a check box, its path or symbol, its kind and how Plumb found it (and "optional"). The hashes are
/// behind the sheet's "Technical details".
struct VerifyDependencyRow: View {
    let dependency: VerifyDependency
    let isOn: Bool
    let toggle: @MainActor () -> Void

    var body: some View {
        Toggle(isOn: Binding(get: { isOn }, set: { _ in toggle() })) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
                Text(verbatim: dependency.label)
                    .font(Font.ds.codeUI)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text(verbatim: ReaderSheetText.kind(dependency.kind))
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                DSBasisMark(ReaderSheetText.basis(dependency.tier))
                Text(verbatim: tierWord)
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .toggleStyle(.checkbox)
        .help(dependency.label)
        .accessibilityLabel(Text(verbatim: "\(dependency.label), \(ReaderSheetText.kind(dependency.kind)), \(tierWord)"))
        .accessibilityIdentifier("verify.dependency.\(dependency.dependencyID)")
    }

    private var tierWord: String {
        let tier = ReaderSheetText.tier(dependency.tier)
        guard dependency.optional else {
            return tier
        }
        return String(localized: "verify.tier.optional \(tier)", table: "ReaderSheets", bundle: .module)
    }
}

/// The commit and the hashes Plumb will lock, for people who want them; closed by default.
private struct VerifyDetails: View {
    let draft: VerifyDraft
    @State private var isOpen = false

    var body: some View {
        DisclosureGroup(isExpanded: $isOpen) {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Text("verify.details.commit \(String(draft.headCommit.prefix(7)))", tableName: "ReaderSheets", bundle: .module)
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                ForEach(draft.dependencies, id: \.dependencyID) { dependency in
                    if let hashes = ReaderSheetText.hashes(dependency) {
                        Text(verbatim: "\(dependency.label)  \(hashes)")
                            .font(Font.ds.captionMono)
                            .foregroundStyle(Color.ds.labelTertiary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.top, DS.Space.xs)
        } label: {
            Text("verify.details", tableName: "ReaderSheets", bundle: .module)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
        }
        .accessibilityIdentifier("verify.details")
    }
}

/// The warning line: a triangle, the sentence, and the paths it concerns.
struct VerifyWarningLine: View {
    let warning: VerifyWarning

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Image(systemName: "exclamationmark.triangle")
                    .foregroundStyle(Color.ds.signalAct)
                    .accessibilityHidden(true)
                Text(verbatim: ReaderSheetText.warning(warning))
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            if !warning.paths.isEmpty {
                Text(verbatim: warning.paths.joined(separator: ", "))
                    .font(Font.ds.codeUI)
                    .foregroundStyle(Color.ds.labelTertiary)
                    .lineLimit(2)
                    .padding(.leading, DS.Space.xl)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("verify.warning.\(warning.kind.rawValue)")
    }
}
