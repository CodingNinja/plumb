import PlumbDesign
import SwiftUI

/// Where the move is. `overview` and `open` are at rest; `opening` and `closing` are the flight (and its reverse).
enum DrillPhase: Equatable, Sendable {
    case overview, opening, open, closing
    var isFlying: Bool { self == .opening || self == .closing }
}

/// The card to bring into view and focus when the overview comes back (the item that was open, or the one picked last).
/// A new `token` means a new request, even for the same card.
struct DrillReveal: Equatable, Sendable {
    let key: String
    let token: Int
}

/// What the page's overview (cards or Map) gets from the container.
struct DrillOverviewContext {
    /// True while an item is open (the overview is hidden, kept in the tree at its scroll position).
    let isDrilledIn: Bool
    let phase: DrillPhase
    /// The card to scroll into view, without animation, and give focus. The overview scrolls on a new token.
    let reveal: DrillReveal?
    /// Opens an item (Return, Space, double-click or VoiceOver's default action on a card).
    let enter: @MainActor (String) -> Void
}

/// What the page's detail gets from the container.
struct DrillDetailContext<Row: DrillRowContent> {
    /// The open item's key (`drill.item`).
    let key: String
    /// Its row, for a header that shows at once. Nil while the list has not arrived or the item is gone.
    let row: Row?
    /// The key to load the page's sections for. It follows `key` 150 ms after the last pick, and at once when going in,
    /// so holding the down arrow never loads a page per row.
    let loadKey: String
    /// A card opened from this page (the deeper drill), if any.
    let nested: DrillItemRef?
    let enterNested: @MainActor (DrillItemRef) -> Void
    /// Goes up one level (nested to item, item to overview).
    let leave: @MainActor () -> Void
}

/// The generic drill-in (design/ideas.drill-in-navigation.md): an overview of cards, and, when one opens, that card
/// becomes the detail page on the right while its siblings shrink into a narrow column on the left. Back is the same
/// move in reverse. The container is page-agnostic: the page gives it the rows (`DrillRowContent`), an overview and a
/// detail.
///
/// - **Where you are** comes from `\.drillPlace` (the window's history). Without one the container keeps its own path
///   (previews, renders, tests).
/// - **The sidebar** is the window's: wrap the route change in `DrillMotion.perform` so its slide shares the spring.
/// - **Cards** mark their frames with `.drillSource(key)`, `.drillSourceIcon(key)` and `.drillSourceTitle(key)`; the page
///   marks its title with `.drillPageTitle()`.
/// - **Reduce Motion:** no flights, one 150 ms cross-fade both ways, and switching rows swaps with no fade.
///
/// Every moving value is a function of one animated progress, so a reversal mid-flight continues from where things are.
struct DrillContainer<Row: DrillRowContent, Overview: View, Detail: View>: View {
    let collection: DrillCollection
    let rows: [Row]
    var state: DrillListState = .ready
    /// Whether the person wants the narrow column (View › Show Systems List). It still hides when the window is too
    /// narrow to keep the page at its minimum width. Ignored when the window supplies a `\.drillPlace`: the window owns the
    /// setting (`DrillPlace.showsColumn`).
    @Binding var showsColumn: Bool
    var style = DrillFlightStyle()
    /// The page's context menu for a row of the narrow column, and a hidden view behind each row for a popover to point
    /// at. Nil: none.
    var rowMenu: ((Row) -> AnyView)?
    var rowAnchor: ((Row) -> AnyView)?
    @ViewBuilder let overview: (DrillOverviewContext) -> Overview
    @ViewBuilder let detail: (DrillDetailContext<Row>) -> Detail

    @Environment(\.drillPlace) private var environmentPlace
    @Environment(\.motionPolicy) private var motionPolicy
    @SceneStorage private var columnWidth: Double
    @ScaledMetric(relativeTo: .body) private var rowHeight = DrillMetrics.baseRowHeight
    @ScaledMetric(relativeTo: .body) private var columnMinimum = DrillMetrics.minColumnWidth

