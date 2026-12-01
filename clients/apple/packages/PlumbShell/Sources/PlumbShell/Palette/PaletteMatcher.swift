import Foundation

/// Client-side matching for the palette: the words of a query against titles, paths and command names (Systems,
/// Decisions, Ideas and Commands have no server search, and a document's title and path are matched here so a word
/// being typed finds it, which the daemon's whole-word full-text search cannot). Pure and `Sendable`: it runs off the
/// main thread.
public enum PaletteMatcher {
    /// Lower-cased, accent-free text: what both sides of a comparison are folded to.
    public static func fold(_ text: String) -> String {
        text.folding(options: [.caseInsensitive, .diacriticInsensitive], locale: nil)
    }

    /// The words of a query (letters, digits, underscores and the path and dot characters inside a word).
    public static func terms(_ query: String) -> [String] {
        fold(query).split(whereSeparator: { !($0.isLetter || $0.isNumber || $0 == "_" || $0 == "." || $0 == "/" || $0 == "-") }).map(String.init)
    }

    /// How well `terms` match a row, or nil when any word matches nothing. A title match beats a path match, a word start
    /// beats the middle of a word, the whole title beats a part of it, and a short title beats a long one.
    public static func score(title: String, path: String? = nil, terms: [String]) -> Double? {
        guard !terms.isEmpty else { return 0 }
        let foldedTitle = fold(title)
        let foldedPath = path.map(fold)
        let words = foldedTitle.split(whereSeparator: { !($0.isLetter || $0.isNumber) }).map(String.init)
        var total = 0.0
        for term in terms {
            if let value = termScore(term, title: foldedTitle, words: words, path: foldedPath) {
                total += value
            } else {
                return nil
            }
        }
        total /= Double(terms.count)
        let joined = terms.joined(separator: " ")
        if foldedTitle == joined { total += 60 } else if foldedTitle.hasPrefix(joined) { total += 8 }
        return total - Double(min(title.count, 120)) * 0.05
    }

    private static func termScore(_ term: String, title: String, words: [String], path: String?) -> Double? {
        if words.contains(term) { return 100 }
        if words.contains(where: { $0.hasPrefix(term) }) { return 85 }
        if title.contains(term) { return 55 }
        if let path {
            let name = path.split(separator: "/").last.map(String.init) ?? path
            if name.hasPrefix(term) { return 50 }
            if name.contains(term) { return 40 }
            if path.contains(term) { return 28 }
        }
        // A few letters in order, starting at the start of a word ("rcn" for Reconcile Now), never scattered through a long title.
        if term.count >= 3, words.contains(where: { $0.first == term.first }), isSubsequence(term, of: title) { return 12 }
        return nil
    }

    private static func isSubsequence(_ needle: String, of haystack: String) -> Bool {
        var rest = needle[...]
        for character in haystack {
            guard let first = rest.first else { break }
            if character == first { rest = rest.dropFirst() }
        }
        return rest.isEmpty
    }

    /// True when every word is somewhere in `text`.
    public static func containsAll(_ terms: [String], in text: String) -> Bool {
        let folded = fold(text)
        return terms.allSatisfy { folded.contains($0) }
    }

    /// The ranges of `text` the words match, for the highlight. Longest words first so a short word inside a long match
    /// is not marked twice.
    public static func highlightRanges(in text: String, terms: [String]) -> [Range<String.Index>] {
        var ranges: [Range<String.Index>] = []
        for term in terms.sorted(by: { $0.count > $1.count }) where !term.isEmpty {
            var start = text.startIndex
            while start < text.endIndex,
                  let found = text.range(of: term, options: [.caseInsensitive, .diacriticInsensitive], range: start ..< text.endIndex) {
                if !ranges.contains(where: { $0.overlaps(found) }) { ranges.append(found) }
                start = found.upperBound
            }
        }
        return ranges.sorted { $0.lowerBound < $1.lowerBound }
    }

    /// `text` with the characters the daemon matched in bold: `ranges` count Unicode scalars from the start.
    public static func highlighted(_ text: String, ranges: [PaletteRange]) -> AttributedString {
        var result = AttributedString(text)
        let scalars = text.unicodeScalars
        for range in ranges where range.start >= 0 && range.end > range.start && range.end <= scalars.count {
            let lowerScalar = scalars.index(scalars.startIndex, offsetBy: range.start)
            let upperScalar = scalars.index(scalars.startIndex, offsetBy: range.end)
            // Snap to whole characters so a mark never splits a grapheme.
            let lower = text.rangeOfComposedCharacterSequence(at: lowerScalar).lowerBound
            let upper = upperScalar == text.endIndex ? text.endIndex : text.rangeOfComposedCharacterSequence(at: upperScalar).lowerBound
            guard lower < upper,
                  let from = AttributedString.Index(lower, within: result), let to = AttributedString.Index(upper, within: result) else { continue }
            result[from ..< to].inlinePresentationIntent = .stronglyEmphasized
        }
        return result
    }

    /// `text` with the matching words in bold.
    public static func highlighted(_ text: String, terms: [String]) -> AttributedString {
        var result = AttributedString(text)
        for range in highlightRanges(in: text, terms: terms) {
            if let lower = AttributedString.Index(range.lowerBound, within: result), let upper = AttributedString.Index(range.upperBound, within: result) {
                result[lower ..< upper].inlinePresentationIntent = .stronglyEmphasized
            }
        }
        return result
    }
}
