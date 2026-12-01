import Foundation

/// The text the reader's find bar searches (b2-34): the installed text, with every table's attachment character
/// replaced by the table's own text (cells separated by tabs, rows by line breaks), so a search reaches the cells that
/// live in attachment views and not in the text storage. Code blocks, headings and paragraphs are plain text already.
///
/// Pure value: ranges of the searched text ("virtual") map to ranges of the installed text ("real") and back. A match
/// inside a table maps to the table's attachment character, which is what the reader selects and scrolls to.
struct ReaderFindText: Equatable, Sendable {
    /// One run of the searched text and where it sits in the installed text.
    struct Piece: Equatable, Sendable {
        var virtual: NSRange
        var real: NSRange
        var isTable: Bool
    }

    /// What stands for a table that has no text at all, so its attachment character still has a place.
    static let emptyTable = "\u{FFFC}"

    let string: String
    let pieces: [Piece]
    /// UTF-16 length of `string`.
    let length: Int
    /// UTF-16 length of the installed text.
    let realLength: Int

    /// `text` is the installed text; `tables` are the UTF-16 locations of table attachment characters in it with the
    /// text each stands for.
    /// `hidden` are UTF-16 locations of characters the reader shows as nothing (the code wrap markers,
    /// `CodeWrap.breakCharacter`): a search skips them, so "a,b" finds the wrapped `a,b` (audit ENG-20).
    init(text: String, tables: [(location: Int, text: String)], hidden: [Int] = []) {
        let source = text as NSString
        var out = ""
        var pieces: [Piece] = []
        var realCursor = 0
        var virtualCursor = 0
        func appendText(upTo end: Int) {
            guard end > realCursor else { return }
            let range = NSRange(location: realCursor, length: end - realCursor)
            out += source.substring(with: range)
            pieces.append(Piece(virtual: NSRange(location: virtualCursor, length: range.length), real: range, isTable: false))
            virtualCursor += range.length
            realCursor = end
        }
        let specials = (tables.map { (location: $0.location, text: Optional($0.text)) } + hidden.map { (location: $0, text: String?.none) })
            .sorted { $0.location < $1.location }
        for table in specials where table.location >= realCursor && table.location < source.length {
            appendText(upTo: table.location)
            guard let tableText = table.text else {
                realCursor = table.location + 1
                continue
            }
            let content = tableText.isEmpty ? Self.emptyTable : tableText
            let length = (content as NSString).length
            out += content
            pieces.append(Piece(virtual: NSRange(location: virtualCursor, length: length), real: NSRange(location: table.location, length: 1), isTable: true))
            virtualCursor += length
            realCursor = table.location + 1
        }
        appendText(upTo: source.length)
        string = out
        self.pieces = pieces
        length = virtualCursor
        realLength = source.length
    }

    /// A table as the text a search reads: cells of a row separated by tabs, rows by line breaks, header first.
    static func tableText(header: [String], rows: [[String]]) -> String {
        ([header] + rows).map { $0.joined(separator: "\t") }.joined(separator: "\n")
    }

    /// The piece that holds `location` of the searched text (the last piece for the end of the text).
    func piece(atVirtual location: Int) -> Piece? {
        var low = 0, high = pieces.count - 1
        while low <= high {
            let mid = (low + high) / 2
            let piece = pieces[mid]
            if location < piece.virtual.location { high = mid - 1 } else if location >= piece.virtual.upperBound { low = mid + 1 } else { return piece }
        }
        return pieces.last
    }

    /// The piece that holds `location` of the installed text.
    func piece(atReal location: Int) -> Piece? {
        var low = 0, high = pieces.count - 1
        while low <= high {
            let mid = (low + high) / 2
            let piece = pieces[mid]
            if location < piece.real.location { high = mid - 1 } else if location >= piece.real.upperBound { low = mid + 1 } else { return piece }
        }
        // A hidden character sits between pieces: the one after it.
        return low < pieces.count ? pieces[low] : pieces.last
    }

    /// The installed range a match of the searched text covers; a match in a table covers its attachment character.
    func real(forVirtual range: NSRange) -> NSRange {
        guard !pieces.isEmpty else { return range }
        if range.location >= length { return NSRange(location: realLength, length: 0) }
        guard let first = piece(atVirtual: range.location) else { return range }
        let start = first.isTable ? first.real.location : first.real.location + (range.location - first.virtual.location)
        guard range.length > 0 else { return NSRange(location: start, length: 0) }
        let lastChar = min(range.upperBound, length) - 1
        guard let last = piece(atVirtual: lastChar) else { return range }
        let end = last.isTable ? last.real.upperBound : last.real.location + (lastChar - last.virtual.location) + 1
        return NSRange(location: start, length: max(0, end - start))
    }

    /// The searched range an installed range covers; a table's attachment character covers all of the table's text.
    func virtual(forReal range: NSRange) -> NSRange {
        guard !pieces.isEmpty else { return range }
        if range.location >= realLength { return NSRange(location: length, length: 0) }
        guard let first = piece(atReal: range.location) else { return range }
        let start = first.isTable ? first.virtual.location : first.virtual.location + max(0, range.location - first.real.location)
        guard range.length > 0 else { return NSRange(location: start, length: 0) }
        let lastChar = min(range.upperBound, realLength) - 1
        guard let last = piece(atReal: lastChar) else { return range }
        let end = last.isTable ? last.virtual.upperBound : last.virtual.location + (lastChar - last.real.location) + 1
        return NSRange(location: start, length: max(0, end - start))
    }

    /// Whether any part of the searched `range` is inside a table.
    func touchesTable(_ range: NSRange) -> Bool {
        pieces.contains { $0.isTable && NSIntersectionRange($0.virtual, range).length > 0 }
    }

    /// Every place `needle` occurs (case and diacritics ignored, as the find bar does by default), in order.
    func matches(of needle: String) -> [NSRange] {
        let trimmed = needle
        guard !trimmed.isEmpty, length > 0 else { return [] }
        let haystack = string as NSString
        var found: [NSRange] = []
        var cursor = 0
        while cursor < haystack.length {
            let range = haystack.range(
                of: trimmed, options: [.caseInsensitive, .diacriticInsensitive], range: NSRange(location: cursor, length: haystack.length - cursor)
            )
            if range.location == NSNotFound || range.length == 0 { break }
            found.append(range)
            cursor = range.upperBound
        }
        return found
    }
}
