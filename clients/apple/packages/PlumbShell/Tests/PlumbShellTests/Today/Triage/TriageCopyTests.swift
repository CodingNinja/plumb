import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// The labels and tooltips of the triage actions follow design/copy/finding-cards.md: plain verbs, a tooltip for every
/// judgment, and no jargon from the old wording.
@Suite("Triage copy")
struct TriageCopyTests {
    private static let judged: [TodayAction] = [.confirm, .verifiedCorrect, .historical, .intentional, .dismiss, .suspected, .fixPrompt]

    private func text(_ resource: LocalizedStringResource?) -> String? {
        resource.map { String(localized: $0) }
    }

    @Test("the card's actions read as plain verbs, in the words of the copy standard")
    func labels() {
        #expect(text(TriageActionText.title(.confirm)) == "Confirm problem")
        #expect(text(TriageActionText.title(.verifiedCorrect)) == "Mark verified")
        #expect(text(TriageActionText.title(.historical)) == "Mark as history")
        #expect(text(TriageActionText.title(.intentional)) == "Mark intentional")
        #expect(text(TriageActionText.title(.intentional, extent: .document)) == "Mark intentional in this document")
        #expect(text(TriageActionText.title(.intentional, extent: .docsLikeThis)) == "Mark intentional in similar documents")
        #expect(text(TriageActionText.title(.suspected)) == "Back to possible")
        #expect(text(TriageActionText.title(.fixPrompt)) == "Copy for an AI Assistant")
    }

    @Test("every judgment has a tooltip that is a sentence and differs from its label", arguments: judged)
    func tooltips(_ action: TodayAction) throws {
        let label = try #require(text(TriageActionText.title(action)))
        let help = try #require(text(TriageActionText.help(action)))
        #expect(help != label)
        #expect(help.hasSuffix("."), "a tooltip is a sentence")
        #expect(help.count > label.count)
    }

    @Test("the tooltips that change what AI assistants see say so")
    func agents() throws {
        for action in [TodayAction.confirm, .historical, .dismiss, .intentional] {
            let help = try #require(text(TriageActionText.help(action)))
            #expect(help.contains("AI assistant"), "\(action) tells the reader what AI assistants are told")
        }
        #expect(try #require(text(TriageActionText.help(.fixPrompt))).contains("AI assistant"))
    }

    @Test("the old jargon is gone from the labels")
    func noJargon() {
        let all = Self.judged.compactMap { text(TriageActionText.title($0)) } + [text(TriageActionText.title(.markDocHistorical))].compactMap { $0 }
        for label in all {
            #expect(!label.contains("fix prompt"), Comment(rawValue: label))
            #expect(!label.contains("Verified correct"), Comment(rawValue: label))
            #expect(!label.contains("Suspected"), Comment(rawValue: label))
        }
    }
}
