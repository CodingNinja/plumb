import Foundation
import PlumbClient
import PlumbDesign

/// A code peek's card: what the hover shows over a path or symbol.
struct HoverCodePeek: Equatable, Sendable {
    var title: String
    /// The path under a symbol's name.
    var subtitle: String?
    var lines: ThreadPeekLines
    var changedSinceVerified: Bool
}

/// What a hover peek shows (APP_DESIGN 4.5.9): current lines with a mini-diff, a document's knowledge card, a
/// footnote's text, or one honest sentence when the text is not there.
enum HoverPeekContent: Equatable, Sendable {
    case code(HoverCodePeek)
    case document(KnowledgeCardModel)
    case footnote(String)
    case notice(String)

    /// Loads what `target` shows from the session's panels (cached per path, range, symbol and document). Nil when
    /// there is nothing to say (no document open, a footnote whose text is not installed).
    @MainActor
    static func load(_ target: PeekTarget, session: ReaderSession) async -> HoverPeekContent? {
        switch target {
        case let .code(path, symbol, line):
            guard let panels = session.panels else { return nil }
            let state = await panels.codePeek(path: path, lineRange: line.map(PeekTarget.lineRange(around:)), symbol: symbol)
            switch state {
            case let .ready(peek): return .code(code(peek))
            case .loading: return nil
            default: return state.notice.map { .notice($0) }
            }
        case let .document(docUID):
            guard let panels = session.panels else { return nil }
            let state = await panels.docPeek(docUID: docUID)
            switch state {
            case let .ready(detail): return .document(card(detail))
            case .loading: return nil
            default: return state.notice.map { .notice($0) }
            }
        case let .footnote(label, blockID):
            guard let block = session.document?.block(id: blockID) else { return nil }
            return footnote(block: block, label: label)
        }
    }

    static func code(_ peek: CodePeek) -> HoverCodePeek {
        let name = (peek.path as NSString).lastPathComponent
        return HoverCodePeek(
            title: peek.symbol ?? (name.isEmpty ? peek.path : name),
            subtitle: peek.symbol == nil ? nil : peek.path,
            lines: ThreadPeekLines(
                startLine: Int(peek.lines.startLine), lines: peek.lines.lines, language: peek.lines.language,
                hunks: peek.changedHunks, limit: ThreadPeekLines.hoverLimit
            ),
            changedSinceVerified: !peek.changedHunks.isEmpty
        )
    }

    /// A target document's card: its intent, freshness, seal, authority and the one observed sentence that explains
    /// its state. The card has no AI summary here (documents.get carries none), so it never shows a hypothesis mark.
    static func card(_ detail: DocumentDetail) -> KnowledgeCardModel {
        let header = detail.header
        let reason = detail.clocks.freshness.topReason ?? ""
        var relationships: [String] = []
        if let successor = detail.provenance.supersededBy {
            relationships.append(ThreadText.format("card.supersededBy", "Superseded by %@", successor.title ?? successor.path))
        }
        if detail.tabCounts.links > 0 {
            relationships.append(ThreadText.format("card.connections", "Connections %d", Int(detail.tabCounts.links)))
        }
        var meta = [detail.path]
        let findings = Int(detail.tabCounts.findings)
        if findings >= 1 { meta.append(ReaderWording.current().findingsCount(findings)) }
        return KnowledgeCardModel(
            title: header.title,
            summary: reason,
            intentTitle: ReaderScreenText.intentTitle(header.intent.intent),
            family: DSIntentFamily(header.intent.family),
            symbol: ReaderScreenText.intentSymbol(header.intent.intent),
            intentHypothesisOnly: DSBasis(header.intent.basis) == .hypothesis,
            freshness: DSFreshnessBand(detail.clocks.freshness.band),
            validity: DSValidity(detail.clocks.validity.state),
            authority: DSAuthority(header.authority) ?? .current,
            authorityInferred: DSBasis(header.authority.basis) == .inferred,
            relationships: relationships,
            meta: meta.joined(separator: " \u{00B7} ")
        )
    }

    /// The footnote's words: the definition without its marker, one paragraph, bounded.
    static func footnote(block: RenderDocument.Block, label: String) -> HoverPeekContent {
        var text = String(block.text.characters)
        for separator in ["\u{2028}", "\u{2029}", "\n"] {
            text = text.replacingOccurrences(of: separator, with: " ")
        }
        text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if text.hasPrefix(label) {
            text = String(text.dropFirst(label.count)).trimmingCharacters(in: .whitespacesAndNewlines)
        }
        let limit = 600
        if text.count > limit {
            text = String(text.prefix(limit)).trimmingCharacters(in: .whitespacesAndNewlines) + "\u{2026}"
        }
        return text.isEmpty ? .notice(ThreadText.string("footnote.empty", "This footnote has no text.")) : .footnote(text)
    }
}
