import PlumbDesign
import SwiftUI

/// A README's text as the folder page shows it: headings, paragraphs, lists, quotes and code, with inline Markdown.
/// Not the reader (which opens with "Open in Reader"): a calm preview of the folder's own voice, as GitHub shows a
/// README under the file list. Raw HTML and image lines are left out of the preview.
enum ReadmeBlocks {
    enum Block: Hashable {
        case heading(level: Int, text: String)
        case paragraph(String)
        case bullet(String)
        case quote(String)
        case code(String)
        /// A list item with its nesting depth (0 is the top); only produced when `parse` is asked for nesting.
        case item(depth: Int, marker: String, text: String)
    }

    /// `nesting` keeps nested lists and wrapped list lines (a decision's Context); the folder preview keeps flat bullets.
    static func parse(_ lines: [String], nesting: Bool = false) -> [Block] {
        var blocks: [Block] = []
        var paragraph: [String] = []
        var code: [String]?
        var indents: [Int] = []
        func marker(_ line: String) -> (marker: String, text: String)? {
            if line.hasPrefix("- ") || line.hasPrefix("* ") || line.hasPrefix("+ ") { return ("\u{2022}", String(line.dropFirst(2))) }
            if let dot = line.firstIndex(of: "."), !line[..<dot].isEmpty, line[..<dot].allSatisfy(\.isNumber),
               line[line.index(after: dot)...].hasPrefix(" ") {
                return (String(line[...dot]), line[line.index(after: dot)...].trimmingCharacters(in: .whitespaces))
            }
            return nil
        }
        func flush() {
            if !paragraph.isEmpty {
                blocks.append(.paragraph(paragraph.joined(separator: " ")))
                paragraph = []
            }
        }
        for raw in lines {
            let line = raw.trimmingCharacters(in: .whitespaces)
            if line.hasPrefix("```") || line.hasPrefix("~~~") {
                if let open = code {
                    blocks.append(.code(open.joined(separator: "\n")))
                    code = nil
                } else {
                    flush()
                    code = []
                }
                continue
            }
            if code != nil {
                code?.append(raw)
                continue
            }
            if line.isEmpty {
                flush()
            } else if nesting, let item = marker(line) {
                flush()
                let indent = raw.prefix { $0 == " " || $0 == "\t" }.reduce(0) { $0 + ($1 == "\t" ? 4 : 1) }
                while let last = indents.last, last > indent { indents.removeLast() }
                if indents.last != indent { indents.append(indent) }
                let depth = min(indents.count - 1, 3)
                blocks.append(.item(depth: depth, marker: depth == 0 ? item.marker : (item.marker == "\u{2022}" ? "\u{2013}" : item.marker), text: item.text))
            } else if nesting, paragraph.isEmpty, raw.first == " " || raw.first == "\t", case let .item(depth, marker, text)? = blocks.last {
                blocks[blocks.count - 1] = .item(depth: depth, marker: marker, text: text + " " + line)
            } else if line.hasPrefix("#") {
                indents = []
                flush()
                let level = line.prefix { $0 == "#" }.count
                let text = line.dropFirst(level).trimmingCharacters(in: .whitespaces)
                if !text.isEmpty { blocks.append(.heading(level: min(level, 4), text: text)) }
            } else if line.hasPrefix("- ") || line.hasPrefix("* ") || line.hasPrefix("+ ") {
                flush()
                blocks.append(.bullet(String(line.dropFirst(2))))
            } else if let dot = line.firstIndex(of: "."), line[..<dot].allSatisfy(\.isNumber), !line[..<dot].isEmpty,
                      line[line.index(after: dot)...].hasPrefix(" ") {
                flush()
                blocks.append(.bullet(line.trimmingCharacters(in: .whitespaces)))
            } else if line.hasPrefix(">") {
                flush()
                blocks.append(.quote(line.dropFirst().trimmingCharacters(in: .whitespaces)))
            } else if line.hasPrefix("<") || line.hasPrefix("![") || line.hasPrefix("[![") || line.allSatisfy({ "-=*_|: ".contains($0) }) {
                flush()
            } else {
                paragraph.append(line)
            }
        }
        if let open = code { blocks.append(.code(open.joined(separator: "\n"))) }
        flush()
        return blocks
    }

    /// The first paragraph in plain text: what the folder says about itself, for the Overview's summary.
    static func firstParagraph(_ lines: [String]) -> String? {
        for block in parse(lines) {
            if case let .paragraph(text) = block {
                return String(inline(text).characters)
            }
        }
        return nil
    }

    static func inline(_ text: String) -> AttributedString {
        (try? AttributedString(markdown: text, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(text)
    }
}

struct ReadmeView: View {
    let lines: [String]
    /// The most blocks shown before "Open in Reader" takes over (a long README stays a preview).
    var limit = 80
    /// Nested lists and a calmer rhythm, for prose that is the page's own (a decision's Context), not a preview.
    var article = false
    /// What a tapped link does; nil leaves the system's way (the browser).
    var openLink: ((URL) -> Void)?

    var body: some View {
        let blocks = ReadmeBlocks.parse(lines, nesting: article)
        VStack(alignment: .leading, spacing: article ? DS.Space.m : DS.Space.s) {
            ForEach(Array(blocks.prefix(limit).enumerated()), id: \.offset) { _, block in
                view(for: block)
            }
            if blocks.count > limit {
                Text(FolderText.string("folder.readme.more"))
                    .font(.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .textSelection(.enabled)
        .environment(\.openURL, OpenURLAction { url in
            guard let openLink else { return .systemAction }
            openLink(url)
            return .handled
        })
    }

    @ViewBuilder private func view(for block: ReadmeBlocks.Block) -> some View {
        switch block {
        case let .heading(level, text):
            Text(ReadmeBlocks.inline(text))
                .font(level == 1 ? .ds.title2 : level == 2 ? .ds.title3 : .ds.headline)
                .padding(.top, level <= 2 ? DS.Space.s : 0)
                .accessibilityAddTraits(.isHeader)
        case let .paragraph(text):
            Text(ReadmeBlocks.inline(text)).font(.ds.body).fixedSize(horizontal: false, vertical: true)
        case let .bullet(text):
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
                Text(verbatim: "•").foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
                Text(ReadmeBlocks.inline(text)).font(.ds.body).fixedSize(horizontal: false, vertical: true)
            }
            .padding(.leading, DS.Space.s)
        case let .item(depth, marker, text):
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Text(verbatim: marker).foregroundStyle(Color.ds.labelSecondary).monospacedDigit().accessibilityHidden(true)
                Text(ReadmeBlocks.inline(text)).font(.ds.body).fixedSize(horizontal: false, vertical: true)
            }
            .padding(.leading, DS.Space.xs + CGFloat(depth) * DS.Space.l)
        case let .quote(text):
            Text(ReadmeBlocks.inline(text))
                .font(.ds.body)
                .foregroundStyle(Color.ds.labelSecondary)
                .padding(.leading, DS.Space.s)
                .overlay(alignment: .leading) { Rectangle().fill(Color.ds.separator).frame(width: 2) }
        case let .code(text):
            ScrollView(.horizontal) {
                Text(verbatim: text).font(.system(.callout, design: .monospaced)).padding(DS.Space.s)
            }
            .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: 6))
        }
    }
}
