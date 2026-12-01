import Foundation
import PlumbClient
@testable import PlumbRender

/// Code blocks over the synthetic source, with token spans the way the render tree carries them (UTF-8 byte
/// offsets into the code text). The spans are written by hand here: PlumbRender has no highlighter, the Go core
/// makes them (M3a), and these fixtures stand in for its output.
enum CodeFixtures {
    struct Fixture {
        var language: String
        var text: String
        /// (substring, token) pairs; the first occurrence of each substring after the previous one is highlighted.
        var tokens: [(String, SyntaxToken)]

        func highlights() -> [CodeHighlight]? {
            guard !tokens.isEmpty else { return nil }
            var out: [CodeHighlight] = []
            var searchFrom = text.startIndex
            for (needle, token) in tokens {
                guard let range = text.range(of: needle, range: searchFrom ..< text.endIndex) else { continue }
                let start = text.utf8.distance(from: text.utf8.startIndex, to: range.lowerBound)
                let end = text.utf8.distance(from: text.utf8.startIndex, to: range.upperBound)
                out.append(CodeHighlight(start: Int64(start), end: Int64(end), token: token))
                searchFrom = range.upperBound
            }
            return out
        }
    }

    static let swift = Fixture(
        language: "swift",
        text: """
        // Trim the gateway
        func trim(_ id: String) -> Int {
            let limit = 42
            return "ok".count + limit
        }
        """,
        tokens: [
            ("// Trim the gateway", .comment), ("func", .keyword), ("trim", .function), ("String", .type), ("Int", .type),
            ("let", .keyword), ("42", .number), ("return", .keyword), ("\"ok\"", .string), ("count", .property),
        ]
    )

    static let go = Fixture(
        language: "go",
        text: """
        package main

        // Trim returns the limit.
        func Trim(id string) int {
        \treturn 42
        }
        """,
        tokens: [("package", .keyword), ("// Trim returns the limit.", .comment), ("func", .keyword), ("Trim", .function), ("string", .type), ("int", .type), ("return", .keyword), ("42", .number)]
    )

    /// A language the core has no grammar for: no spans, plain text.
    static let unknown = Fixture(
        language: "frobnicate",
        text: """
        FROB the widget
          --level 3
        done
        """,
        tokens: []
    )

    static let longLine = Fixture(
        language: "swift",
        text: "let message = \"" + String(repeating: "a very long line that needs wrapping ", count: 6) + "\"\nlet short = 1",
        tokens: [("let", .keyword), ("let", .keyword), ("1", .number)]
    )

    /// A page: a paragraph, the code block, a paragraph. Returns the page and the code block's id.
    static func page(_ fixture: Fixture, intro: String = "Before the code.", outro: String = "After the code.") -> (page: RenderPage, codeID: String, tree: SyntheticTree) {
        var tree = SyntheticTree()
        let before = tree.paragraph { [$0.text(intro)] }
        let code = tree.codeBlock(fixture)
        let after = tree.paragraph { [$0.text(outro)] }
        return (tree.page([before, code, after]), code.id, tree)
    }
}

extension SyntheticTree {
    mutating func codeBlock(_ fixture: CodeFixtures.Fixture) -> RenderBlock {
        let start = here
        markup("```\(fixture.language)\n\(fixture.text)\n```")
        let range = span(from: start)
        markup("\n\n")
        return RenderBlock(
            id: id(),
            range: range,
            sectionPath: [],
            data: .code(RenderCode(language: fixture.language, info: fixture.language, text: fixture.text + "\n", highlights: fixture.highlights()))
        )
    }
}
