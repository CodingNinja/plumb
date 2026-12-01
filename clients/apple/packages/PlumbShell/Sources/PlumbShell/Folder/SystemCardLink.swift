import PlumbClient
import PlumbDesign
import SwiftUI

/// The one system card (`SystemCard`, the same as the Systems gallery) as it appears on the folder page's Overview and the
/// file page: a click, Return or Space opens the system's folder page, the tooltip lists the folders it covers, and
/// VoiceOver offers the same action. Its words are worked out once, by the page's model (`SystemCardLink.cards`), so
/// drawing does no string work and the card says what it says everywhere.
struct SystemCardLink: View {
    let card: SystemCardContent
    /// Nil when the system has no folder to open (a planned system): the card is then not pressable.
    let open: (() -> Void)?

    var body: some View {
        if let open {
            SystemCard(card: card, isSelected: false)
                .onTapGesture(perform: open)
                .onKeyPress(.return) { open(); return .handled }
                .onKeyPress(.space) { open(); return .handled }
                .help(card.foldersHelp)
                .accessibilityAction(.default, open)
        } else {
            SystemCard(card: card, isSelected: false).help(card.foldersHelp)
        }
    }

    /// The card text for every system, by system key. Done when the systems load.
    static func cards(for systems: [SystemRow]) -> [String: SystemCardContent] {
        var cards: [String: SystemCardContent] = [:]
        for (index, row) in systems.enumerated() where cards[row.key] == nil {
            cards[row.key] = SystemCardContent(entry: ListEntry(id: index, row: row))
        }
        return cards
    }

    /// The grid every system card sits in: the Documents grid's widths and spacing, so cards line up across pages.
    static var columns: [GridItem] {
        [GridItem(.adaptive(minimum: 240, maximum: 340), spacing: DS.Space.l, alignment: .top)]
    }
}
