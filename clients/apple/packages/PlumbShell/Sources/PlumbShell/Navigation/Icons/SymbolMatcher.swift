import Foundation

/// Turns text into comparable words: lower case, split at punctuation, paths and camelCase, plurals folded, noise words
/// dropped. Used for both a system's text and the symbols' keywords, so the two always agree.
enum SymbolWords {
    private static let noise: Set<String> = [
        "the", "and", "for", "of", "to", "an", "in", "on", "with", "is", "are", "that", "this", "it", "as", "by", "from",
        "at", "or", "be", "our", "its", "all", "src", "pkg", "internal", "cmd",
    ]

    /// The distinct folded words of `text`, in first-seen order.
    static func words(_ text: String) -> [String] {
        var seen = Set<String>()
        var out: [String] = []
        for raw in pieces(text) {
            let word = fold(raw.lowercased())
            if word.count >= 2, !noise.contains(word), seen.insert(word).inserted { out.append(word) }
        }
        return out
    }

    /// Splits at anything that is not a letter or digit and at lower-to-upper camelCase seams ("PaymentGateway").
    private static func pieces(_ text: String) -> [String] {
        var pieces: [String] = []
        var current = ""
        var previousWasLower = false
        for character in text {
            if character.isLetter || character.isNumber {
                if character.isUppercase, previousWasLower, !current.isEmpty {
                    pieces.append(current)
                    current = ""
                }
                current.append(character)
                previousWasLower = character.isLowercase
            } else {
                if !current.isEmpty { pieces.append(current) }
                current = ""
                previousWasLower = false
            }
        }
        if !current.isEmpty { pieces.append(current) }
        return pieces
    }

    /// Folds simple plurals so "invoices", "invoice" and "Invoice" agree. Words like "status" and "access" keep their s.
    static func fold(_ word: String) -> String {
        guard word.count > 3 else { return word }
        if word.hasSuffix("ies") { return String(word.dropLast(3)) + "y" }
        if word.hasSuffix("sses") || word.hasSuffix("xes") || word.hasSuffix("ches") || word.hasSuffix("shes") {
            return String(word.dropLast(2))
        }
        if word.hasSuffix("ss") || word.hasSuffix("us") || word.hasSuffix("is") { return word }
        if word.hasSuffix("s") { return String(word.dropLast()) }
        return word
    }
}

/// Version 1 of the icon pick: scores a system's words against each symbol's keywords. Name words weigh 3, folder
/// names 2 and summary words 1; a word that equals a keyword scores twice a word that only starts the same way (at
/// least four letters, so "auth" finds "authentication"). Ties go to list order. A score of 0 means "no match": `pick`
/// returns nil and the caller shows the generic system symbol.
public struct KeywordSymbolMatcher: SystemIconPicking {
    public static let nameWeight = 3
    public static let folderWeight = 2
    public static let summaryWeight = 1

    public init() {}

    public func pick(_ input: SystemIconInput, from symbols: [CuratedSymbol]) async -> CuratedSymbol.ID? {
        best(for: input, from: symbols)?.symbol.id
    }

    /// The top symbol and its score, nil when nothing scores.
    public func best(for input: SystemIconInput, from symbols: [CuratedSymbol]) -> (symbol: CuratedSymbol, score: Int)? {
        ranked(input, from: symbols).first
    }

    /// Every symbol with a score above 0, best first (ties in list order).
    public func ranked(_ input: SystemIconInput, from symbols: [CuratedSymbol]) -> [(symbol: CuratedSymbol, score: Int)] {
        let fields: [(words: [String], weight: Int)] = [
            (SymbolWords.words(input.title), Self.nameWeight),
            (SymbolWords.words(input.folders.joined(separator: " ")), Self.folderWeight),
            (SymbolWords.words(input.summary), Self.summaryWeight),
        ]
        var scored: [(offset: Int, symbol: CuratedSymbol, score: Int)] = []
        for (offset, symbol) in symbols.enumerated() {
            var score = 0
            for field in fields {
                for word in field.words { score += field.weight * Self.points(for: word, against: symbol.stems) }
            }
            if score > 0 { scored.append((offset, symbol, score)) }
        }
        return scored.sorted { ($0.score, $1.offset) > ($1.score, $0.offset) }.map { ($0.symbol, $0.score) }
    }

    /// 2 for a word that is a keyword, 1 for one that starts a keyword (or that a keyword starts), 0 otherwise.
    private static func points(for word: String, against stems: [String]) -> Int {
        var best = 0
        for stem in stems {
            if stem == word { return 2 }
            if best == 0, min(stem.count, word.count) >= 4, stem.hasPrefix(word) || word.hasPrefix(stem) { best = 1 }
        }
        return best
    }
}
