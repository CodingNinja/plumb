import PlumbClient
import PlumbDesign
import SwiftUI

/// The Agents page on the drill-in (nav-11): what an item's key says, the rows of the narrow column, and the Sessions
/// list and receipt page. Keys: "stack-3", "directive-7", "problem-<id>", "session-<id>".
enum AgentDrillKey {
    static func key(_ item: AgentContextItem) -> String {
        switch item {
        case let .stack(id): "stack-\(id)"
        case let .directive(id): "directive-\(id)"
        case let .problem(id): "problem-\(id)"
        }
    }

    static func item(_ key: String) -> AgentContextItem? {
        if key.hasPrefix("stack-"), let id = Int(key.dropFirst(6)) { return .stack(id) }
        if key.hasPrefix("directive-"), let id = Int(key.dropFirst(10)) { return .directive(id) }
        if key.hasPrefix("problem-") { return .problem(String(key.dropFirst(8))) }
        return nil
    }

    static func session(_ id: String) -> String { "session-\(id)" }

    static func sessionID(_ key: String) -> String? { key.hasPrefix("session-") ? String(key.dropFirst(8)) : nil }
}

/// One thing of the Agents page as a row of the narrow column.
struct AgentDrillRow: DrillRowContent {
    var id: String { key }
    let key: String
    let symbol: String
    let title: String
    let healthText: String
    let healthHelp: String
    let tone: DrillTone
}

extension AgentContextModel {
    /// The rows of the narrow column for the open lens: the agents and their problems, the rules, or the sessions.
    func drillRows(sessions: AgentSessionsModel?) -> [AgentDrillRow] {
        switch lens {
        case .reads:
            guard phase == .ready else { return [] }
            let loadRows = loads.map { load in
                AgentDrillRow(
                    key: AgentDrillKey.key(.stack(load.id)), symbol: "text.and.command.macwindow", title: AgentWords.agent(load.agent),
                    healthText: load.problems > 0 ? String(localized: HealthWords.count(load.problems)) : AgentWords.string("agents.drill.load.fine"),
                    healthHelp: AgentWords.string(load.problems > 0 ? "agents.drill.load.help" : "agents.drill.load.fine.help"),
                    tone: load.problems > 0 ? .watch : .good
                )
            }
            let problemRows = (checkedProblemRows + possibleProblemRows).map { row in
                AgentDrillRow(
                    key: AgentDrillKey.key(.problem(row.findingID)), symbol: "exclamationmark.triangle", title: row.title,
                    healthText: FindingsWords.state(row.state), healthHelp: AgentWords.string("agents.drill.problem.help"),
                    tone: ProblemCounts.isChecked(row) ? .watch : .quiet
                )
            }
            return loadRows + problemRows
        case .rules:
            guard phase == .ready else { return [] }
            return shownDirectives.map { entry in
                AgentDrillRow(
                    key: AgentDrillKey.key(.directive(entry.id)), symbol: "list.bullet.rectangle", title: entry.row.text,
                    healthText: AgentWords.modality(entry.row.modality), healthHelp: AgentWords.string("agents.drill.rule.help"), tone: .quiet
                )
            }
        case .sessions:
            return (sessions?.sessions ?? []).filter { $0.matches(search) }.map { AgentDrillRow(receipt: $0) }
        }
    }
}

extension AgentSessionReceipt {
    /// Whether the page's search words all appear in the assistant's name (as shown or as sent), the branch or the day.
    func matches(_ search: String) -> Bool {
        let words = search.split(whereSeparator: \.isWhitespace).map { $0.lowercased() }
        guard !words.isEmpty else { return true }
        let day = startedAt.formatted(.dateTime.day().month(.abbreviated))
        let longDay = startedAt.formatted(.dateTime.day().month(.wide))
        let haystack = [agent, AgentWords.agent(agent), branch ?? "", day, longDay].joined(separator: " ").lowercased()
        return words.allSatisfy { haystack.contains($0) }
    }
}

