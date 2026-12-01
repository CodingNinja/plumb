import SwiftUI

/// What View › Stack Replaced Decisions acts on: the Decisions screen in the key window, whether it stacks, and whether
/// anything shown could stack.
struct DecisionsStackTarget {
    let stacked: Bool
    let canStack: Bool
    let set: @MainActor (Bool) -> Void
}

extension FocusedValues {
    @Entry var decisionsStackTarget: DecisionsStackTarget?
}

extension View {
    /// Makes the Decisions screen's stacking reachable from View › Stack Replaced Decisions while its window is in front.
    func decisionsStackTarget(stacked: Binding<Bool>, canStack: Bool) -> some View {
        focusedSceneValue(\.decisionsStackTarget, DecisionsStackTarget(stacked: stacked.wrappedValue, canStack: canStack) { stacked.wrappedValue = $0 })
    }
}

/// View › Stack Replaced Decisions: the same switch as the Decisions page's Stack / Unstack button, where Mail puts
/// Organize by Conversation. A tick when on. Dimmed on every other page (as Documents' and Systems' View items are), and on
/// Decisions when nothing shown replaced another decision that is shown.
struct DecisionsViewMenuItems: View {
    @FocusedValue(\.decisionsStackTarget) private var target

    var body: some View {
        Toggle(isOn: Binding(get: { target?.stacked ?? false }, set: { target?.set($0) })) {
            Text(verbatim: DecisionStackWords.menuTitle)
        }
        .disabled(target == nil || target?.canStack == false)
        .help(Text(verbatim: DecisionStackWords.menuHelp))
    }
}

/// What View › as Cards / as List acts on: the Decisions screen in the key window and how it shows its decisions.
struct DecisionsModeTarget {
    let shown: DecisionsViewMode
    let set: @MainActor (DecisionsViewMode) -> Void
}

extension FocusedValues {
    @Entry var decisionsModeTarget: DecisionsModeTarget?
}

extension View {
    /// Makes the Decisions screen's Cards / List choice reachable from View › as Cards, as List while its window is in front.
    func decisionsModeTarget(shown: DecisionsViewMode, set: @escaping @MainActor (DecisionsViewMode) -> Void) -> some View {
        focusedSceneValue(\.decisionsModeTarget, DecisionsModeTarget(shown: shown, set: set))
    }
}

/// View › as Cards, as List (⌥⌘1, ⌥⌘2) on the Decisions page, the same choice as the page's Cards / List switch, where
/// Finder puts View › as Icons / as List. A tick on the one showing. Dimmed on every other page.
struct DecisionsModeMenuItems: View {
    @FocusedValue(\.decisionsModeTarget) private var target

    var body: some View {
        ForEach(DecisionsViewMode.allCases) { mode in
            Toggle(isOn: Binding(get: { target?.shown == mode }, set: { _ in target?.set(mode) })) {
                Text(verbatim: KnowledgeText.w("knowledge.decisions.menu.as.\(mode.rawValue)", mode == .cards ? "as Cards" : "as List"))
            }
            .keyboardShortcut(mode == .cards ? "1" : "2", modifiers: [.command, .option])
            .disabled(target == nil)
            .help(Text(verbatim: KnowledgeText.w("knowledge.decisions.menu.as.help", "Show the decisions as cards across the window, or as a list with the decision beside it.")))
        }
    }
}
