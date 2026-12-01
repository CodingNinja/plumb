import PlumbClient
@testable import PlumbShell
import Testing

@Suite("TriageKeyGate")
struct TriageKeyGateTests {
    @Test("truth table: single keys act only with a focused card and no inertness condition", arguments: 0 ..< 16)
    func truthTable(_ row: Int) {
        let focus = row & 1 != 0
        let typeSelect = row & 2 != 0
        let quickNav = row & 4 != 0
        let text = row & 8 != 0
        let gate = TriageKeyGate(cardHasFocus: focus, listTypeSelectActive: typeSelect, voiceOverQuickNav: quickNav, textInputActive: text)
        let expected = row == 1
        #expect(gate.isEnabled == expected)
        #expect(TriageKeyGate.isEnabled(cardHasFocus: focus, listTypeSelectActive: typeSelect, voiceOverQuickNav: quickNav, textInputActive: text) == expected)
        #expect(gate.listKeysEnabled == (focus && !text), "arrows, ↩ and ⌘E ignore quick nav and type-select")
    }

    @Test("continues: a letter within the window of the previous one continues the prefix, even before it is active")
    func continues() {
        var tracker = TypeSelectTracker()
        #expect(!tracker.continues(at: 5))
        tracker.noteListLetter(at: 10)
        #expect(tracker.continues(at: 10.3))
        #expect(tracker.continues(at: 11))
        #expect(!tracker.continues(at: 11.1))
    }

    @Test("type-select: a second list letter within 1 s starts it; it ends 1 s after the last letter")
    func typeSelect() {
        var tracker = TypeSelectTracker()
        tracker.noteListLetter(at: 10)
        #expect(!tracker.isActive(at: 10), "one letter is not yet type-select")
        tracker.noteListLetter(at: 10.5)
        #expect(tracker.isActive(at: 10.6))
        #expect(tracker.isActive(at: 11.4))
        #expect(!tracker.isActive(at: 11.5))
        tracker.noteListLetter(at: 13)
        #expect(!tracker.isActive(at: 13.1), "2.5 s after the previous letter is a new start")
        tracker.noteTypeSelect(at: 20)
        #expect(tracker.isActive(at: 20.9))
        #expect(!tracker.isActive(at: 21))
    }

    @Test("every key maps to its command")
    func keyMap() {
        let table: [(TriageKeyPress, TriageCommand?)] = [
            (TriageKeyPress("c"), .judge(.confirm, .item)),
            (TriageKeyPress("C"), .judge(.confirm, .item)),
            (TriageKeyPress("v"), .judge(.verifiedCorrect, .item)),
            (TriageKeyPress("h"), .judge(.historical, .item)),
            (TriageKeyPress("e"), .judge(.intentional, .item)),
            (TriageKeyPress("e", modifiers: .option), .judge(.intentional, .document)),
            (TriageKeyPress("e", modifiers: [.shift, .option]), .judge(.intentional, .docsLikeThis)),
            (TriageKeyPress("e", modifiers: .command), .openInEditor),
            (TriageKeyPress("x"), .judge(.dismiss, .item)),
            (TriageKeyPress(.deleteBackward), .judge(.dismiss, .item)),
            (TriageKeyPress("s"), .judge(.suspected, .item)),
            (TriageKeyPress("p"), .copyFixPrompt),
            (TriageKeyPress("?", modifiers: .shift), .why),
            (TriageKeyPress("?"), .why),
            (TriageKeyPress(.space), .peek),
            (TriageKeyPress(.returnKey), .open),
            (TriageKeyPress(.downArrow), .next),
            (TriageKeyPress("j"), .next),
            (TriageKeyPress(.upArrow), .previous),
            (TriageKeyPress("k"), .previous),
            (TriageKeyPress(.downArrow, modifiers: .shift), .extendNext),
            (TriageKeyPress(.upArrow, modifiers: .shift), .extendPrevious),
            (TriageKeyPress("c", modifiers: .command), nil),
            (TriageKeyPress("c", modifiers: .shift), nil),
            (TriageKeyPress("a"), nil),
            (TriageKeyPress(.returnKey, modifiers: .command), nil),
        ]
        for (press, command) in table {
            #expect(press.command == command, "\(press)")
        }
    }

    @Test("single keys are the gated ones; arrows, ↩ and ⌘E are list keys")
    func singleKeys() {
        #expect(TriageKeyPress("c").isSingleKey)
        #expect(TriageKeyPress("e", modifiers: .option).isSingleKey)
        #expect(TriageKeyPress(.space).isSingleKey)
        #expect(TriageKeyPress(.deleteBackward).isSingleKey)
        #expect(!TriageKeyPress(.downArrow).isSingleKey)
        #expect(!TriageKeyPress(.returnKey).isSingleKey)
        #expect(!TriageKeyPress("e", modifiers: .command).isSingleKey)
        #expect(TriageKeyPress("q").isTypedLetter)
        #expect(!TriageKeyPress("q", modifiers: .command).isTypedLetter)
        #expect(!TriageKeyPress(.space).isTypedLetter)
    }
}