    @State private var localPath: DrillPath?
    @State private var started = false
    @State private var progress: CGFloat = 0
    @State private var phase: DrillPhase = .overview
    @State private var shownKey: String?
    @State private var openedFrom: String?
    @State private var loadKey: String?
    @State private var lastTitle: String?
    @State private var reveal: DrillReveal?
    @State private var focusToken = 0
    @State private var flightGeneration = 0
    @State private var flightScroll: CGFloat = 0
    @State private var containerSize: CGSize = .zero
    @State private var instantNext = false
    @State private var scrollBox = DrillScrollBox()

    init(
        collection: DrillCollection, rows: [Row], state: DrillListState = .ready, showsColumn: Binding<Bool> = .constant(true),
        style: DrillFlightStyle = DrillFlightStyle(),
        rowMenu: ((Row) -> AnyView)? = nil, rowAnchor: ((Row) -> AnyView)? = nil,
        @ViewBuilder overview: @escaping (DrillOverviewContext) -> Overview,
        @ViewBuilder detail: @escaping (DrillDetailContext<Row>) -> Detail
    ) {
        self.collection = collection
        self.rows = rows
        self.state = state
        self._showsColumn = showsColumn
        self.style = style
        self.rowMenu = rowMenu
        self.rowAnchor = rowAnchor
        self.overview = overview
        self.detail = detail
        self._columnWidth = SceneStorage(wrappedValue: Double(DrillMetrics.defaultColumnWidth), "drill.columnWidth.\(collection.id)")
    }

    // MARK: Derived values

    private var place: DrillPlace { environmentPlace ?? .local($localPath) }
    private var reduceMotion: Bool { motionPolicy.reduces }
    private var timeline: DrillTimeline { .timeline(reduceMotion: reduceMotion) }

    /// Until `onAppear` has run, what the place says is what is shown (a relaunch reopens drilled in with no motion).
    private var shownNow: String? { started ? shownKey : place.item }
    private var progressNow: CGFloat { started ? progress : (place.item == nil ? 0 : 1) }
    private var phaseNow: DrillPhase { started ? phase : (place.item == nil ? .overview : .open) }

    private func rowFor(_ key: String) -> Row? { rows.first { $0.key == key } }

    private struct ColumnLayout {
        var shown: Bool
        var width: CGFloat
        var range: ClosedRange<CGFloat>
    }

    /// Width priority: the page keeps its minimum, then the column, then the sidebar (the window's). Too narrow for the
    /// column and the page: the column hides, and names are never dropped to make room.
    private func columnLayout(_ total: CGFloat) -> ColumnLayout {
        let low = columnMinimum
        let high = max(low, min(DrillMetrics.maxColumnWidth, total - DrillMetrics.minDetailWidth - 1))
        let fits = total >= DrillMetrics.minDetailWidth + low + 1
        return ColumnLayout(shown: (environmentPlace?.showsColumn.wrappedValue ?? showsColumn) && fits, width: min(max(CGFloat(columnWidth), low), high), range: low ... high)
    }

    private func geometry(size: CGSize, scroll: CGFloat) -> DrillFlightGeometry {
        let layout = columnLayout(size.width)
        return DrillFlightGeometry(
            size: size, columnWidth: layout.width, columnShown: layout.shown, rowHeight: rowHeight,
            stateLineHeight: isReady ? 0 : DrillMetrics.stateLineHeight, scrollOffset: scroll, rowCount: rows.count
        )
    }

    private var isReady: Bool {
        if case .ready = state { return true }
        return false
    }

    // MARK: Body

