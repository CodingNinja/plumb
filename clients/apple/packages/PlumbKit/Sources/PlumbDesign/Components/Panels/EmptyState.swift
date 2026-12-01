import SwiftUI

/// The single button an empty state may offer.
public struct EmptyStateAction {
    public var title: String
    public var run: () -> Void

    public init(_ title: String, run: @escaping () -> Void) {
        self.title = title
        self.run = run
    }
}

/// A calm empty state (APP_DESIGN §5.7.13), built on the system `ContentUnavailableView` (DS-07) so it looks and
/// reads like the empty states in Mail, Notes and Finder: a large hierarchical symbol, a title, a short description
/// and at most one button. The copy is factual and kind; a missing AI is never styled as an error, so the same quiet
/// styling serves every case. The description wraps instead of clipping at any text size.
public struct EmptyState: View {
    /// The symbol size other screens use when they draw an empty state of their own (Today).
    public static let symbolSize: CGFloat = 48
    public static let maxBodyWidth: CGFloat = 360
    @available(*, deprecated, message: "The description is no longer clipped (DS-07); it wraps at any text size.")
    public static let maxBodyLines = 2

    private let symbol: any DSSymbolName
    let title: String
    let message: String
    private let action: EmptyStateAction?

    public init(symbol: any DSSymbolName, title: String, message: String, action: EmptyStateAction? = nil) {
        self.symbol = symbol
        self.title = title
        self.message = message
        self.action = action
    }

    /// The title face: New York, Semibold, from the title text style so it follows the text size.
    static var titleFont: Font { .system(.title2, design: .serif, weight: .semibold) }

    public var body: some View {
        ContentUnavailableView {
            Label {
                Text(verbatim: title)
                    .font(Self.titleFont)
            } icon: {
                symbol.image
                    .symbolRenderingMode(.hierarchical)
                    .foregroundStyle(.dsTertiary)
                    .accessibilityHidden(true)
            }
        } description: {
            Text(verbatim: message)
                .frame(maxWidth: Self.maxBodyWidth)
                .fixedSize(horizontal: false, vertical: true)
        } actions: {
            if let action {
                Button(action.title, action: action.run)
            }
        }
    }
}

public extension EmptyState {
    /// On-device AI is unavailable or off. Not an error: the document views work without it, so the copy says what is
    /// missing and what to do, and the styling is the same quiet one as every other empty state.
    static func aiUnavailable(action: EmptyStateAction? = nil) -> EmptyState {
        EmptyState(
            symbol: DS.Symbol.Provenance.aiHypothesis,
            title: PanelText.string("empty.ai.title", "AI analysis is off"),
            message: DSWording.current() == .plain
                ? PanelText.string("empty.ai.message.plain", "Plumb works fully without it. Turn on Apple Intelligence to add summaries and suspected things to check.")
                : PanelText.string("empty.ai.message", "Plumb works fully without it. Turn on Apple Intelligence to add summaries and suspected findings."),
            action: action
        )
    }
}
