import PlumbDesign
import SwiftUI

/// The one item view (design/product-pages.md section 3, pp-04): what Plumb noticed on the left, what it rests on on the
/// right (stacked when the space is narrow), and below, three plain choices: "Update the doc", "This is still true",
/// "Not important". Today's focused view and the Findings detail pane both draw it, so a thing that needs a look reads
/// the same everywhere. It holds no state of its own and no keys beyond ⌘1 to ⌘3 on the choices (and only when the
/// host asks for them: in Findings ⌘1 to ⌘3 belong to Go); the host decides what happens and what ↩ does.
struct ItemView: View {
    @Environment(\.wordRegister) private var register
    let data: ItemViewData
    var actions = ItemViewActions()
    /// ⌘1 to ⌘3 on the choices, with the keycaps drawn. Today has them; Findings leaves ⌘1 to ⌘3 to the Go menu.
    var showsShortcuts = true

    private static let sideBySideWidth: CGFloat = 640

    var body: some View {
        VStack(spacing: 0) {
            GeometryReader { proxy in
                if proxy.size.width >= Self.sideBySideWidth {
                    HStack(alignment: .top, spacing: 0) {
                        ScrollView { claim.padding(DS.Space.l) }.frame(maxWidth: .infinity)
                        Divider()
                        ScrollView { evidence.padding(DS.Space.l) }.frame(maxWidth: .infinity)
                    }
                } else {
                    ScrollView {
                        VStack(alignment: .leading, spacing: DS.Space.l) {
                            claim
                            evidence
                        }
                        .padding(DS.Space.l)
                    }
                }
            }
            Divider()
            choices
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    // MARK: Claim

    private var claim: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(ShellText.briefing("briefing.focus.claim")).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            if let severity = data.severity {
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    FindingDot(severity)
                    Text(verbatim: severity.word).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                }
            }
            if let stack = data.stackLine, data.title.isEmpty {
                Text(stack).font(Font.ds.title2).foregroundStyle(Color.ds.labelPrimary)
            } else {
                Text(verbatim: data.title).font(Font.ds.title2).foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                if let stack = data.stackLine {
                    Text(stack).font(Font.ds.body).foregroundStyle(Color.ds.accent)
                }
            }
            if let summary = data.summary, !summary.isEmpty {
                Text(verbatim: summary).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            healthLine
            place
            if let developer = data.developerLine, !developer.isEmpty {
                Text(verbatim: developer).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelTertiary)
                    .help(Text(ShellText.briefing("briefing.focus.developer.help")))
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .textSelection(.enabled)
        .accessibilityElement(children: .combine)
    }

    /// "Needs a look" in the shared health words, or where the item stands when that is not a health claim.
    @ViewBuilder private var healthLine: some View {
        if let health = data.health {
            HealthLabel(health).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
        } else if let word = data.stateWord, !word.isEmpty {
            Text(verbatim: word).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
        }
    }

    @ViewBuilder private var place: some View {
        if data.places.isEmpty {
            HStack(spacing: DS.Space.xsPlus) {
                Text(verbatim: data.place).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                if let authority = data.authority { DSAuthorityBadge(authority, compact: true) }
            }
        } else {
            VStack(alignment: .leading, spacing: 2) {
                ForEach(data.places, id: \.self) { path in
                    Text(verbatim: path).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                        .lineLimit(1).truncationMode(.middle)
                }
                if let more = data.morePlaces {
                    Text(more).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                }
            }
        }
    }

    // MARK: Evidence

    private var evidence: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(ShellText.briefing("briefing.focus.evidence")).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            if data.evidence.isEmpty, data.peeks.isEmpty {
                Text(ShellText.briefing("briefing.focus.no_evidence")).font(Font.ds.callout).foregroundStyle(Color.ds.labelTertiary)
            }
            ForEach(Array(data.evidence.enumerated()), id: \.offset) { _, line in
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    DSBasisMark(line.basis)
                    Text(verbatim: line.text).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .accessibilityElement(children: .combine)
            }
            ForEach(Array(data.peeks.enumerated()), id: \.offset) { _, peek in
                TodayPeekWell(peek: peek, tint: Color.ds.accent)
            }
            if let suggestion = data.suggestion { suggestionLine(suggestion) }
            if let hypothesis = data.hypothesis { TodayHypothesisLine(hypothesis: hypothesis) }
            if let why = data.why { whySection(why) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .textSelection(.enabled)
    }

    private func suggestionLine(_ suggestion: ItemSuggestionData) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(ShellText.briefing("item.suggestion")).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                DSBasisMark(suggestion.basis)
                Text(verbatim: suggestion.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .dsWhy { TodayWhyContent(basis: suggestion.basis, text: suggestion.text) }
        }
        .padding(.top, DS.Space.xs)
    }

