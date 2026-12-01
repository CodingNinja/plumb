import SwiftUI

/// How a row's health word reads: calm for fine, amber for something to look at, grey for not known yet. Colour never
/// carries the meaning alone: the word is always text and the glyph's shape differs by tone.
enum DrillTone: Hashable, Sendable {
    case good, watch, quiet

    var symbol: String {
        switch self {
        case .good: "checkmark.circle"
        case .watch: "exclamationmark.circle"
        case .quiet: "circle.dashed"
        }
    }

    var color: Color {
        switch self {
        case .good: Color.ds.signalOk
        case .watch: Color.ds.signalWatch
        case .quiet: Color.ds.labelTertiary
        }
    }
}

/// What the narrow column needs to draw one item, built once from the page's card content when the list changes (so
/// scrolling and switching do no work). A page's card content (`SystemCardContent`, a decision's, an idea's) conforms.
protocol DrillRowContent: Identifiable, Sendable {
    /// The key the route carries (`DrillPath.item`).
    var key: String { get }
    /// The item's SF Symbol (a chosen icon, or a fixed kind or status symbol). Shown beside the name, never alone.
    var symbol: String { get }
    /// The name, in the words the card uses.
    var title: String { get }
    /// The health word ("Up to date", "3 need a look"), or the page's status word ("Deferred").
    var healthText: String { get }
    /// The tooltip for the health word: what it means and what to do.
    var healthHelp: String { get }
    var tone: DrillTone { get }
    /// The glyph beside the health word. Defaults to the tone's.
    var healthSymbol: String { get }
}

extension DrillRowContent {
    var healthSymbol: String { tone.symbol }
}

/// The words that name a collection, so the column, the announcements and the states say "systems" and not "items".
/// The page supplies them already translated, in its register.
struct DrillCollection: Hashable, Sendable {
    /// Identifies the page for remembered values (the column's width).
    var id: String
    /// Capitalised plural: "Systems". Used in "Back to Systems".
    var title: String
    /// Lower case plural: "systems". Used mid-sentence.
    var plural: String
    /// Lower case singular: "system".
    var singular: String

    init(id: String, title: String, plural: String, singular: String) {
        self.id = id
        self.title = title
        self.plural = plural
        self.singular = singular
    }
}

/// What the narrow column's top line says (section 8). The rows are never replaced by a state, because the rows are
/// where you are.
enum DrillListState {
    /// Rows only.
    case ready
    /// Restored into a drill before the list arrived: "Loading systems…", no fake rows.
    case loading
    /// Plumb is still reading: rows, plus a line (and progress when known). New rows insert without moving the open one.
    case stillReading(progress: Double?)
    /// "Couldn't load systems." with Try Again.
    case failed(retry: @MainActor () -> Void)
    /// "Not connected to Plumb. Showing what was last loaded." with Reconnect Now. Rows stay.
    case offline(reconnect: @MainActor () -> Void)
    /// A lens or a search narrowed the list: "4 of 12 shown · Show All".
    case filtered(shown: Int, total: Int, showAll: @MainActor () -> Void)

    /// True when the list has fully arrived, so an empty list really means an empty collection.
    var isSettled: Bool {
        switch self {
        case .ready: true
        case .loading, .stillReading, .failed, .offline, .filtered: false
        }
    }
}
