import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = FindingsFixtures

/// pp-04: one item view for Today and Findings. The three plain choices come from the actions an item allows, and the
/// Findings detail pane fills the same data from a finding.
@Suite("One item view")
struct ItemViewTests {
    @Test("the three choices are numbered 1 to 3 and keep their order")
    func order() {
        #expect(ItemChoice.allCases == [.updateDoc, .stillTrue, .notImportant])
        #expect(ItemChoice.allCases.map(\.shortcutDigit) == ["1", "2", "3"])
    }

    @Test("a choice is carried out by the first of its preferred actions the item allows")
    func mapping() {
        #expect(ItemChoice.updateDoc.action(in: [.confirm, .fixPrompt]) == .confirm)
        #expect(ItemChoice.updateDoc.action(in: [.fixPrompt]) == .fixPrompt, "no Confirm: Copy for an AI Agent stands in")
        #expect(ItemChoice.stillTrue.action(in: [.keep, .verifiedCorrect]) == .verifiedCorrect)
        #expect(ItemChoice.stillTrue.action(in: [.keep]) == .keep, "a new document's 'still true' is Keep")
        #expect(ItemChoice.notImportant.action(in: [.snooze, .dismiss]) == .dismiss)
        #expect(ItemChoice.notImportant.action(in: [.snooze]) == .snooze)
        #expect(ItemChoice.updateDoc.action(in: [.dismiss]) == nil)
    }

    @Test("a prompt-opening action (Mark intentional) is never one of the three choices")
    func noPrompts() {
        for choice in ItemChoice.allCases {
            #expect(!choice.preferred.contains(.intentional))
            #expect(choice.action(in: [.intentional]) == nil)
        }
    }

    @Test("decisions list only the choices there are, ↩ is the first, and each explains itself")
    func decisions() {
        let all = ItemChoice.decisions(available: [.confirm, .verifiedCorrect, .dismiss])
        #expect(all.map(\.decision) == [.updateDoc, .stillTrue, .notImportant])
        #expect(all.map(\.isMain) == [true, false, false])
        #expect(all.allSatisfy { $0.help != nil })
        let some = ItemChoice.decisions(available: [.dismiss])
        #expect(some.map(\.decision) == [.notImportant])
        #expect(some.first?.isMain == true, "the main choice is the first that exists, not always Update")
        #expect(ItemChoice.decisions(available: []).isEmpty)
    }

    @Test("the choices are named in plain words")
    func words() {
        func text(_ r: LocalizedStringResource) -> String { var r = r; r.locale = Locale(identifier: "en_US"); return String(localized: r) }
        #expect(ItemChoice.allCases.map { text($0.title) } == ["Update the doc", "This is still true", "Not important"])
    }

    @MainActor
    private func data(_ row: FindingRow, actions: [TodayAction] = [.confirm, .verifiedCorrect, .dismiss, .intentional, .fixPrompt], fixPrompt: String = "Fix it.") async -> ItemViewData {
        let backend = FindingsScriptBackend(rows: [row])
        let model = FindingsModel(mode: .all, scope: F.scope, environment: ShellEnvironment(backend: backend, clock: fixedClock(F.day)))
        return FindingItemData.make(detail: F.detail(for: row, fixPrompt: fixPrompt), available: actions, model: model)
    }

    @MainActor
    @Test("a finding fills the item view: claim, place, evidence, health words, the three choices and More")
    func findingData() async {
        let row = F.sample[0]
        let item = await data(row)
        #expect(item.id == row.findingID)
        #expect(item.title == row.title)
        #expect(item.decisions.map(\.decision) == [.updateDoc, .stillTrue, .notImportant])
        #expect(item.otherActions.isEmpty)
        #expect(item.moreActions.map(\.kind).contains(.intentional), "Mark intentional is under More, not one of the three")
        #expect(!item.moreActions.map(\.kind).contains(.confirm), "an action already behind a choice is not offered twice")
        #expect(item.health == .needsALook, "a confirmed finding needs a look")
        #expect(item.stateWord == nil, "the health words speak, so no second state word")
        #expect(item.canCopyForAgent)
        #expect(item.evidence.count == 2)
        #expect(item.why?.lines.isEmpty == false)
        #expect(item.why?.checkRuleID == row.ruleID)
        #expect(item.place.contains("ENGINE_ARCHITECTURE.md"))
    }

    @MainActor
    @Test("a judged finding shows its state in a word, because it is no longer a health claim")
    func judgedFinding() async {
        var row = F.sample[0]
        row.state = .dismissed
        let item = await data(row, actions: [.suspected])
        #expect(item.health == nil)
        #expect(item.stateWord?.isEmpty == false)
        #expect(item.decisions.isEmpty)
        #expect(item.otherActions.isEmpty == false, "with none of the three choices it still offers what it can")
        #expect(item.moreActions.isEmpty)
    }

    @MainActor
    @Test("Copy for an AI Agent needs both the action and a prompt from the daemon")
    func copyAvailability() async {
        let row = F.sample[0]
        #expect(await data(row, actions: [.confirm]).canCopyForAgent == false)
        #expect(await data(row, actions: [.confirm, .fixPrompt], fixPrompt: "").canCopyForAgent == false)
        #expect(await data(row, actions: [.confirm, .fixPrompt]).canCopyForAgent)
    }

    @MainActor
    @Test("the detail's 'Why?' lines say how Plumb knows, which check, from what, and who raised it")
    func whyLines() {
        let detail = F.detail(for: F.sample[0])
        let lines = FindingItemData.whyLines(detail)
        #expect(lines.count >= 4)
        #expect(lines.contains { $0.value.contains("7c1d2e0") })
        #expect(lines.contains { $0.value == "Plumb" })
        #expect(lines.contains { $0.value.contains("SETUP.md") })
    }
}
