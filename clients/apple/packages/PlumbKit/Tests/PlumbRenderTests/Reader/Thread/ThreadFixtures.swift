import Foundation
import PlumbClient
import struct PlumbClient.CodeLines
@testable import PlumbRender

/// Hand-built wire values for the Thread's tests and snapshots: fixed text, fixed ids, nothing from the clock.
enum ThreadFixtures {
    static let meta = ResultMeta(snapshotID: "s1", generation: 1, indexedAt: Date(timeIntervalSince1970: 1_700_000_000), stale: false)

    static func lines(_ path: String, from start: Int64, _ text: [String], language: String? = "swift") -> CodeLines {
        CodeLines(path: path, startLine: start, lines: text, language: language)
    }

    /// A hunk that replaces one old line with one new line at `line`, with a line of context on each side.
    static func replaceHunk(at line: Int64, old: String, new: String, before: String, after: String) -> DiffHunk {
        DiffHunk(
            oldStart: line - 1, oldLines: 3, newStart: line - 1, newLines: 3,
            lines: [
                DiffLine(op: .context, text: before),
                DiffLine(op: .removed, text: old),
                DiffLine(op: .added, text: new),
                DiffLine(op: .context, text: after),
            ]
        )
    }

    static let governorPath = "Sources/EngineTrim/TrimGovernor.swift"

    static var governorLines: CodeLines {
        lines(governorPath, from: 40, [
            "struct TrimGovernor {",
            "    let rateHz: Int",
            "    var limit = kRateHz * 2",
            "    mutating func step() {",
            "        accumulator += rateHz",
            "    }",
        ])
    }

    /// Four rows: a changed symbol (direct), a file (direct), a structural symbol without a peek, a semantic file.
    static func items(blocks: [String]) -> [ImplementationItem] {
        let b = { (index: Int) in blocks.indices.contains(index) ? [blocks[index]] : [] }
        return [
            ImplementationItem(
                rank: 1, targetKind: .symbol, path: governorPath, symbol: "TrimGovernor", tier: .direct, basis: .observed,
                peek: governorLines,
                changedHunks: [replaceHunk(
                    at: 42,
                    old: "    var limit = kRateHz",
                    new: "    var limit = kRateHz * 2",
                    before: "    let rateHz: Int",
                    after: "    mutating func step() {"
                )],
                blockIds: b(0) + b(1)
            ),
            ImplementationItem(
                rank: 2, targetKind: .file, path: "Sources/EngineTrim/TrimLimits.swift", tier: .direct, basis: .observed,
                peek: lines("Sources/EngineTrim/TrimLimits.swift", from: 1, ["let kRateHz = 50", "let kMaxTrim = 12"]),
                changedHunks: [], blockIds: b(2)
            ),
            ImplementationItem(
                rank: 3, targetKind: .symbol, path: "src/trim/trim_controller.cpp", symbol: "TrimController::tick", tier: .structural, basis: .inferred,
                changedHunks: [], blockIds: b(3)
            ),
            ImplementationItem(
                rank: 4, targetKind: .file, path: "docs/notes/trim.md", tier: .semantic, basis: .hypothesis,
                peek: lines("docs/notes/trim.md", from: 1, ["Trim runs at the control rate."], language: nil),
                changedHunks: [], blockIds: []
            ),
        ]
    }

    /// The four rows with their paragraphs spread over the document's headings: the governor symbol is discussed under
    /// the first and third heading, the limits file under the second, the controller under the fourth, and the notes
    /// file by no paragraph. The grouped pane lists: 1 governor, 2 limits, 3 governor, 4 controller, related notes.
    static func spread(over document: RenderDocument) -> [ImplementationItem] {
        let headings = ThreadOutline(document: document).entries.map(\.id)
        let blocks: [[String]] = [[headings[0], headings[2]], [headings[1]], [headings[3]], []]
        return zip(items(blocks: []), blocks).map { item, ids in
            var item = item
            item.blockIds = ids
            return item
        }
    }

    static func result(_ items: [ImplementationItem], next: String? = nil, anchor: String? = nil) -> ImplementationResult {
        ImplementationResult(anchor: anchor, items: items, nextCursor: next, meta: meta)
    }

    static func codePeek(symbol: String? = nil, changed: Bool = true) -> CodePeek {
        CodePeek(
            path: governorPath, symbol: symbol, contentOid: "o1", lines: governorLines,
            changedHunks: changed ? [replaceHunk(
                at: 42,
                old: "    var limit = kRateHz",
                new: "    var limit = kRateHz * 2",
                before: "    let rateHz: Int",
                after: "    mutating func step() {"
            )] : [],
            meta: meta
        )
    }
}

extension ThreadPeekLines {
    /// The wire's code lines folded with hunks, the way a row or a hover peek builds them.
    init(lines code: CodeLines?, hunks: [DiffHunk], limit: Int) {
        self.init(startLine: Int(code?.startLine ?? 1), lines: code?.lines, language: code?.language, hunks: hunks, limit: limit)
    }
}
