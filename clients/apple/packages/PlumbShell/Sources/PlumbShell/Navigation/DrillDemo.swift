import PlumbDesign
import SwiftUI

// A demo host with fake data, for previews and for the renders nav-12 will make. Nothing here ships in a screen: the pages
// (nav-04 on) use `DrillContainer` with their own cards.

struct DrillDemoRow: DrillRowContent {
    let key: String
    let title: String
    let summary: String
    let symbol: String
    let healthText: String
    let healthHelp: String
    let tone: DrillTone
    var id: String { key }

    static let sample: [DrillDemoRow] = [
        ("billing", "Billing", "Invoices, payments and refunds.", "creditcard", "Up to date", DrillTone.good),
        ("accounts", "Accounts and sign-in", "People, teams and how they get in.", "person.2", "3 need a look", .watch),
        ("notifications", "Notifications", "Email and in-app messages.", "envelope", "Up to date", .good),
        ("api", "Public API", "The routes other teams call.", "server.rack", "Not checked yet", .quiet),
        ("search", "Search", "Finding documents and decisions.", "magnifyingglass", "Up to date", .good),
        ("reports", "Reports", "Weekly numbers for the leads.", "chart.bar", "1 needs a look", .watch),
        ("storage", "File storage", "Where uploads live.", "externaldrive", "Up to date", .good),
        ("a-very-long-name", "Long-running background jobs and scheduled work", "Everything that runs when nobody is watching.", "clock", "Up to date", .good),
    ].map { key, title, summary, symbol, health, tone in
        DrillDemoRow(
            key: key, title: title, summary: summary, symbol: symbol, healthText: health,
            healthHelp: tone == .watch ? "Something it depends on changed. Open it to see what." : "Nothing it depends on has changed since Plumb last checked.",
            tone: tone
        )
    }
}

private struct DrillDemoCard: View {
    let row: DrillDemoRow
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                HStack(spacing: DS.Space.s) {
                    Image(systemName: row.symbol).foregroundStyle(Color.ds.labelSecondary).frame(width: DrillMetrics.iconSize)
                        .drillSourceIcon(row.key)
                    Spacer(minLength: 0)
                }
                Text(verbatim: row.title)
                    .font(Font.ds.cardTitleSerif).foregroundStyle(Color.ds.labelPrimary).lineLimit(2)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .drillSourceTitle(row.key)
                Text(verbatim: row.summary).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(2)
                Spacer(minLength: 0)
                Label(row.healthText, systemImage: row.tone.symbol).font(Font.ds.caption).foregroundStyle(Color.ds.labelPrimary)
            }
            .padding(DS.Space.m)
            .frame(maxWidth: .infinity, minHeight: 148, alignment: .leading)
            .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous))
            .drillSource(row.key)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(Text(verbatim: "\(row.title): \(row.healthText). \(row.healthHelp)"))
    }
}

private struct DrillDemoPage: View {
    let row: DrillDemoRow
    let loadKey: String

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: DS.Space.l) {
                Text(verbatim: row.title).font(Font.ds.pageTitle).foregroundStyle(Color.ds.labelPrimary).drillPageTitle()
                Label(row.healthText, systemImage: row.tone.symbol).font(Font.ds.body).foregroundStyle(row.tone.color)
                Text(verbatim: row.summary).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
                if loadKey == row.key {
                    Text(verbatim: "Sections for this page would load here.").font(Font.ds.body).foregroundStyle(Color.ds.labelTertiary)
                } else {
                    ProgressView().controlSize(.small)
                }
            }
            .frame(maxWidth: DS.Reader.measure, alignment: .leading)
            .padding(DS.Reader.gutter)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

/// The gallery to column and page, and back: click a card, pick another in the column, press Esc or ⌘[ ... to leave.
struct DrillDemoHost: View {
    var rows = DrillDemoRow.sample
    var state: DrillListState = .ready
    var startingAt: String?
    @State private var path: DrillPath?
    @State private var showsColumn = true

    var body: some View {
        DrillContainer(
            collection: DrillCollection(id: "demo", title: "Systems", plural: "systems", singular: "system"),
            rows: rows, state: state, showsColumn: $showsColumn
        ) { context in
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 220), spacing: DS.Space.l)], spacing: DS.Space.l) {
                        ForEach(rows) { row in
                            DrillDemoCard(row: row) { context.enter(row.key) }.id(row.key)
                        }
                    }
                    .padding(DS.Space.xl)
                }
                .onChange(of: context.reveal) { _, reveal in
                    if let reveal { proxy.scrollTo(reveal.key, anchor: .center) }
                }
            }
        } detail: { context in
            if let row = context.row { DrillDemoPage(row: row, loadKey: context.loadKey) }
        }
        .environment(\.drillPlace, .local($path))
        .onAppear { if let startingAt, path == nil { path = DrillPath(item: startingAt) } }
    }
}

#Preview("Gallery to column and page, light") {
    DrillDemoHost().frame(width: 1000, height: 640).preferredColorScheme(.light)
}

#Preview("Gallery to column and page, dark") {
    DrillDemoHost().frame(width: 1000, height: 640).preferredColorScheme(.dark)
}

#Preview("Drilled in, still reading") {
    DrillDemoHost(state: .stillReading(progress: 0.4), startingAt: "billing").frame(width: 1000, height: 640)
}

#Preview("Drilled in, reduce motion") {
    DrillDemoHost(startingAt: "accounts").frame(width: 1000, height: 640)
        .environment(\.dsOverrides, DSAppearanceOverrides(reduceMotion: true))
}
