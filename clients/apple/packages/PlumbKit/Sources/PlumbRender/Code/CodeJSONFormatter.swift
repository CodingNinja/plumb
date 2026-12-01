import Foundation
import PlumbClient

/// Pretty-prints JSON for display only (lead-70; Plumb never writes the repository, so the source stays as written).
/// A small strict RFC 8259 reader over the UTF-8 bytes that writes the document back with a 2-space indent:
/// keys keep their order, duplicate keys stay, and strings and numbers are copied byte for byte (escapes, exponent
/// and trailing zeros included), so nothing is parsed into a value and re-printed. Pure and synchronous; it is called
/// from the render builder, which runs off the main actor. Anything that does not parse, or is too big, gives nil and
/// the caller shows the text as written.
enum CodeJSONFormatter {
    /// Larger blocks stay as written (bounded work per block).
    static let maxBytes = 256 * 1024
    /// Deeper documents stay as written (the reader is recursive).
    static let maxDepth = 128

    struct Formatted: Equatable {
        /// The formatted text, ending with a newline like the source blocks do.
        var text: String
        /// Token spans (UTF-8 offsets into `text`) so the formatted view keeps its colours: keys are properties.
        var highlights: [CodeHighlight]

        static func == (lhs: Formatted, rhs: Formatted) -> Bool {
            lhs.text == rhs.text && lhs.highlights.map { [$0.start, $0.end] } == rhs.highlights.map { [$0.start, $0.end] }
        }
    }

    /// Whether a block with this info-string language is a candidate: tagged json, or untagged.
    static func isCandidate(language: String) -> Bool {
        language == "json" || language.isEmpty
    }

    /// The formatted text, or nil when `text` is not one JSON object or array (an untagged block that merely
    /// looks like prose, a scalar, a document with comments or trailing commas, ...) or is over the size bounds.
    static func format(_ text: String) -> Formatted? {
        let utf8 = text.utf8
        guard utf8.count <= maxBytes, utf8.count >= 2 else { return nil }
        var writer = Writer(bytes: Array(utf8))
        guard writer.run() else { return nil }
        guard let formatted = String(bytes: writer.out, encoding: .utf8) else { return nil }
        return Formatted(text: formatted, highlights: writer.highlights)
    }

    /// True when the text already spans several lines, which is how a reader wrote it on purpose; the default view
    /// then stays as written.
    static func isMultiLine(_ text: String) -> Bool {
        var body = Substring(text)
        while let last = body.last, last.isWhitespace { body = body.dropLast() }
        while let first = body.first, first.isWhitespace { body = body.dropFirst() }
        return body.contains("\n")
    }

    private struct Writer {
        let bytes: [UInt8]
        var position = 0
        var out: [UInt8] = []
        var highlights: [CodeHighlight] = []

        init(bytes: [UInt8]) {
            self.bytes = bytes
            out.reserveCapacity(bytes.count * 2)
        }

        mutating func run() -> Bool {
            skipSpace()
            guard position < bytes.count, bytes[position] == UInt8(ascii: "{") || bytes[position] == UInt8(ascii: "[") else { return false }
            guard value(depth: 0) else { return false }
            skipSpace()
            guard position == bytes.count else { return false }
            out.append(UInt8(ascii: "\n"))
            return true
        }

        mutating func skipSpace() {
            while position < bytes.count, [0x20, 0x09, 0x0A, 0x0D].contains(bytes[position]) { position += 1 }
        }

        mutating func indent(_ depth: Int) {
            out.append(UInt8(ascii: "\n"))
            out.append(contentsOf: repeatElement(UInt8(ascii: " "), count: depth * 2))
        }

        mutating func mark(_ token: SyntaxToken, from start: Int) {
            highlights.append(CodeHighlight(start: Int64(start), end: Int64(out.count), token: token))
        }

        mutating func value(depth: Int) -> Bool {
            guard depth < CodeJSONFormatter.maxDepth, position < bytes.count else { return false }
            switch bytes[position] {
            case UInt8(ascii: "{"): return container(open: "{", close: "}", depth: depth, members: true)
            case UInt8(ascii: "["): return container(open: "[", close: "]", depth: depth, members: false)
            case UInt8(ascii: "\""): return string(token: .string)
            case UInt8(ascii: "t"): return literal("true")
            case UInt8(ascii: "f"): return literal("false")
            case UInt8(ascii: "n"): return literal("null")
            default: return number()
            }
        }

