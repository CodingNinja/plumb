import PlumbDesign
import SwiftUI

/// The overview modules that replace the card when nothing needs the user (APP_DESIGN 4.5.3): sources of truth, what
/// changed in knowledge over seven days, and a compact systems table.
struct TodayOverviewModules: View {
    let overview: OverviewData
    @Environment(\.wordRegister) private var register

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            HStack(alignment: .top, spacing: DS.Space.l) {
                module(ShellText.screen("screen.overview.sources")) { sources }
                module(ShellText.screen("screen.overview.changes")) { changes }
            }
            // The module is named for the Systems page: the plain register takes that page's name from the one table.
            module(register == .plain ? PageNames.title(of: .systems, register: register) : ShellText.screen("screen.overview.systems")) { systems }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("today.overview")
    }

    private func module(_ title: LocalizedStringResource, @ViewBuilder content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(title).font(Font.ds.sectionLabel).textCase(register == .plain ? .uppercase : nil)
                .foregroundStyle(Color.ds.labelSecondary).accessibilityAddTraits(.isHeader)
            content()
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
    }

    private var sources: some View {
        VStack(alignment: .leading, spacing: DS.Space.xsPlus) {
            ForEach(Array(overview.sourcesOfTruth.enumerated()), id: \.offset) { _, source in
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    Text(verbatim: source.area).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                        .frame(width: 92, alignment: .leading)
                    Text(verbatim: source.document?.path ?? source.detail).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary).lineLimit(1)
                    Spacer(minLength: DS.Space.xs)
                    HStack(spacing: DS.Space.xs) {
                        Image(systemName: TodayScreenText.healthSymbol(source.health)).accessibilityHidden(true)
                        Text(TodayScreenText.healthWord(source.health))
                    }
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .help(Text(HealthWords.phrase(source: source.health).tooltip))
                }
                .accessibilityElement(children: .combine)
            }
        }
    }

    private var changes: some View {
        VStack(alignment: .leading, spacing: DS.Space.xsPlus) {
            ForEach(Array(overview.knowledgeChanges.enumerated()), id: \.offset) { _, change in
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    Text(verbatim: change.at.formatted(.dateTime.weekday(.abbreviated)))
                        .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).frame(width: 28, alignment: .leading)
                    Text(verbatim: change.document.path).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary).lineLimit(1)
                    DSBasisMark(change.line.basis)
                    Text(verbatim: change.line.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
                }
                .accessibilityElement(children: .combine)
            }
        }
    }

    private var systems: some View {
        Grid(alignment: .leading, horizontalSpacing: DS.Space.l, verticalSpacing: DS.Space.xsPlus) {
            GridRow {
                Text(verbatim: "").gridColumnAlignment(.leading)
                Text(ShellText.screen("screen.overview.coverage")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                Text(ShellText.screen("screen.overview.freshness")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
            ForEach(Array(overview.systems.enumerated()), id: \.offset) { _, system in
                GridRow {
                    Text(verbatim: system.name).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                    Text(ShellText.screen("screen.overview.coverage_value \(Int((system.coverage * 100).rounded()))"))
                        .font(Font.ds.callout.monospacedDigit()).foregroundStyle(Color.ds.labelSecondary)
                    HealthLabel(HealthWords.phrase(freshness: system.freshness))
                        .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                }
                .accessibilityElement(children: .combine)
            }
        }
    }
}
