import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// The display-only JSON pretty-printer (lead-70): exact bytes for strings and numbers, key order kept, silent
/// refusal of anything that is not one JSON object or array, bounded size.
@Suite("Code JSON formatter")
struct CodeJSONFormatterTests {
    private func format(_ text: String) -> String? {
        CodeJSONFormatter.format(text)?.text
    }

    @Test func formatsWithTwoSpacesAndAFinalNewline() {
        #expect(format("{\"a\":1,\"b\":[1,2,{\"c\":null}],\"d\":{}}") == """
        {
          "a": 1,
          "b": [
            1,
            2,
            {
              "c": null
            }
          ],
          "d": {}
        }

        """)
        #expect(format("[]") == "[]\n")
        #expect(format("  \n{ \"a\" :\t[ ] }\n\n") == "{\n  \"a\": []\n}\n")
    }

    @Test func keysKeepTheirOrderAndDuplicatesStay() {
        #expect(format("{\"z\":1,\"a\":2,\"z\":3,\"m\":{\"y\":0,\"b\":0}}") == "{\n  \"z\": 1,\n  \"a\": 2,\n  \"z\": 3,\n  \"m\": {\n    \"y\": 0,\n    \"b\": 0\n  }\n}\n")
    }

    @Test func numbersAndStringsAreCopiedByteForByte() throws {
        let numbers = ["0", "-0", "1.0", "1.50", "1e10", "1E+2", "-2.5e-3", "12345678901234567890", "0.1000000000000000055511151231257827", "100"]
        for number in numbers {
            #expect(format("[\(number)]") == "[\n  \(number)\n]\n", "\(number)")
        }
        let strings = ["\"\\u00e9\\n\\\"q\\\" \\/ \\\\\"", "\"é ☕ 日本\"", "\"  spaced  \"", "\"\""]
        for string in strings {
            #expect(format("{\"k\":\(string)}") == "{\n  \"k\": \(string)\n}\n", "\(string)")
        }
        let escapedKey = "\"a\\\"b\""
        #expect(format("{\(escapedKey):1}") == "{\n  \(escapedKey): 1\n}\n")
    }

    @Test func formattingIsIdempotent() throws {
        let once = try #require(format("{\"a\":[1,2,{\"b\":\"c\"}],\"d\":true}"))
        #expect(format(once) == once)
    }

    @Test func rejectsWhatIsNotOneObjectOrArray() {
        let bad = [
            "", "{", "[1,]", "{\"a\":1,}", "{'a':1}", "{\"a\" 1}", "{a:1}", "[01]", "[1.]", "[.5]", "[+1]", "[1e]", "[NaN]", "[tru]",
            "{\"a\":\"unterminated}", "{\"a\":\"tab\there\"}", "{\"a\":\"\\x\"}", "{\"a\":\"\\u12\"}", "[1] [2]", "[1] x", "// c\n{}",
            "{\"a\":1} // c", "42", "\"text\"", "true", "null", "plain prose that is not json", "[1 2]", "{\"a\":1 \"b\":2}", "{,}", "[,1]",
        ]
        for text in bad {
            #expect(format(text) == nil, "\(text.debugDescription)")
        }
    }

    @Test func sizeAndDepthAreBounded() {
        let item = "{\"id\":1,\"name\":\"abc\"},"
        let fits = "[" + String(repeating: item, count: (CodeJSONFormatter.maxBytes - 16) / item.utf8.count) + "1]"
        #expect(fits.utf8.count <= CodeJSONFormatter.maxBytes)
        #expect(CodeJSONFormatter.format(fits) != nil)
        let large = "[" + String(repeating: item, count: CodeJSONFormatter.maxBytes / item.utf8.count + 1) + "1]"
        #expect(large.utf8.count > CodeJSONFormatter.maxBytes)
        #expect(CodeJSONFormatter.format(large) == nil, "larger blocks stay as written")
        let deep = String(repeating: "[", count: CodeJSONFormatter.maxDepth + 1) + String(repeating: "]", count: CodeJSONFormatter.maxDepth + 1)
        #expect(CodeJSONFormatter.format(deep) == nil)
        let allowed = String(repeating: "[", count: CodeJSONFormatter.maxDepth) + String(repeating: "]", count: CodeJSONFormatter.maxDepth)
        #expect(CodeJSONFormatter.format(allowed) != nil)
    }

    @Test func aMaximumSizeDocumentFormatsQuickly() {
        let item = "{\"id\":1,\"name\":\"abc\",\"tags\":[\"x\",\"y\"],\"ok\":true},"
        let text = "[" + String(repeating: item, count: (CodeJSONFormatter.maxBytes - 16) / item.utf8.count) + "1]"
        let start = ContinuousClock.now
        #expect(CodeJSONFormatter.format(text) != nil)
        // Timing only warns (performance gets one pass at the end); a hang is what this would catch.
        #expect(start.duration(to: .now) < .seconds(30))
    }

    @Test func tokenSpansAreUTF8OffsetsIntoTheFormattedText() throws {
        let result = try #require(CodeJSONFormatter.format("{\"é\":\"☕\",\"n\":-1.5e3,\"t\":true,\"z\":null}"))
        let bytes = Array(result.text.utf8)
        var seen: [(String, SyntaxToken)] = []
        for span in result.highlights {
            let slice = String(decoding: bytes[Int(span.start) ..< Int(span.end)], as: UTF8.self)
            seen.append((slice, span.token))
        }
        let expected: [(String, SyntaxToken)] = [
            ("\"é\"", .property), ("\"☕\"", .string), ("\"n\"", .property), ("-1.5e3", .number), ("\"t\"", .property),
            ("true", .keyword), ("\"z\"", .property), ("null", .keyword),
        ]
        #expect(seen.map(\.0) == expected.map(\.0))
        #expect(seen.map(\.1) == expected.map(\.1))
        // In order and not overlapping, as the render tree carries them.
        for (a, b) in zip(result.highlights, result.highlights.dropFirst()) { #expect(a.end <= b.start) }
    }

    @Test func candidatesAndMultiLineDetection() {
        #expect(CodeJSONFormatter.isCandidate(language: "json"))
        #expect(CodeJSONFormatter.isCandidate(language: ""))
        #expect(!CodeJSONFormatter.isCandidate(language: "yaml"))
        #expect(!CodeJSONFormatter.isMultiLine("{\"a\":1}\n"))
        #expect(CodeJSONFormatter.isMultiLine("{\n\"a\":1}\n"))
        #expect(!CodeJSONFormatter.isMultiLine("\n{\"a\":1}\n\n"))
    }
}