        mutating func container(open: Character, close: Character, depth: Int, members: Bool) -> Bool {
            out.append(open.asciiValue ?? 0)
            position += 1
            skipSpace()
            if position < bytes.count, bytes[position] == close.asciiValue {
                position += 1
                out.append(close.asciiValue ?? 0)
                return true
            }
            while true {
                indent(depth + 1)
                skipSpace()
                if members {
                    guard position < bytes.count, bytes[position] == UInt8(ascii: "\""), string(token: .property) else { return false }
                    skipSpace()
                    guard position < bytes.count, bytes[position] == UInt8(ascii: ":") else { return false }
                    position += 1
                    out.append(contentsOf: [UInt8(ascii: ":"), UInt8(ascii: " ")])
                    skipSpace()
                }
                guard value(depth: depth + 1) else { return false }
                skipSpace()
                guard position < bytes.count else { return false }
                let next = bytes[position]
                position += 1
                if next == UInt8(ascii: ",") {
                    out.append(next)
                    continue
                }
                guard next == close.asciiValue else { return false }
                indent(depth)
                out.append(next)
                return true
            }
        }

        /// A string copied as written; control characters inside are invalid JSON, escapes are checked.
        mutating func string(token: SyntaxToken) -> Bool {
            let start = out.count
            out.append(bytes[position])
            position += 1
            while position < bytes.count {
                let byte = bytes[position]
                position += 1
                out.append(byte)
                if byte == UInt8(ascii: "\"") {
                    mark(token, from: start)
                    return true
                }
                if byte < 0x20 { return false }
                if byte == UInt8(ascii: "\\") {
                    guard position < bytes.count else { return false }
                    let escape = bytes[position]
                    position += 1
                    out.append(escape)
                    switch escape {
                    case UInt8(ascii: "\""), UInt8(ascii: "\\"), UInt8(ascii: "/"), UInt8(ascii: "b"), UInt8(ascii: "f"),
                         UInt8(ascii: "n"), UInt8(ascii: "r"), UInt8(ascii: "t"):
                        break
                    case UInt8(ascii: "u"):
                        guard position + 4 <= bytes.count, bytes[position ..< position + 4].allSatisfy(\.isHex) else { return false }
                        out.append(contentsOf: bytes[position ..< position + 4])
                        position += 4
                    default:
                        return false
                    }
                }
            }
            return false
        }

        mutating func literal(_ word: StaticString) -> Bool {
            let count = word.utf8CodeUnitCount
            let expected = UnsafeBufferPointer(start: word.utf8Start, count: count)
            guard position + count <= bytes.count, bytes[position ..< position + count].elementsEqual(expected) else { return false }
            let start = out.count
            out.append(contentsOf: expected)
            position += count
            mark(.keyword, from: start)
            return true
        }

        /// -? (0 | [1-9][0-9]*) (. [0-9]+)? ([eE] [+-]? [0-9]+)?, copied as written.
        mutating func number() -> Bool {
            let start = position
            if position < bytes.count, bytes[position] == UInt8(ascii: "-") { position += 1 }
            guard position < bytes.count, bytes[position].isDigit else { return false }
            if bytes[position] == UInt8(ascii: "0") {
                position += 1
            } else {
                digits()
            }
            if position < bytes.count, bytes[position] == UInt8(ascii: ".") {
                position += 1
                guard digits() else { return false }
            }
            if position < bytes.count, bytes[position] == UInt8(ascii: "e") || bytes[position] == UInt8(ascii: "E") {
                position += 1
                if position < bytes.count, bytes[position] == UInt8(ascii: "+") || bytes[position] == UInt8(ascii: "-") { position += 1 }
                guard digits() else { return false }
            }
            let from = out.count
            out.append(contentsOf: bytes[start ..< position])
            mark(.number, from: from)
            return true
        }

        @discardableResult
        mutating func digits() -> Bool {
            let start = position
            while position < bytes.count, bytes[position].isDigit { position += 1 }
            return position > start
        }
    }
}

private extension UInt8 {
    var isDigit: Bool { self >= 0x30 && self <= 0x39 }
    var isHex: Bool { isDigit || (self >= 0x41 && self <= 0x46) || (self >= 0x61 && self <= 0x66) }
}
