import PlumbClient
import PlumbDesign
import SwiftUI

/// Where a paged list stands. The views draw this value; they never see the loader.
enum InspectorListPhase: Equatable, Sendable {
    case loading
    case loaded
    case failed(ReaderError)
}

struct InspectorListState<Item: Sendable>: Sendable {
    typealias Phase = InspectorListPhase

    var items: [Item] = []
    var phase: Phase = .loading
    var hasMore = false
    var isLoadingMore = false

    static var loading: Self { Self() }

    func mapItems<Other: Sendable>(_ transform: (Item) -> Other) -> InspectorListState<Other> {
        InspectorListState<Other>(items: items.map(transform), phase: phase, hasMore: hasMore, isLoadingMore: isLoadingMore)
    }

    static func loaded(_ items: [Item], hasMore: Bool = false) -> Self {
        Self(items: items, phase: .loaded, hasMore: hasMore)
    }
}

@MainActor
extension PagedLoader {
    var inspectorState: InspectorListState<Item> {
        let phase: InspectorListPhase = if let error {
            .failed(error)
        } else if hasLoaded {
            .loaded
        } else {
            .loading
        }
        return InspectorListState(items: items, phase: phase, hasMore: hasMore, isLoadingMore: isLoading && hasLoaded)
    }
}

/// A line of static text for a state: no spinners, no animation (APP_DESIGN 5.9).
struct InspectorCaption: View {
    let text: String

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        Text(verbatim: text)
            .font(Font.ds.caption)
            .foregroundStyle(Color.ds.labelTertiary)
            .frame(maxWidth: .infinity, alignment: .leading)
            .fixedSize(horizontal: false, vertical: true)
    }
}

/// A failed read: one sentence and the one thing to do.
struct InspectorFailure: View {
    let error: ReaderError
    /// Tries again; nil where there is nothing to repeat.
    let retry: (() -> Void)?

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: error.message)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .fixedSize(horizontal: false, vertical: true)
            if let retry {
                Button(InspectorText.string("action.retry", "Try Again"), action: retry)
                    .inspectorLinkStyle()
                    .font(Font.ds.callout)
            }
        }
        .accessibilityElement(children: .contain)
    }
}

/// "Show more" below a paged list; it also asks for the next page when it scrolls into view.
struct InspectorMoreFooter: View {
    let isLoading: Bool
    let loadMore: () -> Void

    var body: some View {
        Group {
            if isLoading {
                InspectorCaption(InspectorText.string("list.loadingMore", "Loading more…"))
            } else {
                Button(InspectorText.string("list.showMore", "Show more"), action: loadMore)
                    .inspectorLinkStyle()
                    .font(Font.ds.callout)
            }
        }
        .onAppear(perform: loadMore)
    }
}

/// A tab's empty state: a symbol, a title, one line, at most one button.
struct InspectorEmpty: View {
    let symbol: any DSSymbolName
    let title: String
    let message: String
    var action: EmptyStateAction?

    var body: some View {
        EmptyState(symbol: symbol, title: title, message: message, action: action)
            .frame(maxWidth: .infinity)
            .padding(.vertical, DS.Space.xl)
    }
}

/// The person or agent glyph with its word for VoiceOver.
struct InspectorActorGlyph: View {
    let actor: ActorInfo

    var body: some View {
        actor.glyph.image
            .font(Font.ds.callout)
            .foregroundStyle(Color.ds.labelSecondary)
            .accessibilityLabel(actor.glyphWord)
    }
}

extension View {
    /// The inspector's text-link button: the link style on the Mac; iOS has none, so a plain button in the accent
    /// colour (the iOS reader is M10).
    @ViewBuilder
    func inspectorLinkStyle() -> some View {
        #if os(macOS)
            buttonStyle(.link)
        #else
            buttonStyle(.plain).foregroundStyle(Color.ds.accent)
        #endif
    }
}
