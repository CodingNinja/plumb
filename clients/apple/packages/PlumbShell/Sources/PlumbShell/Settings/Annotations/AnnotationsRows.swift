import PlumbClient
import SwiftUI

/// A line that says Plumb is working on something.
struct Loading: View {
    let text: LocalizedStringResource

    var body: some View {
        HStack(spacing: 8) {
            ProgressView().controlSize(.small)
            Text(text).foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
    }
}

/// A failure in one sentence, with Try Again when asking again can help.
struct Problem: View {
    let error: ShellError
    let what: LocalizedStringResource
    var retry: (() -> Void)?

    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange).accessibilityHidden(true)
            Text(ShellText.annotations("ann.problem \(String(localized: what)) \(String(localized: error.copy))"))
                .foregroundStyle(.secondary)
            Spacer()
            if let retry {
                Button(action: retry) { Text(ShellText.annotations("ann.tryAgain")) }
                    .help(AnnotationsWords.string("ann.tryAgain.help"))
            }
        }
        .accessibilityElement(children: .combine)
    }
}

/// One "this check is switched off here" rule, with Revoke.
struct RuleRow: View {
    let rule: ScopeRuleRow
    let busy: Bool
    let revoke: () -> Void

    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            VStack(alignment: .leading, spacing: 2) {
                Text(ShellText.annotations("ann.rule.title \(rule.pathGlob)"))
                Text(ShellText.annotations("ann.rule.detail \(AnnotationsWords.checkName(rule.rule)) \(rule.reason)"))
                    .font(.callout).foregroundStyle(.secondary)
                Text(rule.createdAt, format: .dateTime.day().month().year())
                    .font(.caption).foregroundStyle(.tertiary)
            }
            Spacer()
            RevokeButton(busy: busy, action: revoke, what: AnnotationsWords.string("ann.rule.revoke.label \(rule.pathGlob)"))
        }
        .accessibilityElement(children: .contain)
    }
}

/// One statement the person marked as wrong, with Revoke.
struct RefutationRowView: View {
    let row: RefutationRow
    let busy: Bool
    let revoke: () -> Void

    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            VStack(alignment: .leading, spacing: 2) {
                Text(ShellText.annotations("ann.refutation.title \(row.subject) \(row.predicate) \(row.object)"))
                Text(ShellText.annotations("ann.refutation.reason \(row.reason)"))
                    .font(.callout).foregroundStyle(.secondary)
                if let right = row.correctStatement, !right.isEmpty {
                    Text(ShellText.annotations("ann.refutation.correct \(right)"))
                        .font(.callout).foregroundStyle(.secondary)
                }
                Text(row.at, format: .dateTime.day().month().year())
                    .font(.caption).foregroundStyle(.tertiary)
            }
            Spacer()
            RevokeButton(busy: busy, action: revoke, what: AnnotationsWords.string("ann.refutation.revoke.label \(row.subject)"))
        }
        .accessibilityElement(children: .contain)
    }
}

struct RevokeButton: View {
    let busy: Bool
    let action: () -> Void
    /// What this button takes back, for VoiceOver ("Revoke the rule for docs/notes/**").
    let what: String

    var body: some View {
        if busy {
            ProgressView().controlSize(.small)
                .accessibilityLabel(Text(ShellText.annotations("ann.revoking")))
        } else {
            Button(action: action) { Text(ShellText.annotations("ann.revoke")) }
                .help(AnnotationsWords.string("ann.revoke.help"))
                .accessibilityLabel(what)
        }
    }
}

/// Judgments about a document this copy of Plumb doesn't have yet.
struct WaitingRow: View {
    let item: WaitingJudgment

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(item.docPath).lineLimit(1).truncationMode(.middle)
            Text(ShellText.annotations("ann.waiting.detail \(Int(item.count)) \(AnnotationsWords.kinds(item.kinds))"))
                .font(.callout).foregroundStyle(.secondary)
            Text(ShellText.annotations("ann.waiting.since \(item.since.formatted(.dateTime.day().month().year()))"))
                .font(.caption).foregroundStyle(.tertiary)
        }
        .help(AnnotationsWords.string("ann.waiting.help"))
        .accessibilityElement(children: .combine)
    }
}

