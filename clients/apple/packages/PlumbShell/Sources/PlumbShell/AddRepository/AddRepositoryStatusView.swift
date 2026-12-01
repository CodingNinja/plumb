import PlumbDesign
import SwiftUI

/// What the buttons of the failure sheet do.
struct AddRepositoryActions {
    var chooseAnother: () -> Void = {}
    var tryAgain: () -> Void = {}
    var cancel: () -> Void = {}
}

/// The sheet that shows Add Repository's progress and its failures: a sentence for what is happening, and for a
/// failure the reason and the way on (Choose Another Folder…, Try Again). Idle draws nothing.
struct AddRepositoryStatusView: View {
    let state: AddRepositoryState
    var actions = AddRepositoryActions()

    var body: some View {
        switch state {
        case .idle:
            EmptyView()
        case let .adding(name):
            VStack(spacing: DS.Space.m) {
                ProgressView().controlSize(.large)
                Text(AddRepositoryText.adding(name)).font(.ds.headline).multilineTextAlignment(.center)
                Text(AddRepositoryText.addingDetail())
                    .font(.ds.callout).foregroundStyle(Color.ds.labelSecondary).multilineTextAlignment(.center)
            }
            .padding(DS.Space.xl)
            .frame(width: 340)
            .accessibilityElement(children: .combine)
            .accessibilityLabel(Text(AddRepositoryText.addingAccessibility(name)))
            .accessibilityIdentifier("addRepository.progress")
        case let .failed(failure):
            VStack(alignment: .leading, spacing: DS.Space.m) {
                HStack(alignment: .top, spacing: DS.Space.m) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 28)).foregroundStyle(Color.ds.signalWatch)
                        .accessibilityHidden(true)
                    VStack(alignment: .leading, spacing: DS.Space.xs) {
                        Text(AddRepositoryText.failedTitle(failure.folderName)).font(.ds.headline)
                        Text(AddRepositoryText.failedMessage(failure))
                            .font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                HStack {
                    Spacer()
                    Button { actions.cancel() } label: { Text(ShellText.resource("addrepo.cancel", table: AddRepositoryText.table)) }
                        .keyboardShortcut(.cancelAction)
                    if failure.canChooseAnother {
                        Button { actions.chooseAnother() } label: { Text(ShellText.resource("addrepo.choose_another", table: AddRepositoryText.table)) }
                            .keyboardShortcut(failure.canTryAgain ? nil : .defaultAction)
                    }
                    if failure.canTryAgain {
                        Button { actions.tryAgain() } label: { Text(ShellText.resource("addrepo.try_again", table: AddRepositoryText.table)) }
                            .keyboardShortcut(.defaultAction)
                    }
                }
            }
            .padding(DS.Space.xl)
            .frame(width: 420)
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("addRepository.failed")
        }
    }
}

/// The sheet's live content: follows the model and wires its buttons.
struct AddRepositorySheetContent: View {
    let model: AddRepositoryModel

    var body: some View {
        AddRepositoryStatusView(
            state: model.state,
            actions: AddRepositoryActions(
                chooseAnother: { Task { await model.chooseAnother() } },
                tryAgain: { Task { await model.tryAgain() } },
                cancel: { model.dismiss() }
            )
        )
    }
}