    /// "Why?": how Plumb came to say this, in plain words.
    private func whySection(_ why: ItemWhyData) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Button(action: actions.toggleWhy) {
                Label { Text(ShellText.briefing("item.why")) } icon: { Image(systemName: why.isExpanded ? "chevron.down" : "chevron.right") }
            }
            .buttonStyle(.link)
            .help(Text(ShellText.briefing("item.why.help")))
            .accessibilityValue(Text(ShellText.briefing(why.isExpanded ? "item.why.expanded" : "item.why.collapsed")))
            if why.isExpanded {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    ForEach(Array(why.lines.enumerated()), id: \.offset) { _, line in
                        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                            Text(line.label).foregroundStyle(Color.ds.labelTertiary)
                            Text(verbatim: line.value).foregroundStyle(Color.ds.labelPrimary)
                        }
                        .font(Font.ds.callout)
                        .accessibilityElement(children: .combine)
                    }
                }
                .padding(DS.Space.s)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
                if why.checkRuleID != nil {
                    Button(action: actions.showCheck) {
                        Label { Text(ShellText.checks("checks.show")) } icon: { Image(systemName: "checklist") }
                    }
                    .buttonStyle(.link)
                    .help(Text(ShellText.checks("checks.show.help")))
                }
            }
        }
        .padding(.top, DS.Space.xs)
    }

    // MARK: Choices

    private var choices: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            TodayFlow {
                ForEach(data.decisions) { decision in
                    choiceButton(decision)
                }
                ForEach(data.otherActions) { action in
                    Button { actions.perform(action.kind) } label: { Text(action.title) }
                        .buttonStyle(.bordered)
                        .help(action.help.map { Text($0) } ?? Text(action.title))
                }
                if !data.moreActions.isEmpty { moreMenu }
                if data.canCopyForAgent { copyButton }
                if data.canShowDocument { showButton }
            }
            if let applies = data.appliesLine {
                Text(applies).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .padding(DS.Space.l)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func choiceButton(_ decision: ItemDecisionData) -> some View {
        Button { actions.decide(decision.decision) } label: {
            HStack(spacing: DS.Space.s) {
                Text(decision.title)
                if showsShortcuts {
                    Text(verbatim: (decision.isMain ? "↩  " : "") + "⌘\(decision.decision.shortcutDigit)").font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                        .accessibilityHidden(true)
                }
            }
        }
        .buttonStyle(.bordered)
        .modifier(ChoiceShortcut(digit: decision.decision.shortcutDigit, isOn: showsShortcuts))
        .help(decision.help.map { Text($0) } ?? Text(decision.title))
        .accessibilityHint(decision.help.map { Text($0) } ?? Text(""))
    }

    private var moreMenu: some View {
        Menu {
            ForEach(data.moreActions) { action in
                Button { actions.perform(action.kind) } label: { Text(action.title) }
                    .help(action.help.map { Text($0) } ?? Text(action.title))
            }
        } label: {
            Text(ShellText.briefing("item.more"))
        }
        .menuStyle(.button)
        .fixedSize()
        .help(Text(ShellText.briefing("item.more.help")))
    }

    private var copyButton: some View {
        Button(action: actions.copyForAgent) {
            Label { Text(verbatim: ItemAgentCopy.title(register: register)) } icon: { Image(systemName: "doc.on.clipboard") }
        }
        .buttonStyle(.bordered)
        .help(Text(ItemAgentCopy.help(register: register)))
    }

    private var showButton: some View {
        Button(action: actions.showDocument) {
            Label { Text(ShellText.briefing("item.show")) } icon: { Image(systemName: "doc.text") }
        }
        .buttonStyle(.bordered)
        .help(Text(ShellText.briefing("item.show.help")))
    }
}

/// ⌘1 to ⌘3 on a choice, when the host wants them.
private struct ChoiceShortcut: ViewModifier {
    let digit: Character
    let isOn: Bool

    func body(content: Content) -> some View {
        if isOn { content.keyboardShortcut(KeyEquivalent(digit), modifiers: .command) } else { content }
    }
}