    var body: some View {
        GeometryReader { geo in
            let size = geo.size
            let layout = columnLayout(size.width)
            ZStack(alignment: .topLeading) {
                if let key = shownNow {
                    drilledContent(key: key, size: size, layout: layout)
                }
                overview(DrillOverviewContext(
                    isDrilledIn: shownNow != nil, phase: phaseNow, reveal: reveal, enter: { place.enter($0) }
                ))
                .frame(width: size.width, height: size.height)
                .drillFadeOut(progressNow, window: timeline.overviewFade)
                .allowsHitTesting(phaseNow == .overview)
                .accessibilityHidden(phaseNow != .overview)
                .disabled(phaseNow == .open)
            }
            .frame(width: size.width, height: size.height, alignment: .topLeading)
            .backgroundPreferenceValue(DrillAnchorsKey.self) { anchors in
                GeometryReader { proxy in
                    if !reduceMotion {
                        DrillFlightLayer(
                            anchors: anchors, proxy: proxy, rows: rows, openKey: shownNow, progress: progressNow,
                            active: phaseNow.isFlying, geometry: geometry(size: size, scroll: flightScroll),
                            style: style, timeline: timeline
                        )
                    }
                }
            }
            .background(Color.ds.bgWindow)
            .onChange(of: size, initial: true) { _, new in resize(to: new) }
        }
        .onAppear(perform: start)
        .onChange(of: place.item) { old, new in handle(old: old, new: new) }
        // The window's breadcrumb names the open item and offers its siblings: tell it what this page lists.
        .onChange(of: DrillSiblingsSignature(count: rows.count, first: rows.first?.key, last: rows.last?.key), initial: true) { describeToWindow() }
        .onChange(of: place.item) { describeToWindow() }
        .onChange(of: shouldLeaveForEmpty) { _, leaves in
            if leaves { leaveBecauseEmpty() }
        }
        .task(id: shownKey) { await debounceLoad() }
    }

    @ViewBuilder
    private func drilledContent(key: String, size: CGSize, layout: ColumnLayout) -> some View {
        let p = progressNow
        HStack(spacing: 0) {
            if layout.shown {
                DrillColumn(
                    collection: collection, rows: rows, selection: rowFor(key) == nil ? nil : key, state: state,
                    rowHeight: rowHeight, focusToken: focusToken, scrollBox: scrollBox,
                    pick: { if $0 != place.item { place.select($0) } }, rowMenu: rowMenu, rowAnchor: rowAnchor
                )
                .frame(width: layout.width)
                .drillFadeIn(p, window: timeline.columnFade)
                DrillColumnDivider(width: Binding(get: { CGFloat(columnWidth) }, set: { columnWidth = Double($0) }), range: layout.range)
                    .drillFadeIn(p, window: timeline.columnFade)
            }
            detailPane(key: key)
        }
        .frame(width: size.width, height: size.height, alignment: .leading)
        .allowsHitTesting(phaseNow == .open || phaseNow == .opening)
        .onExitCommand { place.leave() }
    }

    @ViewBuilder
    private func detailPane(key: String) -> some View {
        let row = rowFor(key)
        ZStack {
            if row == nil && isReady && !rows.isEmpty {
                goneView
            } else {
                detail(DrillDetailContext(
                    key: key, row: row, loadKey: loadKey ?? key, nested: place.nested,
                    enterNested: { place.enterNested($0) }, leave: { place.leave() }
                ))
                .id(key)
                .transition(.opacity)
            }
        }
        .animation(reduceMotion ? nil : DrillMotion.switchFade, value: key)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(style.detailBackground)
        .drillFadeIn(progressNow, window: timeline.detailFade)
    }

    /// The open item is not in the repository's latest reading: no row is selected, and the page says so with a way back.
    private var goneView: some View {
        StateView.empty(
            symbol: "questionmark.square.dashed",
            title: lastTitle.map { DrillText.goneTitle(name: $0) } ?? DrillText.goneFallback(collection),
            message: DrillText.goneMessage,
            action: StateAction(title: DrillText.goneBack(collection), help: DrillText.goneBackHelp(collection)) { place.leave() }
        )
    }

    // MARK: Moves

