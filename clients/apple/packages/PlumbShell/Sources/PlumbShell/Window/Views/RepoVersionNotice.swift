import PlumbClient
import PlumbDesign
import SwiftUI

/// A slim notice above every page of a project whose saved results were made by another version of Plumb (ix-01),
/// like the connection's offline notice: it states what is wrong in plain words and, when there is something to do,
/// offers it ("Rebuild Now…"). Nothing shows while the results are current. A project made by a newer Plumb says so
/// and offers nothing destructive. The old results stay readable underneath, so nothing the person had disappears.
struct RepoVersionNotice: View {
    let model: RepositoryCommandModel
    let sidebar: SidebarModel

    var body: some View {
        if let issue = model.versionIssue {
            bar(issue)
                .task(id: sidebar.currentRepo?.state) { sidebar.activity.progressMoved() }
        }
    }

    private func bar(_ issue: RepoVersionIssue) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Image(systemName: issue == .needsRebuild ? "arrow.triangle.2.circlepath" : "arrow.up.circle")
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 0) {
                Text(title(issue)).font(.ds.callout.weight(.medium)).foregroundStyle(Color.ds.labelPrimary)
                Text(message(issue)).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityElement(children: .combine)
            Spacer(minLength: DS.Space.s)
            if issue == .needsRebuild {
                Button { model.requestRebuild() } label: { Text(ShellText.states("state.rebuild.button")) }
                    .disabled(!model.canRebuild)
                    .help(Text(ShellText.states("state.rebuild.button.help")))
                    .accessibilityHint(Text(ShellText.states("state.rebuild.button.help")))
                    .accessibilityIdentifier("repo.rebuild.button")
            }
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.xsPlus)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.bar)
        .overlay(alignment: .bottom) { Divider() }
        .transaction { $0.animation = nil }
        .accessibilityIdentifier("repo.versionNotice")
    }

    private func title(_ issue: RepoVersionIssue) -> LocalizedStringResource {
        issue == .needsRebuild ? ShellText.states("state.rebuild.needs.title") : ShellText.states("state.rebuild.newer.title")
    }

    /// The daemon's own sentence when it has one (after a rebuild that did not finish it says the old results are back);
    /// the app's words otherwise. A request that could not start says so.
    private func message(_ issue: RepoVersionIssue) -> String {
        if model.isStartingRebuild { return String(localized: ShellText.states("state.rebuild.starting")) }
        if model.rebuildError != nil { return String(localized: ShellText.states("state.rebuild.failed")) }
        if issue == .needsRebuild, let id = sidebar.currentRepo?.repoID,
           let reason = sidebar.activity.repos.first(where: { $0.repoID == id })?.reason, !reason.isEmpty {
            return reason
        }
        return String(localized: issue == .needsRebuild ? ShellText.states("state.rebuild.needs.message") : ShellText.states("state.rebuild.newer.message"))
    }
}

extension View {
    /// The sheet Repository > Rebuild and the notice's button open: what will happen, how long it may take and that a
    /// copy of the old results is kept. Rebuild is not destructive (nothing is lost), so it is a plain default button.
    func rebuildConfirmation(_ model: RepositoryCommandModel) -> some View {
        @Bindable var model = model
        return confirmationDialog(
            Text(ShellText.states("state.rebuild.confirm.title")), isPresented: $model.isConfirmingRebuild, titleVisibility: .visible
        ) {
            Button { model.rebuildNow() } label: { Text(ShellText.states("state.rebuild.confirm.button")) }
                .keyboardShortcut(.defaultAction)
            Button(role: .cancel) {} label: { Text(ShellText.states("state.rebuild.confirm.cancel")) }
        } message: {
            Text(ShellText.states("state.rebuild.confirm.message"))
        }
    }
}
