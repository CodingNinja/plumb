import Foundation
import PlumbClient
@testable import PlumbRender

/// Builds render trees over a synthetic source text, so every SourceRange is real: each call appends its text to
/// `source` and returns the node with the span it occupies. Markup the tree does not hold as text (`**`, `- `,
/// `> `, newlines) goes in with `markup(_:)`. Tests use it for kinds fixtures-demo has no example of (block quotes,
/// thematic breaks, hard breaks, tasks in every state) and for the 5,000-line timing tree.
struct SyntheticTree {
    private(set) var source = ""
    private var bytes = 0
    private var line: Int64 = 1
    private var column: Int64 = 1
    private var nextID = 0

    static let docUID = "d_synthetic"

    mutating func markup(_ text: String) {
        _ = span(text)
    }

    /// Appends `text` and returns its span.
    mutating func span(_ text: String) -> SourceRange {
        let start = bytes
        let startLine = line
        let startColumn = column
        for scalar in text.unicodeScalars {
            let count = Int64(scalar.utf8.count)
            if scalar == "\n" {
                line += 1
                column = 1
            } else {
                column += count
            }
        }
        bytes += text.utf8.count
        source += text
        return SourceRange(startLine: startLine, startColumn: startColumn, endLine: line, endColumn: column, startOffset: Int64(start), endOffset: Int64(bytes))
    }

    /// The span from `start` to the current end.
    func span(from start: SourceRange) -> SourceRange {
        SourceRange(
            startLine: start.startLine,
            startColumn: start.startColumn,
            endLine: line,
            endColumn: column,
            startOffset: start.startOffset,
            endOffset: Int64(bytes)
        )
    }

    /// An empty span at the current end (where a node starts).
    var here: SourceRange {
        SourceRange(startLine: line, startColumn: column, endLine: line, endColumn: column, startOffset: Int64(bytes), endOffset: Int64(bytes))
    }

    mutating func id() -> String {
        nextID += 1
        return String(format: "b_%04d", nextID)
    }

    // MARK: Inlines

    mutating func text(_ text: String) -> RenderInline {
        RenderInline(range: span(text), data: .text(RenderText(text: text)))
    }

    mutating func emphasis(_ text: String) -> RenderInline {
        wrapped("*", text) { .emphasis(RenderSpan(children: [$0])) }
    }

    mutating func strong(_ text: String) -> RenderInline {
        wrapped("**", text) { .strong(RenderSpan(children: [$0])) }
    }

    mutating func strikethrough(_ text: String) -> RenderInline {
        wrapped("~~", text) { .strikethrough(RenderSpan(children: [$0])) }
    }

    mutating func code(_ text: String, mention: LinkResolution? = nil) -> RenderInline {
        let range = span("`\(text)`")
        return RenderInline(range: range, data: .code(RenderInlineCode(
            text: text,
            mention: mention.map { RenderCodeMention(mentionKind: .symbol, resolution: $0) }
        )))
    }

    mutating func link(_ text: String, target: String, status: LinkStatus) -> RenderInline {
        let start = here
        markup("[")
        let child = self.text(text)
        markup("](\(target))")
        let resolution = LinkResolution(status: status, path: status == .externalUnchecked ? nil : target, url: status == .externalUnchecked ? target : nil)
        return RenderInline(range: span(from: start), data: .link(RenderLink(children: [child], rawTarget: target, resolution: resolution)))
    }

    mutating func wikilink(_ text: String, status: LinkStatus) -> RenderInline {
        let range = span("[[\(text)]]")
        return RenderInline(range: range, data: .wikilink(RenderWikilink(text: text, rawTarget: text, resolution: LinkResolution(status: status, path: text))))
    }

    mutating func mention(_ text: String, status: LinkStatus) -> RenderInline {
        RenderInline(range: span(text), data: .mention(RenderMention(mentionKind: .path, text: text, resolution: LinkResolution(status: status, path: text))))
    }

    mutating func softBreak() -> RenderInline {
        RenderInline(range: span("\n"), data: .softBreak(RenderEmpty()))
    }

    mutating func hardBreak() -> RenderInline {
        RenderInline(range: span("  \n"), data: .hardBreak(RenderEmpty()))
    }

    private mutating func wrapped(_ mark: String, _ text: String, _ make: (RenderInline) -> RenderInlineData) -> RenderInline {
        let start = here
        markup(mark)
        let child = self.text(text)
        markup(mark)
        return RenderInline(range: span(from: start), data: make(child))
    }

    // MARK: Blocks

