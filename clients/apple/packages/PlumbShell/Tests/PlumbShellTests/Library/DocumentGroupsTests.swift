import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

private func row(_ path: String, intent: Intent? = nil, title: String? = nil, changed: Date? = nil, size: Int64 = 10) -> DocumentRow {
    var row = DocumentRow(docUID: "d_\(path)", path: path, title: title ?? path, kind: "markdown", sizeBytes: size)
    row.intent = intent
    row.lastChangedAt = changed
    return row
}

private let now = Date(timeIntervalSince1970: 1_800_000_000)
private var calendar: Calendar {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = TimeZone(identifier: "UTC") ?? .gmt
    return calendar
}

private func build(_ rows: [DocumentRow], _ edit: (inout DocumentsViewOptions) -> Void) -> DocumentsLayout {
    var options = DocumentsViewOptions()
    edit(&options)
    return DocumentsLayoutBuilder.build(rows: rows, options: options, now: now, calendar: calendar)
}

@Suite("Document layout: sort, group, outline")
struct DocumentLayoutTests {
    @Test("options round trip through their stored string; a bad string is rejected")
    func options() {
        var options = DocumentsViewOptions()
        options.mode = .folders
        options.groupBy = .lastChanged
        options.sortKey = .size
        options.ascending = false
        options.summaryLines = 1
        #expect(DocumentsViewOptions(rawValue: options.rawValue) == options)
        #expect(DocumentsViewOptions(rawValue: "nonsense") == nil)
    }

    @Test("kind groups follow the section order, unclassified last, with the chosen order inside")
    func kindGroups() {
        let rows = [
            row("a.md", intent: .plan), row("b.md", intent: .architecture, title: "Zed"), row("c.md"),
            row("d.md", intent: .architecture, title: "Alpha"), row("e.md", intent: .unknown), row("f.md", intent: Intent(rawValue: "brand_new")),
        ]
        let layout = build(rows) { $0.groupBy = .kind }
        #expect(layout.groups.map(\.id) == ["architecture", "plan", "brand_new", "unclassified"])
        #expect(layout.groups[0].rows.map(\.title) == ["Alpha", "Zed"])
        #expect(layout.groups[3].rows.count == 2, "absent and unknown are both not classified yet")
        #expect(layout.showsHeaders)
        #expect(build([]) { $0.groupBy = .kind }.groups.isEmpty)
    }

    @Test("no grouping is one section without headers; sort descending reverses it")
    func noGroups() {
        let rows = [row("a.md", title: "Alpha"), row("b.md", title: "Beta")]
        let layout = build(rows) { $0.groupBy = .none; $0.ascending = false }
        #expect(layout.groups.count == 1 && !layout.showsHeaders)
        #expect(layout.groups[0].rows.map(\.title) == ["Beta", "Alpha"])
    }

    @Test("sort keys: last changed, size, trust")
    func sortKeys() {
        var a = row("a.md", changed: now.addingTimeInterval(-100), size: 5)
        a.authority = AuthorityLabel(rawValue: "historical")
        var b = row("b.md", changed: now.addingTimeInterval(-10), size: 50)
        b.authority = AuthorityLabel(rawValue: "source_of_truth")
        let c = row("c.md", size: 1)
        let rows = [a, b, c]
        #expect(build(rows) { $0.groupBy = .none; $0.sortKey = .lastChanged }.groups[0].rows.map(\.path) == ["c.md", "a.md", "b.md"], "uncommitted sorts as the oldest")
        #expect(build(rows) { $0.groupBy = .none; $0.sortKey = .size; $0.ascending = false }.groups[0].rows.map(\.path) == ["b.md", "a.md", "c.md"])
        #expect(build(rows) { $0.groupBy = .none; $0.sortKey = .trust }.groups[0].rows.map(\.path) == ["b.md", "a.md", "c.md"])
    }

    @Test("last changed groups: today, this week, this month, older, not committed")
    func changedGroups() {
        let day: TimeInterval = 86400
        let rows = [
            row("a.md", changed: now.addingTimeInterval(-60)), row("b.md", changed: now.addingTimeInterval(-400 * day)), row("c.md"),
            row("d.md", changed: now.addingTimeInterval(-day * 0.1)),
        ]
        let ids = build(rows) { $0.groupBy = .lastChanged }.groups.map(\.id)
        #expect(ids.first == "uncommitted" && ids.contains("today") && ids.last == "older")
    }

