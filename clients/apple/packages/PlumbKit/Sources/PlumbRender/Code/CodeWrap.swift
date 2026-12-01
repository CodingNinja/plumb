import Foundation

/// Where a long code line may wrap (lead-70). Code has no word boundaries the system line breaker knows: it would
/// break `"slnt":"high"` in the middle of the string, and TextKit offers no hook to choose break points. So the
/// builder marks the allowed breaks (see `breakCharacter`) and lays wrapped code out with word wrapping: a line breaks only
///  - after whitespace, after the line's first token (the space stays at the end of the upper line; whitespace
///    inside a quoted string counts, so a long sentence in a string still wraps between words), or
///  - after a `,` or `;` that is outside a double-quoted string (the natural seam of JSON, argument lists, SQL),
/// and never inside a word, a number or a quoted token. A single token longer than the column has no allowed break;
/// TextKit then breaks it where it must. Pure: offsets are UTF-16, like NSString and the text storage.
enum CodeWrap {
    /// Columns of hanging indent added to the line's own leading whitespace for the continuation lines.
    static let hangingColumns = 2
    /// Width of a tab in columns when measuring a line's indent.
    static let tabColumns = 4

    /// The UTF-16 offsets in `line` before which a break is allowed.
    static func breakOffsets(in line: String) -> Set<Int> {
        let units = Array(line.utf16)
        var allowed = Set<Int>()
        var inString = false
        var escaped = false
        var seenText = false
        for (index, unit) in units.enumerated() {
            if !isBlank(unit) { seenText = true }
            if inString {
                if escaped {
                    escaped = false
                } else if unit == Self.backslash {
                    escaped = true
                } else if unit == Self.quote {
                    inString = false
                }
            } else if unit == Self.quote {
                inString = true
            }
            let next = index + 1
            // Not inside the indentation: a line of one token after its indent has nowhere to break.
            guard next < units.count, seenText else { continue }
            if isBlank(unit) {
                // After a run of whitespace, before the next token.
                if !isBlank(units[next]) { allowed.insert(next) }
            } else if !inString, unit == Self.comma || unit == Self.semicolon {
                if !isBlank(units[next]) { allowed.insert(next) }
            }
        }
        return allowed
    }

    /// The zero-width space the builder puts at the allowed breaks that the system line breaker does not know
    /// (after `,` and `;` that are followed by a token). The line breaker, in word-wrap mode, breaks after it and at
    /// whitespace and nowhere else short of a token wider than the column. It has no width and no glyph; the reader
    /// takes it out of what Copy puts on the pasteboard (ReaderNSTextView.writeSelection), and Copy code uses the
    /// source, which never had it.
    static let breakCharacter: Character = "\u{200B}"

    /// The UTF-16 offsets where the builder inserts `breakCharacter`: the allowed breaks that follow a `,` or `;`
    /// (whitespace breaks need no help).
    static func insertionOffsets(in line: String) -> [Int] {
        let units = Array(line.utf16)
        return breakOffsets(in: line).filter { units[$0 - 1] == comma || units[$0 - 1] == semicolon }.sorted()
    }

    /// Columns of leading whitespace plus the hanging indent: where the continuation lines start.
    static func indentColumns(of line: String) -> Int {
        var columns = 0
        for unit in line.utf16 {
            if unit == Self.space {
                columns += 1
            } else if unit == Self.tab {
                columns += tabColumns
            } else {
                break
            }
        }
        return columns + hangingColumns
    }

    private static func isBlank(_ unit: UInt16) -> Bool { unit == space || unit == tab }

    private static let space: UInt16 = 0x20
    private static let tab: UInt16 = 0x09
    private static let quote: UInt16 = 0x22
    private static let backslash: UInt16 = 0x5C
    private static let comma: UInt16 = 0x2C
    private static let semicolon: UInt16 = 0x3B
}
