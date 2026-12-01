import Foundation
@testable import PlumbRender
import Testing

/// Where a wrapped code line may break (lead-70): after whitespace and after `,` or `;` outside a quoted string,
/// never inside a word, a number or a quoted token.
@Suite("Code wrap points")
struct CodeWrapTests {
    private func breaks(_ line: String) -> [Int] {
        CodeWrap.breakOffsets(in: line).sorted()
    }

    @Test func compactJSONBreaksOnlyAfterCommasAndAtSpacesInsideAString() {
        let line = #"{"slnt":"high","wght":700,"name":"a b"}"#
        let units = Array(line.utf16)
        let offsets = breaks(line)
        // Before "wght", before "name", and between the words of the string.
        #expect(offsets.map { String(decoding: units[$0 ..< min($0 + 4, units.count)], as: UTF16.self) } == ["\"wgh", "\"nam", "b\"}"])
        // "slnt":"high" is one piece: no break after the colon, none inside either string.
        let piece = Range(NSRange(location: 1, length: #""slnt":"high""#.utf16.count))!
        #expect(offsets.allSatisfy { !piece.contains($0) })
    }

    @Test func whitespaceBreaksAfterTheRunNotInsideItOrInTheIndent() {
        #expect(breaks("a  b c") == [3, 5], "before b and before c, not between the two spaces")
        #expect(breaks("  indented") == [], "an indent and one token has nowhere to break")
        #expect(breaks("    two words") == [8])
    }

    @Test func punctuationInsideQuotesAndEscapesNeverBreaks() {
        let line = #"x = "a,b;c \" d,e",y"#
        let units = Array(line.utf16)
        let afterPunctuation = breaks(line).filter { [0x2C, 0x3B].contains(units[$0 - 1]) }
        #expect(afterPunctuation == [units.count - 1], "only the comma after the closing quote")
        // The escaped quote does not end the string: the comma after `d` is still inside it.
        #expect(!breaks(line).contains(units.count - 3))
    }

    @Test func noBreakAtTheEdgesOrBeforeWhitespace() {
        for line in ["", "a", ",", "a,", "a, ", ", b", "a ,b", ";;"] {
            let units = Array(line.utf16)
            for offset in breaks(line) {
                #expect(offset > 0 && offset < units.count, "\(line.debugDescription)")
                #expect(units[offset] != 0x20 && units[offset] != 0x09, "\(line.debugDescription)")
            }
        }
    }

    /// The property that matters: whatever the line, every allowed break has a blank or `,`/`;` just before it
    /// and the start of a new token just after it.
    @Test func everyAllowedBreakSitsBetweenTokens() {
        let samples = [
            #"{"a":1,"b":[1,2,3],"c":{"d":"e f","g":null}}"#,
            "func trim(_ id: String, limit: Int) -> Int { return limit }",
            "SELECT a,b,c FROM t WHERE x = 'y z'; SELECT 1;",
            "\tindented\t, tab  and  spaces",
            #"let s = "quoted, with \"escape\" and; punctuation", t = 1"#,
            "日本語 テキスト, 混在 ☕ emoji",
        ]
        for line in samples {
            let units = Array(line.utf16)
            for offset in breaks(line) {
                let before = units[offset - 1]
                let after = units[offset]
                #expect([0x20, 0x09, 0x2C, 0x3B].contains(before), "\(line.debugDescription) @\(offset)")
                #expect(after != 0x20 && after != 0x09, "\(line.debugDescription) @\(offset)")
            }
        }
    }

    @Test func aLongTokenHasNoBreakAtAll() {
        #expect(breaks(String(repeating: "x", count: 500)).isEmpty)
        #expect(breaks("\"" + String(repeating: "a", count: 300) + "\"").isEmpty)
    }

    @Test func hangingIndentIsLeadingColumnsPlusTwo() {
        #expect(CodeWrap.indentColumns(of: "x") == 2)
        #expect(CodeWrap.indentColumns(of: "    x") == 6)
        #expect(CodeWrap.indentColumns(of: "\tx") == 6)
        #expect(CodeWrap.indentColumns(of: " \t x") == 8)
        #expect(CodeWrap.indentColumns(of: "") == 2)
    }
}