extension AgentDrillRow {
    init(receipt: AgentSessionReceipt) {
        let day = receipt.startedAt.formatted(.dateTime.day().month(.abbreviated))
        key = AgentDrillKey.session(receipt.sessionID)
        symbol = "clock.arrow.circlepath"
        title = AgentWords.string("agents.drill.session.title \(AgentWords.agent(receipt.agent)) \(day)")
        if receipt.live {
            healthText = AgentWords.string("agents.drill.session.live")
            healthHelp = AgentWords.string("agents.drill.session.live.help")
            tone = .good
        } else {
            let time = (receipt.endedAt ?? receipt.startedAt).formatted(date: .omitted, time: .shortened)
            healthText = AgentWords.string("agents.drill.session.done \(time)")
            healthHelp = AgentWords.string("agents.drill.session.done.help")
            tone = .quiet
        }
    }
}

/// The Sessions lens as a list to pick from: each session is a line, and the receipt opens on the right.
struct AgentSessionsOverview: View {
    @Bindable var model: AgentSessionsModel
    /// What the page's search field says; only sessions that match stay.
    let search: String
    let enter: @MainActor (String) -> Void
    @State private var selection: String?

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView.loading()
            case .unavailable:
                StateView.empty(
                    symbol: "exclamationmark.circle", title: LocalizedStringResource(stringLiteral: AgentSessionsText.unavailableTitle),
                    message: LocalizedStringResource(stringLiteral: AgentSessionsText.unavailableBody)
                )
            case let .failed(error):
                StateView.failure(error) { Task { await model.load() } }
            case .ready where model.sessions.isEmpty:
                StateView.empty(
                    symbol: AgentsLens.sessions.symbolName, title: LocalizedStringResource(stringLiteral: AgentSessionsText.emptyTitle),
                    message: LocalizedStringResource(stringLiteral: AgentSessionsText.emptyBody)
                )
            case .ready where shown.isEmpty:
                StateView.empty(
                    symbol: "magnifyingglass", title: ShellText.agentContext("agents.sessions.nomatch.title"),
                    message: ShellText.agentContext("agents.sessions.nomatch.message \(search.trimmingCharacters(in: .whitespacesAndNewlines))")
                )
            case .ready:
                List(shown, id: \.sessionID, selection: $selection) { receipt in
                    sessionLine(receipt).tag(receipt.sessionID).opensOnDoubleClick { enter(AgentDrillKey.session(receipt.sessionID)) }
                }
                .listStyle(.inset)
                .opensOnReturn(selection) { enter(AgentDrillKey.session($0)) }
                .accessibilityLabel(Text(verbatim: AgentWords.string("agents.lens.sessions")))
            }
        }
        .task { await model.load() }
        .accessibilityIdentifier("agents.sessions")
    }

    private var shown: [AgentSessionReceipt] { model.sessions.filter { $0.matches(search) } }

    private func sessionLine(_ receipt: AgentSessionReceipt) -> some View {
        let row = AgentDrillRow(receipt: receipt)
        return HStack(spacing: DS.Space.s) {
            Image(systemName: row.symbol).foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: row.title).font(Font.ds.bodyEmph)
                if let branch = receipt.branch {
                    Text(verbatim: AgentSessionsText.onBranch(branch)).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                }
            }
            Spacer(minLength: DS.Space.s)
            Label { Text(verbatim: row.healthText) } icon: { Image(systemName: row.tone.symbol) }
                .font(Font.ds.caption).foregroundStyle(row.tone.color)
                .help(Text(verbatim: row.healthHelp))
        }
        .padding(.vertical, DS.Space.xxs)
        .accessibilityElement(children: .combine)
    }
}

/// One session's page: its receipt, in plain words, with Review.
struct AgentSessionDetail: View {
    let receipt: AgentSessionReceipt

    var body: some View {
        KnowledgeDetailFrame {
            Text(verbatim: AgentDrillRow(receipt: receipt).title).font(Font.ds.title1).accessibilityAddTraits(.isHeader)
            AgentSessionRow(receipt: receipt)
        }
    }
}

extension View {
    /// Opening a row the way Mac lists do: a double-click.
    func opensOnDoubleClick(_ open: @escaping () -> Void) -> some View {
        onTapGesture(count: 2, perform: open)
    }

    /// Opening the picked row with Return.
    func opensOnReturn<Item>(_ picked: Item?, _ open: @escaping (Item) -> Void) -> some View {
        onKeyPress(.return) {
            guard let picked else { return .ignored }
            open(picked)
            return .handled
        }
    }
}
