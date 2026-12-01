import Foundation
import PlumbClient
import PlumbDesign
import PlumbRender

/// Maps one `documents.list` row onto the one document card, PlumbDesign's `KnowledgeCard` (APP_DESIGN 5.7.3). Only what the row
/// carries is shown: an engine value that is absent or `unknown` is left out, never guessed. The summary is the
/// document's first paragraph as extracted text (the AI summary is a later milestone, and nothing here says AI).
struct DocumentCardPresenter {
    let now: Date
    let locale: Locale
    /// One formatter for every card (making one per card is the slow part of a grid of hundreds).
    private let ageFormatter: RelativeDateTimeFormatter

    init(now: Date, locale: Locale = .current) {
        self.now = now
        self.locale = locale
        let formatter = RelativeDateTimeFormatter()
        formatter.locale = locale
        formatter.unitsStyle = .abbreviated
        ageFormatter = formatter
    }

    /// The meta line when the card is too narrow for the length too.
    func compactMeta(of row: WireDocumentRow) -> String {
        meta(of: row, includeWords: false)
    }

    /// The card's model, with every string worked out. `summaryLines` is Documents' "Summary lines" setting (0 to 3).
    func model(for row: WireDocumentRow, summaryLines: Int = 3) -> KnowledgeCardModel {
        let freshness = row.freshness.map(DSFreshnessBand.init) ?? .unknown
        let validity = row.validity.map(DSValidity.init) ?? .unknown
        let authority = row.authority.flatMap(DSAuthority.init) ?? .current
        return KnowledgeCardModel(
            title: row.title,
            summary: summary(of: row),
            summaryLines: summaryLines,
            intentTitle: DocumentIntents.title(row.intent),
            family: DocumentIntents.family(row.intent),
            symbol: DocumentIntents.symbol(row.intent),
            freshness: freshness,
            validity: validity,
            authority: authority,
            authorityInferred: false,
            meta: meta(of: row),
            compactMeta: compactMeta(of: row)
        )
    }

    /// The first paragraph, or the path when the document has none (an empty file, a notebook): the path still says
    /// what and where it is.
    func summary(of row: WireDocumentRow) -> String {
        if let text = row.summary?.trimmingCharacters(in: .whitespacesAndNewlines), !text.isEmpty { return text }
        return row.path
    }

    /// "3 wk ago · Claude Code · 1,240 words": age, who changed it and length, each only when known. Health is its
    /// own line on the card (`DSHealthLabel`), so it is not repeated here.
    func meta(of row: WireDocumentRow, includeWords: Bool = true) -> String {
        var parts: [String] = []
        if let date = row.lastChangedAt {
            parts.append(age(date))
        } else {
            parts.append(String(localized: ShellText.library("library.documents.meta.uncommitted")))
        }
        if let author = row.lastAuthor {
            parts.append(author.isYou == true ? String(localized: ShellText.library("library.documents.you")) : author.name)
        }
        if includeWords, let words = row.words, words > 0 {
            parts.append(String(localized: ShellText.library("library.documents.words \(Int(words))")))
        }
        return parts.joined(separator: " · ")
    }

    func age(_ date: Date) -> String {
        ageFormatter.localizedString(for: date, relativeTo: now)
    }
}
