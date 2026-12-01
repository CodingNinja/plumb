import PlumbDesign
import SwiftUI

/// A decision's card with the decisions it replaced stacked behind it: up to two sheets peek out below the card (more
/// would be noise), and a button under it says how many are behind and spreads them out as cards of their own. A card
/// with nothing behind it is the plain card. The sheets are drawn, never hit-tested: a click on the card opens the decision,
/// as on every other card.
struct DecisionStackCard: View {
    let card: DecisionCardContent
    let isSelected: Bool
    var flightKey: String?
    /// How many replaced decisions are behind this one.
    let behind: Int
    /// Whether this stack is spread out (its replaced decisions follow it as cards).
    let expanded: Bool
    let toggle: () -> Void

    private static let sheetStep: CGFloat = 5
    private var sheets: Int { expanded ? 0 : min(behind, 2) }
    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous) }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            DecisionCardView(card: behind > 0 ? card.stacked(behind: behind) : card, isSelected: isSelected, flightKey: flightKey)
                .background(alignment: .bottom) { sheetLayers }
                .padding(.bottom, CGFloat(sheets) * Self.sheetStep)
            if behind > 0 { stackButton }
        }
    }

    /// The edges of the cards behind, each a little narrower and lower, as a pile of paper.
    private var sheetLayers: some View {
        ZStack {
            ForEach((1...max(sheets, 1)).reversed(), id: \.self) { level in
                if level <= sheets {
                    shape.fill(Color.ds.bgRaised)
                        .overlay { shape.strokeBorder(Color.ds.separator, lineWidth: 1) }
                        .padding(.horizontal, CGFloat(level) * 8)
                        .offset(y: CGFloat(level) * Self.sheetStep)
                }
            }
        }
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    private var stackButton: some View {
        Button(action: toggle) {
            Label {
                Text(verbatim: expanded ? DecisionStackWords.hide(behind) : DecisionStackWords.show(behind))
            } icon: {
                Image(systemName: expanded ? "rectangle.compress.vertical" : "square.stack")
            }
            .font(Font.ds.caption)
        }
        .buttonStyle(.borderless)
        .foregroundStyle(Color.ds.labelSecondary)
        .padding(.leading, DS.Space.s)
        .help(Text(verbatim: DecisionStackWords.help))
        .accessibilityHint(Text(verbatim: DecisionStackWords.help))
    }
}

/// The words of stacking, in one place so the cards, the list, the narrow column, the header button and the View menu
/// say the same thing. Every word is a `Knowledge.xcstrings` entry; the counts use the catalog's plural rules.
enum DecisionStackWords {
    private static func w(_ key: String, _ english: String) -> String { KnowledgeText.w(key, english) }
    private static func counted(_ resource: LocalizedStringResource) -> String { String(localized: resource) }

    /// "Show 2 replaced decisions": the button that spreads one stack out.
    static func show(_ n: Int) -> String { counted(ShellText.knowledge("decision.stack.show \(n)")) }

    /// "Hide 2 replaced decisions": the same button once the stack is spread out.
    static func hide(_ n: Int) -> String { counted(ShellText.knowledge("decision.stack.hide \(n)")) }

    /// Beside a heading's count: "3 replaced decisions stacked".
    static func stacked(_ n: Int) -> String { counted(ShellText.knowledge("decision.stack.heading \(n)")) }

    /// Said for VoiceOver after the card or row: "2 replaced decisions are stacked behind it".
    static func spoken(_ n: Int) -> String { counted(ShellText.knowledge("decision.stack.spoken \(n)")) }

    /// Beside a row's health word in the narrow column: "2 replaced".
    static func row(_ n: Int) -> String { counted(ShellText.knowledge("decision.stack.row \(n)")) }

    static var help: String {
        w("decision.stack.help", "Decisions this one replaced are stacked behind it, because they no longer apply. Show them to see each one here. Unstack, at the top of the page, spreads out every stack.")
    }

    static var rowHelp: String {
        w("decision.stack.row.help", "Decisions this one replaced are stacked behind it in this list. Unstack, at the top of the page, shows every decision in the list.")
    }

    static var stackTitle: String { w("decision.stack.button.stack", "Stack") }
    static var unstackTitle: String { w("decision.stack.button.unstack", "Unstack") }
    static var menuTitle: String { w("decision.stack.menu", "Stack Replaced Decisions") }
    static var menuHelp: String {
        w("decision.stack.menu.help", "Stacks replaced decisions behind the decisions that replaced them, on the Decisions page. Available while Decisions is in front.")
    }

    static func buttonHelp(stacked: Bool, canStack: Bool) -> String {
        if !canStack {
            return w("decision.stack.button.none", "Nothing to stack: none of the decisions shown replaced another one that is shown.")
        }
        return stacked
            ? w("decision.stack.button.unstack.help", "Replaced decisions are stacked behind the decisions that replaced them. Click to show every decision on its own.")
            : w("decision.stack.button.stack.help", "Every decision is shown on its own. Click to stack replaced decisions behind the decisions that replaced them.")
    }
}

extension DecisionCardContent {
    /// The same card, with VoiceOver told what is stacked behind it.
    func stacked(behind: Int) -> DecisionCardContent {
        DecisionCardContent(
            title: title, symbol: symbol, summary: summary, status: status, statusTitle: statusTitle, statusHelp: statusHelp, facts: facts,
            source: source, basis: basis, health: health, spoken: spoken + ". " + DecisionStackWords.spoken(behind))
    }
}