/// What the ledger move is doing, what it did, and what an import would change.
struct LedgerStatus: View {
    @Bindable var model: AnnotationsSettingsModel

    var body: some View {
        switch model.ledger {
        case .idle:
            EmptyView()
        case .exporting:
            Loading(text: ShellText.annotations("ann.ledger.exporting"))
        case let .exported(result):
            done(Text(ShellText.annotations("ann.ledger.exported \(Int(result.rows)) \(Int(result.repos)) \(AnnotationsWords.size(result.bytes))")))
        case let .exportFailed(_, error):
            Problem(error: error, what: ShellText.annotations("ann.ledger.exportFailed")) { model.retryLedger() }
        case .checking:
            Loading(text: ShellText.annotations("ann.ledger.checking"))
        case let .readyToImport(_, result):
            VStack(alignment: .leading, spacing: 8) {
                Text(summary(result, past: false))
                details(result)
                HStack {
                    Button { model.dismissLedger() } label: { Text(ShellText.annotations("ann.cancel")) }
                    Button { model.importLedger() } label: { Text(ShellText.annotations("ann.ledger.import.confirm")) }
                        .disabled(result.imported == 0)
                        .help(AnnotationsWords.string(result.imported == 0 ? "ann.ledger.import.nothing" : "ann.ledger.import.confirm.help"))
                }
            }
        case .importing:
            Loading(text: ShellText.annotations("ann.ledger.importing"))
        case let .imported(result):
            VStack(alignment: .leading, spacing: 8) {
                done(Text(summary(result, past: true)))
                details(result)
            }
        case let .importFailed(_, error, _):
            Problem(error: error, what: ShellText.annotations("ann.ledger.importFailed")) { model.retryLedger() }
        }
    }

    private func done(_ text: Text) -> some View {
        HStack(alignment: .firstTextBaseline) {
            Image(systemName: "checkmark.circle").foregroundStyle(.green).accessibilityHidden(true)
            text
            Spacer()
            Button { model.dismissLedger() } label: { Text(ShellText.annotations("ann.done")) }
        }
        .accessibilityElement(children: .combine)
    }

    private func summary(_ r: LedgerImportResult, past: Bool) -> LocalizedStringResource {
        if past { return ShellText.annotations("ann.ledger.imported \(Int(r.imported)) \(Int(r.unchanged))") }
        if r.imported == 0 { return ShellText.annotations("ann.ledger.preview.nothing \(Int(r.unchanged))") }
        return ShellText.annotations("ann.ledger.preview \(Int(r.imported)) \(Int(r.unchanged))")
    }

    @ViewBuilder private func details(_ r: LedgerImportResult) -> some View {
        if r.waiting > 0 {
            Text(ShellText.annotations("ann.ledger.waiting \(Int(r.waiting))")).font(.callout).foregroundStyle(.secondary)
        }
        if !r.unmatchedRepos.isEmpty {
            Text(ShellText.annotations("ann.ledger.unmatched \(r.unmatchedRepos.formatted(.list(type: .and, width: .standard)))"))
                .font(.callout).foregroundStyle(.secondary)
        }
        if !r.conflicts.isEmpty {
            VStack(alignment: .leading, spacing: 4) {
                Text(ShellText.annotations("ann.ledger.conflicts \(r.conflicts.count)")).font(.callout.weight(.medium))
                ForEach(Array(r.conflicts.enumerated()), id: \.offset) { _, conflict in
                    Text(ShellText.annotations(conflict.kept == .imported
                        ? "ann.ledger.conflict.imported \(conflict.docPath)"
                        : "ann.ledger.conflict.existing \(conflict.docPath)"))
                        .font(.callout).foregroundStyle(.secondary)
                        .help(conflict.reason)
                }
            }
        }
    }
}