    mutating func paragraph(_ build: (inout SyntheticTree) -> [RenderInline]) -> RenderBlock {
        let start = here
        let inlines = build(&self)
        let range = span(from: start)
        markup("\n\n")
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .paragraph(RenderParagraph(inlines: inlines)))
    }

    mutating func heading(_ level: Int, _ title: String, anchor: String) -> RenderBlock {
        let start = here
        markup(String(repeating: "#", count: level) + " ")
        let inline = text(title)
        let range = span(from: start)
        markup("\n\n")
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .heading(RenderHeading(level: Int64(level), inlines: [inline], anchor: anchor)))
    }

    mutating func rule() -> RenderBlock {
        let range = span("---")
        markup("\n\n")
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .thematicBreak(RenderEmpty()))
    }

    mutating func code(language: String, _ text: String) -> RenderBlock {
        let start = here
        markup("```\(language)\n\(text)\n```")
        let range = span(from: start)
        markup("\n\n")
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .code(RenderCode(language: language, info: language, text: text + "\n")))
    }

    /// A list; each item is (task, text, nested list items).
    mutating func list(ordered: Bool = false, start: Int64 = 1, tight: Bool = true, _ items: [Item], depth: Int = 0) -> RenderBlock {
        let begin = here
        var built: [RenderListItem] = []
        for (index, item) in items.enumerated() {
            let itemStart = here
            markup(String(repeating: "  ", count: depth))
            markup(ordered ? "\(start + Int64(index)). " : "- ")
            switch item.task {
            case .open: markup("[ ] ")
            case .done: markup("[x] ")
            default: break
            }
            let paragraphStart = here
            let inline = text(item.text)
            let paragraph = RenderBlock(id: id(), range: span(from: paragraphStart), sectionPath: [], data: .paragraph(RenderParagraph(inlines: [inline])))
            markup("\n")
            if !tight {
                markup("\n")
            }
            var children = [paragraph]
            if !item.children.isEmpty {
                children.append(list(ordered: false, tight: tight, item.children, depth: depth + 1))
            }
            built.append(RenderListItem(task: item.task, range: span(from: itemStart), children: children))
        }
        let range = span(from: begin)
        if depth == 0 {
            markup("\n")
        }
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .list(RenderList(ordered: ordered, start: start, tight: tight, items: built)))
    }

    struct Item {
        var task: ListItemTask = .none
        var text: String
        var children: [Item] = []
    }

    mutating func quote(_ build: (inout SyntheticTree) -> [RenderBlock]) -> RenderBlock {
        let start = here
        markup("> ")
        let children = build(&self)
        return RenderBlock(id: id(), range: span(from: start), sectionPath: [], data: .blockquote(RenderBlockquote(children: children)))
    }

    /// A paragraph inside a quote (no blank line after it).
    mutating func quoteParagraph(_ text: String) -> RenderBlock {
        let start = here
        let inline = self.text(text)
        let range = span(from: start)
        markup("\n")
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .paragraph(RenderParagraph(inlines: [inline])))
    }

    func page(
        _ blocks: [RenderBlock],
        anchors: [RenderAnchor] = [],
        contentOid: String = "c_synthetic",
        snapshotID: String = "s_1",
        nextCursor: String? = nil
    ) -> RenderPage {
        RenderPage(
            docUID: Self.docUID,
            contentOid: contentOid,
            rendererVersion: "synthetic-1",
            anchors: anchors,
            blocks: blocks,
            totalBlocks: Int64(blocks.count),
            nextCursor: nextCursor,
            meta: ResultMeta(snapshotID: snapshotID, generation: 1, indexedAt: Date(timeIntervalSince1970: 1_792_746_000), stale: false)
        )
    }
}

/// The core-blocks page: every core block and inline kind once, over a real synthetic source.
enum CoreBlocksPage {
    struct Built {
        var tree: SyntheticTree
        var page: RenderPage
        /// Block ids by role, for assertions.
        var ids: [String: String]
    }

    static func make() -> Built {
        var tree = SyntheticTree()
        var ids: [String: String] = [:]
        var blocks: [RenderBlock] = []
        func add(_ role: String, _ block: RenderBlock) {
            ids[role] = block.id
            blocks.append(block)
        }
        add("title", tree.heading(1, "Core blocks", anchor: "core-blocks"))
        add("inlines", tree.paragraph { t in
            [
                t.text("Body with "), t.emphasis("emphasis"), t.text(", "), t.strong("strong"), t.text(", "), t.strikethrough("struck"),
                t.text(", "), t.code("inline code"), t.text(" and a "), t.link("guide", target: "docs/guide.md", status: .ok), t.softBreak(),
                t.text("plus an "), t.link("external site", target: "https://example.com", status: .externalUnchecked), t.text(" and a "),
                t.link("missing page", target: "docs/gone.md", status: .missingFile), t.text("."), t.hardBreak(),
                t.text("Mentions: "), t.mention("src/trim/README.md", status: .ok), t.text(", "), t.code(
                    "trim_gateway()",
                    mention: LinkResolution(status: .missingSymbol, symbol: "trim_gateway")
                ),
                t.text(" and "), t.wikilink("Setup", status: .ok), t.text(" — naïve café."),
            ]
        })
        add("h2", tree.heading(2, "Lists", anchor: "lists"))
        add("bullets", tree.list([
            .init(text: "First bullet", children: [.init(text: "Nested bullet", children: [.init(text: "Deeper bullet")])]),
            .init(text: "Second bullet"),
        ]))
        add("ordered", tree.list(ordered: true, start: 3, tight: false, [.init(text: "Third step"), .init(text: "Fourth step")]))
        add("tasks", tree.list([.init(task: .open, text: "Open task"), .init(task: .done, text: "Done task")]))
        add("h3", tree.heading(3, "Quotes and rules", anchor: "quotes-and-rules"))
        add("quote", tree.quote { t in
            [t.quoteParagraph("A quoted line."), t.quote { t in [t.quoteParagraph("A nested quote.")] }]
        })
        tree.markup("\n")
        add("rule", tree.rule())
        add("h4", tree.heading(4, "Fourth level", anchor: "fourth-level"))
        add("h5", tree.heading(5, "Fifth level", anchor: "fifth-level"))
        add("h6", tree.heading(6, "Sixth level", anchor: "sixth-level"))
        add("code", tree.code(language: "swift", "let answer = 42"))
        let anchors = [
            RenderAnchor(slug: "core-blocks", blockID: ids["title"] ?? "", source: .heading),
            RenderAnchor(slug: "lists", blockID: ids["h2"] ?? "", source: .heading),
            RenderAnchor(slug: "custom-tasks", blockID: ids["tasks"] ?? "", source: .custom),
        ]
        return Built(tree: tree, page: tree.page(blocks, anchors: anchors), ids: ids)
    }
}
