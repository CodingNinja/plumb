import Foundation
import PlumbClient

/// One line of a code peek: a current line, a line added since the document was verified, or one removed since.
struct ThreadPeekLine: Equatable, Hashable, Sendable, Identifiable {
    enum Kind: Equatable, Hashable, Sendable {
        case context
        case added
        case removed
    }

    var id: Int
    /// The line number in the working tree; nil for a removed line (it is no longer there).
    var number: Int?
    var text: String
    var kind: Kind
}

/// The lines a code peek shows: the current working-tree lines with the hunks changed since verified folded in as a
/// mini-diff (added lines marked, removed lines shown struck above the line that replaced them). Pure: the views draw
/// it, the tests read it.
struct ThreadPeekLines: Equatable, Sendable {
    var lines: [ThreadPeekLine]
    /// Lines a window cut off (above and below), so the card can say there is more.
    var hiddenBefore: Int
    var hiddenAfter: Int
    var language: String?

    var hasChanges: Bool { lines.contains { $0.kind != .context } }
    var isEmpty: Bool { lines.isEmpty }

    /// The most lines one peek draws in the pane; the hover card draws more.
    static let paneLimit = 8
    static let hoverLimit = 14

    init(lines: [ThreadPeekLine], hiddenBefore: Int = 0, hiddenAfter: Int = 0, language: String? = nil) {
        self.lines = lines
        self.hiddenBefore = hiddenBefore
        self.hiddenAfter = hiddenAfter
        self.language = language
    }

    /// Folds `hunks` into the current lines (the first at `startLine`). With no current lines the hunks themselves are
    /// drawn (a deleted file's last text). The window opens one line above the first change so the change is always
    /// on screen.
    init(startLine: Int, lines code: [String]?, language: String?, hunks: [DiffHunk], limit: Int) {
        var merged = code.map { Self.merge($0, from: startLine, hunks: hunks) } ?? Self.hunkLines(hunks)
        var before = 0
        if let first = merged.firstIndex(where: { $0.kind != .context }), first > 1, merged.count > limit {
            before = min(first - 1, merged.count - limit)
            merged.removeFirst(before)
        }
        var after = 0
        if merged.count > limit {
            after = merged.count - limit
            merged.removeLast(after)
        }
        self.init(lines: merged.enumerated().map { index, line in
            var line = line
            line.id = index
            return line
        }, hiddenBefore: before, hiddenAfter: after, language: language)
    }

    private static func merge(_ code: [String], from start: Int, hunks: [DiffHunk]) -> [ThreadPeekLine] {
        var added = Set<Int>()
        var removedBefore: [Int: [String]] = [:]
        for hunk in hunks {
            var newLine = Int(hunk.newStart)
            for line in hunk.lines {
                switch line.op {
                case .added:
                    added.insert(newLine)
                    newLine += 1
                case .removed:
                    removedBefore[newLine, default: []].append(line.text)
                default:
                    newLine += 1
                }
            }
        }
        var out: [ThreadPeekLine] = []
        for (offset, text) in code.enumerated() {
            let number = start + offset
            for removed in removedBefore[number] ?? [] {
                out.append(ThreadPeekLine(id: 0, number: nil, text: removed, kind: .removed))
            }
            out.append(ThreadPeekLine(id: 0, number: number, text: text, kind: added.contains(number) ? .added : .context))
        }
        for removed in removedBefore[start + code.count] ?? [] {
            out.append(ThreadPeekLine(id: 0, number: nil, text: removed, kind: .removed))
        }
        return out
    }

    private static func hunkLines(_ hunks: [DiffHunk]) -> [ThreadPeekLine] {
        var out: [ThreadPeekLine] = []
        for hunk in hunks {
            var newLine = Int(hunk.newStart)
            for line in hunk.lines {
                switch line.op {
                case .added:
                    out.append(ThreadPeekLine(id: 0, number: newLine, text: line.text, kind: .added))
                    newLine += 1
                case .removed:
                    out.append(ThreadPeekLine(id: 0, number: nil, text: line.text, kind: .removed))
                default:
                    out.append(ThreadPeekLine(id: 0, number: newLine, text: line.text, kind: .context))
                    newLine += 1
                }
            }
        }
        return out
    }
}
