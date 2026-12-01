import AppKit
import Foundation
import PlumbDesign
@testable import PlumbShell
import SwiftUI
import Testing

@Suite("Today components: logic")
@MainActor
struct TodayComponentTests {
    @Test("ages come from the injected clock: compact with units, spoken with typed counts")
    func ages() {
        let now = ShellSnapshot.now
        func age(_ seconds: TimeInterval) -> TodayAge {
            TodayAge(from: now.addingTimeInterval(-seconds), to: now)
        }
        #expect(age(5) == .now)
        #expect(age(-100) == .now, "an item from the future reads as now")
        #expect(age(5 * 60) == .ago(5, .minute))
        #expect(age(3 * 3600) == .ago(3, .hour))
        #expect(age(2 * 86400) == .ago(2, .day))
        #expect(age(15 * 86400) == .ago(2, .week))
        #expect(age(60 * 86400) == .ago(2, .month))
        #expect(age(800 * 86400) == .ago(2, .year))
        #expect(age(3 * 3600).compact == "3h")
        #expect(age(15 * 86400).compact == "2w")
        #expect(age(20).compact == "now")
        #expect(age(3600).spoken == "1 hour ago")
        #expect(age(3 * 3600).spoken == "3 hours ago")
        #expect(age(20).spoken == "just now")
    }

    @Test("every kind has a word, a family, a symbol and a catalog entry (no key leaks through)")
    func kindsAreComplete() {
        for kind in TodayItemKindPresentation.allCases {
            #expect(!kind.word.isEmpty)
            #expect(!kind.word.hasPrefix("todaycomp."), "\(kind) has no catalog entry in the compiled bundle")
            #expect(!kind.symbol.name.isEmpty)
        }
        #expect(TodayItemKindPresentation.finding.word == "Finding")
        #expect(TodayItemKindPresentation.dejaVu.word == "D\u{00E9}j\u{00E0} vu")
    }

    @Test("every intent and lifecycle has words from the catalog")
    func wordsAreComplete() {
        for symbol in DS.Symbol.Intent.allCases {
            #expect(!symbol.title.isEmpty && !symbol.title.hasPrefix("todaycomp."), "\(symbol)")
        }
        for lifecycle in DSLifecycle.allCases {
            #expect(!lifecycle.word.isEmpty && !lifecycle.word.hasPrefix("todaycomp."), "\(lifecycle)")
        }
        #expect(DS.Symbol.Intent.plan.title == "Plan")
        #expect(DS.Symbol.Intent.plan.family == .plan && DS.Symbol.Intent.agentInstructions.family == .agent)
    }

    @Test("at most three quick actions are visible, never done or snooze; those become swipes")
    func quickActionCap() {
        let row = TodayComponentFixtures.row("i_1", kind: .finding, title: "Anchor missing")
        let all = TodayComponentFixtures.actions([.confirm, .verifiedCorrect, .done, .intentional, .dismiss, .snooze, .fixPrompt])
        let texts = TodayRowTexts(row: row, actor: nil, suggestion: nil, actions: all)
        #expect(texts.quick.map(\.action.kind) == [.confirm, .verifiedCorrect, .intentional])
        let none = TodayRowTexts(row: row, actor: nil, suggestion: nil, actions: TodayComponentFixtures.actions([.done, .snooze]))
        #expect(none.quick.isEmpty)
    }

    @Test("the row's VoiceOver sentence has kind, title, repository, unread, severity, age, actor and both lines")
    func spokenRow() {
        let row = TodayComponentFixtures.row(
            "i_1", kind: .finding, title: "Broken anchor", severity: .high,
            evidence: EvidenceLineData(basis: .observed, text: "anchor #rates is missing")
        )
        let sentence = TodayItemSpeech.sentence(
            row: row, actor: "Claude Code",
            suggestion: EvidenceLineData(basis: .hypothesis, text: "use #sampling-rate"), now: ShellSnapshot.now
        )
        #expect(sentence ==
            "Thing to check, Broken anchor, in orbit-api, unread, fix soon priority, 3 hours ago, by Claude Code, suggestion: use #sampling-rate, signal: anchor #rates is missing")
        var read = row
        read.isUnread = false
        read.isResolving = true
        let quiet = TodayItemSpeech.sentence(row: read, actor: nil, suggestion: nil, now: ShellSnapshot.now)
        #expect(!quiet.contains("unread") && quiet.hasSuffix("resolving"))
    }
}
