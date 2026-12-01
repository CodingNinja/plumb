import PlumbClient
import PlumbDesign
import SwiftUI

/// Findings on the drill-in (design/ideas.drill-in-navigation.md, nav-10): the page opens as a full-width overview of
/// its groups (the lenses: All, Safe to archive, Conflicts, Agent files, Quiet start) as cards. Opening one makes it
/// the page across the window: its list and the finding's item view, with the other groups in a narrow column on the
/// left. Back (⌘[, Esc, the breadcrumb) returns to the overview. The pattern is `SystemsScreen`'s.

/// One group of findings as a row of the narrow column and as a card of the overview, worked out once per change.
struct FindingsLensRow: DrillRowContent {
    var id: String { key }
    let key: String
    let symbol: String
    let title: String
    let healthText: String
    let healthHelp: String
    let tone: DrillTone
    /// What the group holds, in a plain line.
    let summary: String
    /// The whole card in the words VoiceOver reads.
    let spoken: String

    @MainActor init(lens: FindingsLens, model: FindingsModel, register: WordRegister) {
        let needs = model.lensSplit.needsALook[lens] ?? 0
        let possible = model.lensSplit.possible[lens] ?? 0
        let help = lens.help(register: register)
        key = lens.rawValue
        symbol = lens.symbolName
        title = lens.title(register: register)
        summary = help
        if needs > 0 {
            healthText = String(localized: HealthWords.count(needs))
            tone = .watch
        } else if possible > 0 {
            healthText = String(localized: ShellText.knowledge("knowledge.findings.possible \(possible)"))
            tone = .quiet
        } else {
            healthText = String(localized: ShellText.findings(model.countsArePartial ? "findings.overview.noneYet" : "findings.overview.none"))
            tone = model.countsArePartial ? .quiet : .good
        }
        healthHelp = [help, FindingsLens.split(needsALook: needs, possible: possible)].compactMap { $0 }.joined(separator: " ")
        spoken = String(localized: ShellText.findings("findings.overview.card.spoken \(title) \(help) \(healthText)"))
    }
}

/// The overview: the headline ("23 findings, 7 need a look") and one card per group. Return, Space or a click opens
/// a group; the arrow keys move between cards.
struct FindingsOverview: View {
    let model: FindingsModel
    let rows: [FindingsLensRow]
    let context: DrillOverviewContext
    @Environment(\.wordRegister) private var register
    @FocusState private var focus: String?

    private var headline: String {
        let total = model.lensCounts[.all] ?? 0
        let needs = model.lensSplit.needsALook[.all] ?? 0
        let count = String(localized: register == .plain ? ShellText.findings("findings.plain.count \(total)") : ShellText.findings("findings.count \(total)"))
        if total == 0 && !model.countsArePartial { return String(localized: ShellText.findings("findings.overview.clear")) }
        let line = needs > 0 ? String(localized: ShellText.findings("findings.overview.headline \(count) \(String(localized: HealthWords.count(needs)))")) : count
        return model.countsArePartial ? String(localized: ShellText.findings("findings.counts.partial \(line)")) : line
    }

    private var columns: [GridItem] { [GridItem(.adaptive(minimum: 240, maximum: 360), spacing: DS.Space.l, alignment: .top)] }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: DS.Space.l) {
                    HStack(alignment: .firstTextBaseline) {
                        VStack(alignment: .leading, spacing: DS.Space.xs) {
                            Text(PageNames.title(of: .findings(nil), register: register)).font(Font.ds.pageTitle).foregroundStyle(Color.ds.labelPrimary)
                                .accessibilityAddTraits(.isHeader)
                            Text(verbatim: headline).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
                        }
                        Spacer(minLength: 0)
                        FindingsFilterMenu(model: model)
                    }
                    LazyVGrid(columns: columns, alignment: .leading, spacing: DS.Space.l) {
                        ForEach(rows) { row in
                            card(row).id(row.key)
                        }
                    }
                    .accessibilityElement(children: .contain)
                    .accessibilityHint(Text(ShellText.findings("findings.overview.hint")))
                }
                .padding(DS.Space.l)
            }
            .background(Color.ds.bgContent)
            .onKeyPress(keys: [.leftArrow, .rightArrow, .upArrow, .downArrow], phases: [.down, .repeat]) { press in
                guard press.modifiers.isDisjoint(with: [.command, .option, .control]) else { return .ignored }
                let keys = rows.map(\.key)
                guard let current = focus.flatMap({ keys.firstIndex(of: $0) }) else {
                    focus = keys.first
                    return .handled
                }
                let step = (press.key == .leftArrow || press.key == .upArrow) ? -1 : 1
                if keys.indices.contains(current + step) { focus = keys[current + step]; proxy.scrollTo(keys[current + step]) }
                return .handled
            }
            .onKeyPress(.return, phases: .down) { _ in
                guard let focus else { return .ignored }
                context.enter(focus)
                return .handled
            }
            .onChange(of: context.reveal) { _, reveal in
                guard let reveal else { return }
                var transaction = Transaction()
                transaction.disablesAnimations = true
                withTransaction(transaction) { proxy.scrollTo(reveal.key, anchor: .center) }
                focus = reveal.key
            }
        }
    }

    private func card(_ row: FindingsLensRow) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Image(systemName: row.symbol).foregroundStyle(Color.ds.labelSecondary).frame(width: DrillMetrics.iconSize, alignment: .leading)
                .drillSourceIcon(row.key)
                .accessibilityHidden(true)
            Text(verbatim: row.title)
                .font(Font.ds.cardTitleSerif).foregroundStyle(Color.ds.labelPrimary).lineLimit(2)
                .frame(maxWidth: .infinity, alignment: .leading)
                .drillSourceTitle(row.key)
            Text(verbatim: row.summary).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(3)
            Spacer(minLength: 0)
            Label { Text(verbatim: row.healthText) } icon: { Image(systemName: row.tone.symbol).foregroundStyle(row.tone.color) }
                .font(Font.ds.caption).foregroundStyle(Color.ds.labelPrimary)
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, minHeight: 148, alignment: .leading)
        .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous))
        .drillSource(row.key)
        .contentShape(Rectangle())
        .focusable()
        .focused($focus, equals: row.key)
        .onTapGesture { focus = row.key; context.enter(row.key) }
        .help(Text(verbatim: "\(row.title): \(row.healthText). \(row.healthHelp)"))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: row.spoken))
        .accessibilityHint(Text(ShellText.findings("findings.overview.card.hint")))
        .accessibilityAddTraits(.isButton)
        .accessibilityAction(.default) { context.enter(row.key) }
    }
}
