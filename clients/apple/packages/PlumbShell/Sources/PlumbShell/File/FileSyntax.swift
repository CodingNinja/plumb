import PlumbDesign
import SwiftUI

/// Colours a file's code with the design system's syntax colours (Color.ds.syntax*), the same ones the Reader uses.
/// `code.peek` carries no token spans, so this is a light reading of each line: comments, strings, numbers, common
/// keywords, type names and calls. Unknown languages still get comments, strings and numbers.
enum FileSyntax {
    private static let keywords: Set<String> = [
        "func", "function", "def", "fn", "let", "var", "const", "val", "if", "else", "elif", "for", "while", "do", "switch",
        "case", "default", "return", "break", "continue", "class", "struct", "enum", "interface", "protocol", "extension",
        "impl", "trait", "type", "import", "from", "package", "module", "use", "export", "public", "private", "protected",
        "internal", "static", "final", "async", "await", "try", "catch", "throw", "throws", "defer", "go", "select", "range",
        "in", "is", "as", "new", "self", "this", "super", "nil", "null", "None", "true", "false", "True", "False", "guard",
        "where", "init", "override", "mutating", "lazy", "weak", "with", "yield", "lambda", "pub", "mod", "mut", "match",
    ]

    private static func lineComment(for language: String?) -> String {
        switch language?.lowercased() {
        case "python", "ruby", "shell", "bash", "sh", "zsh", "yaml", "yml", "toml", "makefile", "dockerfile", "r", "perl": "#"
        case "sql", "lua", "haskell": "--"
        default: "//"
        }
    }

    /// The lines joined with newlines, coloured.
    static func highlight(_ lines: [String], language: String?) -> AttributedString {
        let comment = lineComment(for: language)
        var result = AttributedString()
        var inBlock = false
        for (index, line) in lines.enumerated() {
            result += highlightLine(Array(line), comment: comment, inBlock: &inBlock)
            if index < lines.count - 1 { result += AttributedString("\n") }
        }
        return result
    }

    private static func piece(_ chars: ArraySlice<Character>, _ color: Color?) -> AttributedString {
        var text = AttributedString(String(chars))
        if let color { text.foregroundColor = color }
        return text
    }

    private static func highlightLine(_ chars: [Character], comment: String, inBlock: inout Bool) -> AttributedString {
        var out = AttributedString()
        let cmt = Array(comment)
        var i = 0
        func hasPrefix(_ p: [Character], at: Int) -> Bool {
            at + p.count <= chars.count && Array(chars[at ..< at + p.count]) == p
        }
        while i < chars.count {
            if inBlock {
                var j = i
                while j < chars.count, !hasPrefix(["*", "/"], at: j) { j += 1 }
                if j < chars.count { j += 2; inBlock = false }
                out += piece(chars[i ..< j], Color.ds.syntaxComment)
                i = j
                continue
            }
            let c = chars[i]
            if hasPrefix(cmt, at: i) {
                out += piece(chars[i...], Color.ds.syntaxComment)
                break
            }
            if comment == "//", hasPrefix(["/", "*"], at: i) {
                inBlock = true
                continue
            }
            if c == "\"" || c == "'" || c == "`" {
                var j = i + 1
                while j < chars.count, chars[j] != c {
                    if chars[j] == "\\" { j += 1 }
                    j += 1
                }
                j = min(j + 1, chars.count)
                out += piece(chars[i ..< j], Color.ds.syntaxString)
                i = j
                continue
            }
            if c.isNumber {
                var j = i
                while j < chars.count, chars[j].isLetter || chars[j].isNumber || chars[j] == "." || chars[j] == "_" { j += 1 }
                out += piece(chars[i ..< j], Color.ds.syntaxNumber)
                i = j
                continue
            }
            if c.isLetter || c == "_" {
                var j = i
                while j < chars.count, chars[j].isLetter || chars[j].isNumber || chars[j] == "_" { j += 1 }
                let word = String(chars[i ..< j])
                let color: Color? =
                    if keywords.contains(word) { Color.ds.syntaxKeyword }
                    else if j < chars.count, chars[j] == "(" { Color.ds.syntaxFunction }
                    else if let first = word.first, first.isUppercase, word.count > 1 { Color.ds.syntaxType }
                    else { nil }
                out += piece(chars[i ..< j], color)
                i = j
                continue
            }
            out += piece(chars[i ..< i + 1], nil)
            i += 1
        }
        return out
    }
}
