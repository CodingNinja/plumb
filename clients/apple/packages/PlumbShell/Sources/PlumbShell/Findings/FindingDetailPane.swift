import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

/// The pane to the right of the list: the selected finding as the one item view (`FindingItemView`, the same view as
/// Today's focused item): its claim, what it rests on, and three plain choices, with "Copy for an AI Agent".
struct FindingDetailPane: View {
    @Bindable var model: FindingsModel
    let now: Date
    @Environment(\.wordRegister) private var register

    var body: some View {
        Group {
            switch model.selection.count {
            case 0:
                FindingsNothingSelected(
                    symbol: model.mode == .safeToArchive ? "archivebox" : "stethoscope",
                    title: model.mode == .safeToArchive ? ShellText.findings("findings.archive.noneSelected") : ShellText.findings(register == .plain ? "findings.plain.noneSelected" : "findings.noneSelected")
                )
            case 1:
                if let row = model.singleSelected { single(row) }
            default:
                FindingsManySelected(model: model)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.ds.bgContent)
    }

    @ViewBuilder private func single(_ row: FindingRow) -> some View {
        if let detail = model.details[row.findingID] {
            FindingItemView(model: model, detail: detail)
        } else {
            ScrollView {
                FindingDetailPlaceholder(row: row, phase: model.detailPhase, retry: { model.retryDetail() })
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(DS.Space.l)
                    .textSelection(.enabled)
            }
        }
    }
}

struct FindingsNothingSelected: View {
    let symbol: String
    let title: LocalizedStringResource

    var body: some View {
        ContentUnavailableView {
            Label { Text(title) } icon: { Image(systemName: symbol) }
        }
        .symbolRenderingMode(.hierarchical)
    }
}

/// Several rows selected: what they are and the actions that apply to all of them.
struct FindingsManySelected: View {
    let model: FindingsModel
    @Environment(\.wordRegister) private var register

    private var isArchive: Bool { model.mode == .safeToArchive }

    var body: some View {
        VStack(spacing: DS.Space.m) {
            Image(systemName: isArchive ? "archivebox" : "square.stack.3d.up").font(.system(size: 40)).foregroundStyle(Color.ds.labelTertiary)
                .accessibilityHidden(true)
            Text(isArchive ? ShellText.findings("findings.archive.manySelected \(model.selection.count)") : register == .plain ? ShellText.findings("findings.plain.manySelected \(model.selection.count)") : ShellText.findings("findings.manySelected \(model.selection.count)"))
                .font(Font.ds.title3)
            Text(isArchive ? ShellText.findings("findings.archive.manySelected.hint", plain: "findings.plain.archive.manySelected.hint") : ShellText.findings("findings.manySelected.hint"))
                .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).multilineTextAlignment(.center)
            if isArchive {
                ArchiveActionButtons(model: model)
            } else {
                FindingActionButtons(model: model, rows: model.selectedRows)
            }
        }
        .padding(DS.Space.l)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .accessibilityElement(children: .contain)
    }
}

/// What shows while `findings.get` is on its way (the row's own title and strongest line) or when it failed.
struct FindingDetailPlaceholder: View {
    let row: FindingRow
    let phase: FindingsModel.DetailPhase
    let retry: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                SeverityGlyph(DSSeverity(row.severity))
                Text(verbatim: row.title).font(Font.ds.title3)
            }
            let place = FindingsWords.place(of: row)
            if !place.isEmpty { Text(verbatim: place).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary) }
            TodayEvidenceLine(line: TodayViewDataBuilder.evidence(row.strongestEvidence), showsChips: false, openEvidence: nil)
            switch phase {
            case let .failed(id, error) where id == row.findingID:
                Text(error.copy).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                Button { retry() } label: { Text(ShellText.findings("findings.detail.retry")) }
            default:
                ProgressView().controlSize(.small)
            }
        }
    }
}

/// The state actions as buttons, in the Judge menu's order, with the words and tooltips of the card standard.
struct FindingActionButtons: View {
    let model: FindingsModel
    let rows: [FindingRow]

    private static let shown: [TodayAction] = [.confirm, .verifiedCorrect, .historical, .intentional, .dismiss, .suspected]

    var body: some View {
        let allowed = Set(model.actions(for: rows))
        TodayFlow {
            ForEach(Self.shown.filter(allowed.contains), id: \.rawValue) { action in
                Button { model.perform(action, extent: .item, on: Set(rows.map(\.findingID))) } label: {
                    Text(TriageActionText.title(action) ?? "")
                }
                .help(TriageActionText.help(action).map { Text($0) } ?? Text(verbatim: ""))
                .accessibilityInputLabels([String(localized: TriageActionText.title(action) ?? "")])
            }
            if rows.contains(where: { $0.subject != nil && $0.subject?.authority != .historical }) {
                Button { model.markDocumentsHistorical(for: Set(rows.map(\.findingID))) } label: {
                    Text(TriageActionText.title(.markDocHistorical) ?? "")
                }
                .help(TriageActionText.help(.markDocHistorical).map { Text($0) } ?? Text(verbatim: ""))
            }
        }
    }
}
