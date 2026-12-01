import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import Testing

private func text(_ resource: LocalizedStringResource) -> String {
    var resource = resource
    resource.locale = Locale(identifier: "en_US")
    return String(localized: resource)
}

/// pp-01 and pp-15: one health vocabulary. Every page says "is this still true?" with these phrases and nothing else.
@Suite("Health words")
struct HealthWordsTests {
    @Test("the five shared phrases, in reading order, say what the design says")
    func titles() {
        #expect(HealthPhrase.shared.map { text($0.title) } == ["Up to date", "May be out of date", "Needs a look", "Not checked yet", "Checking…"])
        #expect(text(HealthPhrase.keptAsRecord.title) == "Kept as a record")
        #expect(!HealthPhrase.shared.contains(.keptAsRecord), "a record is not a health claim")
    }

    @Test("every phrase explains itself: a title, a help sentence, a tooltip with both, a symbol, and none repeats another")
    func explains() {
        for phrase in HealthPhrase.allCases {
            let title = text(phrase.title), help = text(phrase.help), tooltip = text(phrase.tooltip)
            #expect(!title.isEmpty && !help.isEmpty)
            #expect(tooltip.contains(title) && tooltip.contains(help))
            #expect(!phrase.symbol.isEmpty)
        }
        #expect(Set(HealthPhrase.allCases.map(\.symbol)).count == HealthPhrase.allCases.count, "shape alone tells them apart without colour")
        #expect(Set(HealthPhrase.allCases.map { text($0.title) }).count == HealthPhrase.allCases.count)
    }

    @Test("the words are PlumbDesign's: no page can say Drifting or Stale")
    func oneSource() {
        for phrase in HealthPhrase.allCases {
            #expect(HealthPhrase(phrase.words) == phrase)
            #expect(text(phrase.title) == phrase.words.title)
        }
        let banned = ["Drifting", "Stale", "Needs you", "Problems"]
        for phrase in HealthPhrase.allCases {
            for word in banned { #expect(!text(phrase.title).contains(word)) }
        }
    }

    @Test("a document's freshness band becomes a phrase; unknown is never rounded up to up to date")
    func freshness() {
        #expect(HealthWords.phrase(freshness: .fresh) == .upToDate)
        #expect(HealthWords.phrase(freshness: .drifting) == .mayBeOutOfDate)
        #expect(HealthWords.phrase(freshness: .stale) == .needsALook)
        #expect(HealthWords.phrase(freshness: .unknown) == .notCheckedYet)
        #expect(HealthWords.phrase(freshness: .exempt) == .keptAsRecord)
    }

    @Test("a seal only worsens the phrase: broken or doubted evidence needs a look, a drifted claim may be out of date")
    func combined() {
        for band in DSFreshnessBand.allCases {
            let base = HealthWords.phrase(freshness: band)
            for validity in [DSValidity.evidenceBroken, .suspectedInaccurate] {
                #expect(HealthWords.phrase(freshness: band, validity: validity) == (band == .exempt ? .keptAsRecord : .needsALook))
            }
            #expect(HealthWords.phrase(freshness: band, validity: .drifted) == (base == .upToDate ? .mayBeOutOfDate : base))
            #expect(HealthWords.phrase(freshness: band, validity: .unknown) == base, "'never verified' adds nothing")
            #expect(HealthWords.phrase(freshness: band, validity: .verifiedCurrent) == base)
            #expect(HealthWords.phrase(freshness: band, validity: nil) == base)
        }
    }

    @Test("a repository's health comes first, then what its index is doing; paused, lost access and missing keep their own words")
    func repository() {
        #expect(HealthWords.phrase(repoHealth: .needsYou, state: .ready) == .needsALook)
        #expect(HealthWords.phrase(repoHealth: .needsYou, state: .indexing) == .needsALook, "health outranks indexing")
        #expect(HealthWords.phrase(repoHealth: .drifting, state: .ready) == .mayBeOutOfDate)
        #expect(HealthWords.phrase(repoHealth: .calm, state: .ready) == .upToDate)
        #expect(HealthWords.phrase(repoHealth: .calm, state: .indexing) == .checking)
        #expect(HealthWords.phrase(repoHealth: .calm, state: .stale) == .mayBeOutOfDate)
        #expect(HealthWords.phrase(repoHealth: .paused, state: .ready) == nil)
        #expect(HealthWords.phrase(repoHealth: .lostAccess, state: .missing) == nil)
        #expect(HealthWords.phrase(repoHealth: .calm, state: .missing) == nil)
        #expect(HealthWords.phrase(repoHealth: .calm, state: .empty) == nil)
    }

    @Test("a Today source of truth: ok, drifting, competing or in conflict, and unknown is not checked yet")
    func sources() {
        #expect(HealthWords.phrase(source: .ok) == .upToDate)
        #expect(HealthWords.phrase(source: .drifting) == .mayBeOutOfDate)
        #expect(HealthWords.phrase(source: .competing) == .needsALook)
        #expect(HealthWords.phrase(source: .conflict) == .needsALook)
        #expect(HealthWords.phrase(source: .unknown) == .notCheckedYet)
    }

    @Test("counts read '1 needs a look' and '3 need a look', never 'problems' or 'needs you'")
    func counts() {
        #expect(text(HealthWords.count(1)) == "1 needs a look")
        #expect(text(HealthWords.count(3)) == "3 need a look")
        #expect(text(HealthWords.count(2169)).hasSuffix("need a look"))
        for n in [0, 1, 5] { #expect(!text(HealthWords.count(n)).contains("needs you")) }
    }

    @Test("a repository's label says its state and the count once: never 'need a look' twice")
    func repoLabel() {
        let up = HealthPhrase.upToDate
        let needs = HealthPhrase.needsALook
        func label(_ word: String, _ phrase: HealthPhrase?, _ n: Int) -> String {
            text(HealthWords.repoLabel(name: "telltale", word: LocalizedStringResource(stringLiteral: word), phrase: phrase, needs: n))
        }
        #expect(label("Up to date", up, 0) == "telltale, Up to date")
        let withCount = label("Needs a look", needs, 3)
        #expect(withCount.contains("3 need a look"))
        #expect(!withCount.contains("Needs a look"), "the count stands in for the state word")
        let drifting = label("May be out of date", .mayBeOutOfDate, 2)
        #expect(drifting.contains("May be out of date") && drifting.contains("2 need a look"))
    }

    @Test("beside a repository's name the count says why when items wait, else the state word")
    func repoWord() {
        let word = LocalizedStringResource(stringLiteral: "Needs a look")
        #expect(text(HealthWords.repoWord(word: word, phrase: .needsALook, needs: 3)) == "3 need a look")
        #expect(text(HealthWords.repoWord(word: word, phrase: .needsALook, needs: 0)) == "Needs a look")
        #expect(text(HealthWords.repoWord(word: word, phrase: .upToDate, needs: 3)) == "Needs a look", "a count only replaces the needs-a-look word")
    }

    @Test("a developer line adds the kind after the phrase, never instead of it")
    func withKind() {
        let line = text(HealthWords.title(.needsALook, kind: LocalizedStringResource(stringLiteral: "Conflict")))
        #expect(line.hasPrefix("Needs a look"))
        #expect(line.contains("Conflict"))
    }
}