    @Test("folder groups put the top level first; the outline counts documents under every folder")
    func folders() {
        let rows = [row("README.md"), row("docs/a.md"), row("docs/engine/b.md"), row("docs/engine/c.md"), row("src/d.md")]
        let groups = build(rows) { $0.groupBy = .folder }.groups
        #expect(groups.map(\.id) == ["", "docs", "docs/engine", "src"])

        let tree = build(rows) { $0.mode = .folders }.tree
        #expect(tree.map(\.title) == ["docs", "src", "README.md"], "folders first, then the folder's own documents")
        let docs = tree[0]
        #expect(docs.isFolder && docs.count == 3)
        #expect(docs.children?.map(\.title) == ["engine", "docs/a.md"])
        #expect(docs.children?[0].count == 2 && docs.children?[0].children?.count == 2)
        #expect(tree[2].children == nil, "a document has no children")
    }

    @Test("author and system groups")
    func authorAndSystem() {
        var a = row("a.md"); a.lastAuthor = ActorInfo(kind: .agent, name: "Claude Code")
        var b = row("b.md"); b.lastAuthor = ActorInfo(kind: .human, name: "Dana", isYou: true)
        let c = row("c.md")
        #expect(build([a, b, c]) { $0.groupBy = .author }.groups.map(\.id) == ["~you", "Claude Code", "~unknown"])
        #expect(build([a, b, c]) { $0.groupBy = .system }.groups.count == 1)
    }
}

@Suite("Card navigation")
struct DocumentCardNavigationTests {
    @Test("columns follow the adaptive grid")
    func columns() {
        #expect(DocumentCardNavigation.columns(width: 0, minimum: 240, spacing: 16) == 1)
        #expect(DocumentCardNavigation.columns(width: 240, minimum: 240, spacing: 16) == 1)
        #expect(DocumentCardNavigation.columns(width: 496, minimum: 240, spacing: 16) == 2)
        #expect(DocumentCardNavigation.columns(width: 1000, minimum: 240, spacing: 16) == 3)
    }

    @Test("arrows move across sections and keep the column")
    func navigation() {
        let rows = (1 ... 5).map { row("a\($0).md", intent: .architecture) } + (1 ... 2).map { row("p\($0).md", intent: .plan) }
        let groups = build(rows) { $0.groupBy = .kind }.groups
        func go(_ from: String?, _ direction: DocumentCardNavigation.Direction) -> String? {
            DocumentCardNavigation.move(from: from.map { "d_\($0)" }, direction, in: groups, columns: 2)
        }
        #expect(go(nil, .down) == "d_a1.md", "no selection starts at the first card")
        #expect(go("a1.md", .right) == "d_a2.md")
        #expect(go("a1.md", .left) == nil)
        #expect(go("a1.md", .down) == "d_a3.md")
        #expect(go("a3.md", .up) == "d_a1.md")
        #expect(go("a2.md", .up) == nil)
        #expect(go("a5.md", .right) == "d_p1.md")
        #expect(go("p1.md", .left) == "d_a5.md")
        #expect(go("a4.md", .down) == "d_a5.md", "a short last row: the card below and to the left")
        #expect(go("a3.md", .down) == "d_a5.md")
        #expect(go("a5.md", .down) == "d_p1.md")
        #expect(go("p2.md", .up) == "d_a5.md")
        #expect(go("p2.md", .down) == nil)
    }
}

@Suite("Document groups: the line under each heading (ui-03)")
struct DocumentGroupDescriptionTests {
    @Test("every kind of document has its own plain sentence, and an unclassified group says it has not been sorted yet")
    func everyKindDescribed() {
        var seen = Set<String>()
        for intent in DocumentIntents.order {
            let about = DocumentIntents.about(intent)
            #expect(!about.isEmpty, "\(intent.rawValue) has no description")
            #expect(!about.hasPrefix("library."), "\(intent.rawValue): a raw string key leaked: \(about)")
            #expect(seen.insert(about).inserted, "\(intent.rawValue) repeats another kind's sentence")
        }
        let unclassified = DocumentIntents.about(nil)
        #expect(!unclassified.isEmpty && !seen.contains(unclassified))
        #expect(DocumentIntents.about(.unknown) == unclassified)
    }

    @Test("a kind this build does not know has no description rather than a guess")
    func unknownKind() {
        #expect(DocumentIntents.about(Intent(rawValue: "brand_new")) == "")
    }

    @Test("kind groups carry their description as the subtitle; other groupings carry none")
    func subtitles() {
        let rows = [row("a.md", intent: .plan), row("b.md", intent: .architecture), row("c.md")]
        let kind = build(rows) { $0.groupBy = .kind }
        for group in kind.groups { #expect(!group.subtitle.isEmpty, "\(group.id)") }
        #expect(kind.groups.first { $0.id == "plan" }?.subtitle == DocumentIntents.about(.plan))
        #expect(kind.groups.first { $0.id == DocumentIntents.unclassifiedKey }?.subtitle == DocumentIntents.about(nil))
        for grouping in [DocumentGrouping.none, .folder, .lastChanged] {
            #expect(build(rows) { $0.groupBy = grouping }.groups.allSatisfy { $0.subtitle.isEmpty }, "\(grouping)")
        }
    }
}