    private func start() {
        guard !started else { return }
        var transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) {
            started = true
            shownKey = place.item
            loadKey = place.item
            openedFrom = place.item
            progress = place.item == nil ? 0 : 1
            phase = place.item == nil ? .overview : .open
            lastTitle = place.item.flatMap { rowFor($0)?.title }
        }
        if shouldLeaveForEmpty { leaveBecauseEmpty() }
    }

    private struct DrillSiblingsSignature: Equatable {
        var count: Int
        var first: String?
        var last: String?
    }

    /// Hands the window the list (names and order) so its breadcrumb can show the open item. Only while an item is open:
    /// nothing to say on the overview.
    private func describeToWindow() {
        guard environmentPlace != nil, place.item != nil else { return }
        place.describe(DrillDescription(collection: collection, siblings: rows.map { DrillSibling(key: $0.key, title: $0.title) }))
    }

    private func handle(old: String?, new: String?) {
        guard started else { return }
        let instant = instantNext
        instantNext = false
        switch (old, new) {
        case let (nil, key?): open(key, instant: instant)
        case (_?, nil): close(instant: instant)
        case let (a?, b?) where a != b: switchItem(to: b)
        default: break
        }
    }

    private func open(_ key: String, instant: Bool) {
        let isRetarget = shownKey == key && phase == .closing
        shownKey = key
        loadKey = key
        if !isRetarget { openedFrom = key }
        lastTitle = rowFor(key)?.title ?? lastTitle
        reveal = nil
        announce(DrillText.announceOpen(title: rowFor(key)?.title ?? key, collection))
        if instant || containerSize == .zero { snap(to: 1) } else { fly(to: 1) }
    }

    private func close(instant: Bool) {
        guard let key = shownKey else { return }
        reveal = DrillReveal(key: key, token: (reveal?.token ?? 0) + 1)
        announce(DrillText.announceBack(collection))
        if instant || containerSize == .zero {
            snap(to: 0)
        } else if key != openedFrom {
            // Another item was picked in the column: the overview first scrolls (no animation) so that card is in view,
            // then the page flies back into it.
            phase = .closing
            Task { @MainActor in
                await Task.yield()
                guard place.item == nil, phase == .closing else { return }
                fly(to: 0)
            }
        } else {
            fly(to: 0)
        }
    }

    /// Another item picked in the column: nothing flies. The detail cross-fades (the page does it with its `id`), the
    /// header shows at once and the sections load after the debounce.
    private func switchItem(to key: String) {
        shownKey = key
        lastTitle = rowFor(key)?.title ?? lastTitle
    }

    /// Starts the flight (or the cross-fade under Reduce Motion) toward `target`: 1 is drilled in, 0 is the overview.
    private func fly(to target: CGFloat) {
        flightGeneration += 1
        let generation = flightGeneration
        phase = target == 1 ? .opening : .closing
        if target == 1 {
            let index = shownKey.flatMap { key in rows.firstIndex { $0.key == key } } ?? 0
            flightScroll = DrillFlightGeometry.initialScroll(
                index: index, rowCount: rows.count, rowHeight: rowHeight,
                stateLineHeight: isReady ? 0 : DrillMetrics.stateLineHeight, height: containerSize.height
            )
        } else {
            flightScroll = scrollBox.offset
        }
        let animation = reduceMotion ? DrillMotion.reduced : DrillMotion.spring
        withAnimation(animation, completionCriteria: .logicallyComplete) {
            progress = target
        } completion: {
            finish(generation)
        }
    }

    /// The window changed size. A flight in the air finishes at once at its end state, drawn for the new size: its
    /// stand-ins were aimed at the old size, and a drag-resize would otherwise chase a moving target.
    func resize(to new: CGSize) {
        let wasFlying = started && phase.isFlying && containerSize != .zero && containerSize != new
        containerSize = new
        if wasFlying { snap(to: phase == .opening ? 1 : 0) }
    }

    /// The flight has landed (and nothing replaced it): the stand-ins go, the real column and page are already in place.
    private func finish(_ generation: Int) {
        guard generation == flightGeneration else { return }
        var transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) {
            if progress == 1 {
                phase = .open
                focusToken += 1
            } else {
                phase = .overview
                shownKey = nil
            }
        }
    }

    /// Jumps to the end state with no motion (restoration, an emptied collection, a Reduce Motion instant case).
    private func snap(to target: CGFloat) {
        flightGeneration += 1
        var transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) {
            progress = target
            phase = target == 1 ? .open : .overview
            if target == 0 { shownKey = nil } else { focusToken += 1 }
        }
    }

    private func debounceLoad() async {
        guard let key = shownKey, loadKey != key else { return }
        do { try await Task.sleep(for: DrillMotion.loadDebounce) } catch { return }
        loadKey = key
    }

    // MARK: Emptied collection

    /// The collection really is empty (the list has fully arrived): the drill can't stay.
    private var shouldLeaveForEmpty: Bool { place.item != nil && rows.isEmpty && state.isSettled }

    private func leaveBecauseEmpty() {
        instantNext = true
        announce(DrillText.announceEmpty(collection))
        place.leave()
    }

    private func announce(_ text: LocalizedStringResource) {
        AccessibilityNotification.Announcement(String(localized: text)).post()
    }
}
