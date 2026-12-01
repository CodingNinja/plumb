import PlumbDesign
import SwiftUI

/// One item on its own stage (the shared `ItemView`: the claim on the left, the evidence on the right, three plain
/// choices below) with Today's bar above it. ↩ the main choice, ⌘1 to ⌘3 the three decisions, J and K the next and
/// previous card (↓ and ↑ too), Esc back to Today.
struct BriefingFocusView: View {
    let focus: BriefingFocusData
    let actions: TodayScreenActions

    @FocusState private var hasFocus: Bool

    var body: some View {
        VStack(spacing: 0) {
            bar
            Divider()
            // Only the card's own content is rebuilt when the next card takes the stage. The stage itself (and the
            // keyboard focus it holds) stays: rebuilding it with the card dropped the focus, so after ⌘2, ↩, J or K the
            // next Esc or ↓ went nowhere (uit-03, TodayTests).
            VStack(spacing: 0) {
                if let change = actions.changeOf(focus.entryID) {
                    // What changed and why, written on this Mac (m89-15); nothing at all with AI off.
                    AIChangeExplanationSlot(
                        repoID: change.repoID, docUID: change.docUID, commit: change.commit,
                        insets: EdgeInsets(top: DS.Space.s, leading: DS.Space.l, bottom: DS.Space.s, trailing: DS.Space.l)
                    )
                }
                ItemView(
                    data: focus.item,
                    actions: ItemViewActions(
                        decide: { actions.decide(focus.entryID, $0) },
                        perform: { actions.perform(focus.entryID, $0) },
                        copyForAgent: { actions.perform(focus.entryID, .fixPrompt) }
                    )
                )
            }
            .id(focus.entryID)
        }
        .focusable()
        .focused($hasFocus)
        .focusEffectDisabled()
        .onAppear { hasFocus = true }
        .onChange(of: focus.entryID) { hasFocus = true }
        .onKeyPress(phases: .down) { press in
            // An arrow key arrives with the numeric-pad and function flags set; they are not modifiers a person pressed
            // (uit-03: ↓ and ↑ did nothing on the stage while J and K worked).
            guard press.modifiers.subtracting([.numericPad, .function, .capsLock]).isEmpty else { return .ignored }
            if press.key == .return, let main = focus.item.decisions.first(where: \.isMain) {
                actions.decide(focus.entryID, main.decision)
                return .handled
            }
            if press.key == .downArrow { return step(1) }
            if press.key == .upArrow { return step(-1) }
            switch press.characters.lowercased() {
            case "j": return step(1)
            case "k": return step(-1)
            default: return .ignored
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(ShellText.briefing("briefing.focus.a11y")))
        .accessibilityIdentifier("today.briefing.focus")
    }

    /// ↓ or J the next card, ↑ or K the previous one; at either end the key does nothing.
    private func step(_ delta: Int) -> KeyPress.Result {
        guard delta > 0 ? focus.canStepForward : focus.canStepBack else { return .ignored }
        actions.step(delta)
        return .handled
    }

    // MARK: Bar

    private var bar: some View {
        HStack(spacing: DS.Space.s) {
            Button(action: actions.closeEntry) {
                Label { Text(ShellText.briefing("briefing.focus.back")) } icon: { Image(systemName: "chevron.left") }
            }
            .buttonStyle(.borderless)
            // Esc is this button's key, as Esc is Cancel's in a sheet: it works wherever the keyboard focus went after a
            // decision (uit-03: `.onExitCommand` on the stage missed Esc after ⌘2 or ↩ had decided a card).
            .keyboardShortcut(.cancelAction)
            .help(Text(ShellText.briefing("briefing.focus.back.help")))
            Spacer(minLength: DS.Space.m)
            Text(focus.position).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).monospacedDigit()
            Button { actions.step(-1) } label: { Image(systemName: "chevron.up") }
                .buttonStyle(.borderless)
                .disabled(!focus.canStepBack)
                .help(Text(ShellText.briefing("briefing.focus.previous.help")))
                .accessibilityLabel(Text(ShellText.briefing("briefing.focus.previous")))
            Button { actions.step(1) } label: { Image(systemName: "chevron.down") }
                .buttonStyle(.borderless)
                .disabled(!focus.canStepForward)
                .help(Text(ShellText.briefing("briefing.focus.next.help")))
                .accessibilityLabel(Text(ShellText.briefing("briefing.focus.next")))
        }
        .padding(.horizontal, DS.Space.l)
        .padding(.vertical, DS.Space.s)
    }
}
