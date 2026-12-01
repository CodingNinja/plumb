import PlumbClient
import PlumbDesign
import SwiftUI

/// The designed states of the Findings screens that the lists do not draw themselves: still indexing, and an empty list
/// that says why it is empty (healthy, still checking, filtered, or nothing to archive). All of them are the shared
/// `StateView` with Findings' own sentences.
struct FindingsIndexingView: View {
    let done: Int64
    let total: Int64
    @Environment(\.wordRegister) private var register

    var body: some View {
        StateView.stillReading(message: ShellText.findings(register == .plain ? "findings.plain.indexing.message" : "findings.indexing.message"), progress: StateProgress(done: done, total: total))
    }
}

/// An empty list. With filters on it offers to clear them. Without, it says so only when Plumb has finished checking;
/// while checks are still running it says Plumb is still checking instead of saying nothing needs a look.
struct FindingsEmptyView: View {
    enum Kind { case healthy, stillChecking, filtered, nothingToArchive, noConflicts, noAgentFileFindings, nothingHeld }

    let kind: Kind
    let checkedAt: Date?
    let now: Date
    var clearFilters: (() -> Void)?
    /// Leaves a lens that holds nothing for All; nil on All itself.
    var showAll: (() -> Void)?
    @Environment(\.wordRegister) private var register

    /// The reader's wording of a key of this screen ("findings.plain.<rest>"), else the developer's.
    private func words(_ key: String, plain: String) -> LocalizedStringResource {
        ShellText.findings(register == .plain ? String.LocalizationValue(plain) : String.LocalizationValue(key))
    }

    var body: some View {
        switch kind {
        case .filtered:
            if let clearFilters {
                StateView.filtered(message: ShellText.findings("findings.empty.filtered.message"), clear: clearFilters)
            } else {
                StateView.empty(symbol: "line.3.horizontal.decrease.circle", title: words("findings.empty.filtered.title", plain: "findings.plain.empty.filtered.title"), message: ShellText.findings("findings.empty.filtered.message"))
            }
        case .stillChecking:
            StateView.stillReading(message: ShellText.findings("findings.empty.checking.message"))
        case .healthy:
            StateView.empty(symbol: "checkmark.seal", title: words("findings.empty.healthy.title", plain: "findings.plain.empty.healthy.title"), message: healthyMessage)
        case .nothingToArchive:
            StateView.empty(
                symbol: "archivebox", title: ShellText.findings("findings.empty.archive.title"), message: ShellText.findings("findings.empty.archive.message"),
                action: showAllAction
            )
        case .noConflicts:
            StateView.empty(
                symbol: "exclamationmark.arrow.triangle.2.circlepath", title: words("findings.empty.conflicts.title", plain: "findings.plain.empty.conflicts.title"),
                message: words("findings.empty.conflicts.message", plain: "findings.plain.empty.conflicts.message"), action: showAllAction
            )
        case .noAgentFileFindings:
            StateView.empty(
                symbol: "text.and.command.macwindow", title: words("findings.empty.agentFiles.title", plain: "findings.plain.empty.agentFiles.title"),
                message: words("findings.empty.agentFiles.message", plain: "findings.plain.empty.agentFiles.message"), action: showAllAction
            )
        case .nothingHeld:
            StateView.empty(
                symbol: "moon.zzz", title: ShellText.knowledge("knowledge.findings.empty.quietStart.title"),
                message: ShellText.knowledge("knowledge.findings.empty.quietStart.message"), action: showAllAction
            )
        }
    }

    private var showAllAction: StateAction? {
        showAll.map { StateAction(title: words("findings.empty.showAll", plain: "findings.plain.empty.showAll"), help: words("findings.empty.showAll.help", plain: "findings.plain.empty.showAll.help"), perform: $0) }
    }

    private var healthyMessage: LocalizedStringResource {
        if let checkedAt {
            ShellText.findings("findings.empty.healthy.checked \(checkedAt.formatted(.relative(presentation: .named, unitsStyle: .wide)))")
        } else {
            ShellText.findings("findings.empty.healthy.message")
        }
    }
}

/// A one-line message under the list, with a way to dismiss it. VoiceOver reads it when it appears.
struct FindingsNoticeBar: View {
    let notice: FindingsNotice
    let dismiss: () -> Void

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Image(systemName: icon).foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
            Text(notice.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
            Spacer(minLength: DS.Space.s)
            Button { dismiss() } label: { Image(systemName: "xmark") }
                .buttonStyle(.borderless)
                .accessibilityLabel(Text(ShellText.findings("findings.notice.dismiss")))
                .help(Text(ShellText.findings("findings.notice.dismiss")))
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
        .background(Color.ds.bgSunken)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.updatesFrequently)
    }

    private var icon: String {
        if case .failed = notice { return "exclamationmark.triangle" }
        if case .evidenceChanged = notice { return "arrow.triangle.2.circlepath" }
        return "checkmark.circle"
    }
}
