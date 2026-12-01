import PlumbDesign
import SwiftUI

// MARK: - What a card publishes (the flight's sources)

/// The frames a card publishes so the flight knows where to start. All are anchors, so they resolve in the container's
/// one coordinate space however the overview is scrolled.
struct DrillSourceFrames: Equatable {
    var surface: Anchor<CGRect>?
    var icon: Anchor<CGRect>?
    var title: Anchor<CGRect>?
}

/// Everything the flight reads from the views: the cards (by key) and the page's title.
struct DrillAnchors: Equatable {
    var sources: [String: DrillSourceFrames] = [:]
    var pageTitle: Anchor<CGRect>?
}

struct DrillAnchorsKey: PreferenceKey {
    static var defaultValue: DrillAnchors { DrillAnchors() }

    static func reduce(value: inout DrillAnchors, nextValue: () -> DrillAnchors) {
        let next = nextValue()
        for (key, frames) in next.sources {
            var merged = value.sources[key] ?? DrillSourceFrames()
            merged.surface = frames.surface ?? merged.surface
            merged.icon = frames.icon ?? merged.icon
            merged.title = frames.title ?? merged.title
            value.sources[key] = merged
        }
        value.pageTitle = next.pageTitle ?? value.pageTitle
    }
}

extension View {
    /// Marks this view (the card's whole surface) as where the item with `key` flies from and back to. Lazy cards that are
    /// off screen don't exist, so they don't fly.
    func drillSource(_ key: String) -> some View {
        anchorPreference(key: DrillAnchorsKey.self, value: .bounds) {
            DrillAnchors(sources: [key: DrillSourceFrames(surface: $0)])
        }
    }

    /// Marks the card's icon: it flies to the row's icon slot.
    func drillSourceIcon(_ key: String) -> some View {
        anchorPreference(key: DrillAnchorsKey.self, value: .bounds) {
            DrillAnchors(sources: [key: DrillSourceFrames(icon: $0)])
        }
    }

    /// Marks the card's title: it flies to the row's title slot (or, for the opened card, to the page's title).
    func drillSourceTitle(_ key: String) -> some View {
        anchorPreference(key: DrillAnchorsKey.self, value: .bounds) {
            DrillAnchors(sources: [key: DrillSourceFrames(title: $0)])
        }
    }

    /// Marks the page's title, where the opened card's title lands. Pages that don't mark one get a title position
    /// near the top left of the page.
    func drillPageTitle() -> some View {
        anchorPreference(key: DrillAnchorsKey.self, value: .bounds) { DrillAnchors(pageTitle: $0) }
    }
}

// MARK: - Geometry (computed, never measured from the List)

/// How the flight looks: the stand-ins' fonts and surface, so a card's stand-in matches the card. A page whose cards use
/// other fonts passes its own.
struct DrillFlightStyle {
    var cardTitleFont: Font = Font.ds.cardTitleSerif
    var pageTitleFont: Font = Font.ds.pageTitle
    var rowTitleFont: Font = Font.ds.callout
    var surface: Color = Color.ds.bgRaised
    var cardRadius: CGFloat = DS.Radius.l
    var rowRadius: CGFloat = DS.Radius.s
    /// The page behind the detail (it is also what the opened card's surface lands as).
    var detailBackground: Color = Color.ds.bgRaised
}

/// The fixed numbers shared by the rows and the flight's targets, so the stand-ins land exactly where the rows are.
enum DrillMetrics {
    static let defaultColumnWidth: CGFloat = 240
    static let minColumnWidth: CGFloat = 200
    static let maxColumnWidth: CGFloat = 320
    /// The detail never gets narrower than this: the column gives way first.
    static let minDetailWidth: CGFloat = 480
    static let baseRowHeight: CGFloat = 32
    static let iconSize: CGFloat = 18
    static let rowInset: CGFloat = DS.Space.s
    static let iconGap: CGFloat = DS.Space.s
    /// Space above the first row and below the last.
    static let listInset: CGFloat = DS.Space.xs
    /// About how wide the health word is, kept free at the end of a row for the title's target.
    static let healthReserve: CGFloat = 72
    /// About how tall a state line above the rows is (loading, reading, failed, offline, filtered).
    static let stateLineHeight: CGFloat = 44
}

/// Where everything is going. The column's rows have a fixed height, so every row's frame is known before the first
/// frame of the flight, and nothing waits on `List` layout.
struct DrillFlightGeometry {
    var size: CGSize
    var columnWidth: CGFloat
    var columnShown: Bool
    var rowHeight: CGFloat
    var stateLineHeight: CGFloat
    var scrollOffset: CGFloat
    var rowCount: Int

    var dividerWidth: CGFloat { columnShown ? 1 : 0 }
    var columnLead: CGFloat { columnShown ? columnWidth + dividerWidth : 0 }
    var detailFrame: CGRect {
        CGRect(x: columnLead, y: 0, width: max(0, size.width - columnLead), height: size.height)
    }

    func rowFrame(_ index: Int) -> CGRect {
        CGRect(
            x: DrillMetrics.rowInset,
            y: stateLineHeight + DrillMetrics.listInset + CGFloat(index) * rowHeight - scrollOffset,
            width: max(0, columnWidth - 2 * DrillMetrics.rowInset), height: rowHeight
        )
    }

    func iconFrame(_ index: Int) -> CGRect {
        let row = rowFrame(index)
        return CGRect(x: row.minX, y: row.midY - DrillMetrics.iconSize / 2, width: DrillMetrics.iconSize, height: DrillMetrics.iconSize)
    }

    func titleFrame(_ index: Int) -> CGRect {
        let row = rowFrame(index)
        let lead = DrillMetrics.iconSize + DrillMetrics.iconGap
        return CGRect(x: row.minX + lead, y: row.minY, width: max(0, row.width - lead - DrillMetrics.healthReserve), height: row.height)
    }

    /// The scroll the column starts at, chosen so the open row sits in the middle (or as near as the ends allow).
    static func initialScroll(index: Int, rowCount: Int, rowHeight: CGFloat, stateLineHeight: CGFloat, height: CGFloat) -> CGFloat {
        let viewport = max(0, height - stateLineHeight)
        let content = CGFloat(rowCount) * rowHeight + 2 * DrillMetrics.listInset
        let centre = DrillMetrics.listInset + CGFloat(index) * rowHeight + rowHeight / 2
        return min(max(centre - viewport / 2, 0), max(0, content - viewport))
    }
}

// MARK: - The stand-ins

/// The resolved frames of one card, in the container's coordinate space.
struct DrillResolvedSource {
    var surface: CGRect
    var icon: CGRect?
    var title: CGRect?
}

/// One stand-in: a light drawing of a card (its surface, icon and title) that flies to its place. Its progress is
/// animatable data, so only its transforms and opacity are evaluated per frame. Text is never scaled: the card-size and
/// the target-size copies of a title cross-fade along the same path, so nothing blurs.
struct DrillStandIn: View, @preconcurrency Animatable {
    var progress: CGFloat
    let title: String
    let symbol: String
    let isOpened: Bool
    let source: DrillResolvedSource
    let surfaceTarget: CGRect
    let surfaceRadiusTarget: CGFloat
    let iconTarget: CGRect
    let titleTarget: CGRect
    /// The page's title frame, for the opened card.
    let pageTitleTarget: CGRect
    let style: DrillFlightStyle
    let timeline: DrillTimeline

    var animatableData: CGFloat {
        get { progress }
        set { progress = newValue }
    }

    private func lerp(_ a: CGRect, _ b: CGRect, _ t: CGFloat) -> CGRect {
        CGRect(
            x: a.minX + (b.minX - a.minX) * t, y: a.minY + (b.minY - a.minY) * t,
            width: a.width + (b.width - a.width) * t, height: a.height + (b.height - a.height) * t
        )
    }

    var body: some View {
        let t = progress
        let surface = lerp(source.surface, surfaceTarget, t)
        let clamped = min(max(t, 0), 1)
        let radius = style.cardRadius + (surfaceRadiusTarget - style.cardRadius) * clamped
        let hand = drillSmooth(t, in: timeline.standInHandOver)
        let titleMix = drillSmooth(t, in: timeline.titleCrossFade)
        let sourceIcon = source.icon ?? CGRect(x: source.surface.minX + DS.Space.m, y: source.surface.minY + DS.Space.m, width: DrillMetrics.iconSize, height: DrillMetrics.iconSize)
        let sourceTitle = source.title ?? CGRect(x: source.surface.minX + DS.Space.m, y: source.surface.minY + DS.Space.m, width: max(0, source.surface.width - 2 * DS.Space.m), height: 40)
        let titleLead = isOpened ? pageTitleTarget : titleTarget
        let titleNow = lerp(sourceTitle, titleLead, t)
        // The page-size copy (opened card) hands over to the real page title when the page content arrives.
        let pageCopyOpacity = titleMix * (1 - drillSmooth(t, in: timeline.detailFade))

        ZStack(alignment: .topLeading) {
            RoundedRectangle(cornerRadius: radius, style: .continuous)
                .fill(isOpened ? style.detailBackground : style.surface)
                .frame(width: max(0, surface.width), height: max(0, surface.height))
                .offset(x: surface.minX, y: surface.minY)
                .opacity(isOpened ? 1 : 1 - hand)

            Image(systemName: symbol)
                .resizable().scaledToFit()
                .foregroundStyle(Color.ds.labelSecondary)
                .frame(width: lerp(sourceIcon, iconTarget, t).width, height: lerp(sourceIcon, iconTarget, t).height)
                .offset(x: lerp(sourceIcon, iconTarget, t).minX, y: lerp(sourceIcon, iconTarget, t).minY)
                .opacity(1 - hand)

            // The card-size copy fades out along the path...
            Text(verbatim: title)
                .font(style.cardTitleFont).foregroundStyle(Color.ds.labelPrimary).lineLimit(2)
                .frame(width: max(0, titleNow.width), height: max(0, titleNow.height), alignment: .topLeading)
                .offset(x: titleNow.minX, y: titleNow.minY)
                .opacity((1 - titleMix) * (isOpened ? 1 : 1))
            // ...as the target-size copy fades in (the row's title, or the page's).
            Text(verbatim: title)
                .font(isOpened ? style.pageTitleFont : style.rowTitleFont).foregroundStyle(Color.ds.labelPrimary).lineLimit(isOpened ? 2 : 1)
                .frame(width: max(0, titleNow.width), height: max(0, titleNow.height), alignment: isOpened ? .topLeading : .leading)
                .offset(x: titleNow.minX, y: titleNow.minY)
                .opacity(isOpened ? pageCopyOpacity : titleMix * (1 - hand))
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

// MARK: - The layer

/// An overlay's worth of stand-ins, one per visible card, drawn below the page's content in one coordinate space. Real
/// views never animate their layout during the move: they sit at their final size under opacity 0, and only these
/// stand-ins move.
struct DrillFlightLayer<Row: DrillRowContent>: View {
    let anchors: DrillAnchors
    let proxy: GeometryProxy
    let rows: [Row]
    let openKey: String?
    let progress: CGFloat
    /// True only while a flight is running. The stand-ins stay mounted (so a change of progress animates them from
    /// where they are) but draw nothing the rest of the time.
    let active: Bool
    let geometry: DrillFlightGeometry
    let style: DrillFlightStyle
    let timeline: DrillTimeline

    private func resolve(_ frames: DrillSourceFrames) -> DrillResolvedSource? {
        guard let surface = frames.surface else { return nil }
        return DrillResolvedSource(surface: proxy[surface], icon: frames.icon.map { proxy[$0] }, title: frames.title.map { proxy[$0] })
    }

    private var pageTitleTarget: CGRect {
        if let anchor = anchors.pageTitle { return proxy[anchor] }
        let detail = geometry.detailFrame
        return CGRect(x: detail.minX + DS.Reader.gutter, y: detail.minY + DS.Space.xl, width: max(0, detail.width - 2 * DS.Reader.gutter), height: 40)
    }

    var body: some View {
        let title = pageTitleTarget
        ZStack(alignment: .topLeading) {
            ForEach(Array(rows.enumerated()), id: \.element.key) { index, row in
                let isOpened = row.key == openKey
                // With no column on screen the siblings have nowhere to go: they fade with the overview.
                if isOpened || geometry.columnShown, let frames = anchors.sources[row.key], let source = resolve(frames) {
                    DrillStandIn(
                        progress: progress, title: row.title, symbol: row.symbol, isOpened: isOpened, source: source,
                        surfaceTarget: isOpened ? geometry.detailFrame : geometry.rowFrame(index),
                        surfaceRadiusTarget: isOpened ? 0 : style.rowRadius,
                        iconTarget: geometry.iconFrame(index), titleTarget: geometry.titleFrame(index),
                        pageTitleTarget: title, style: style, timeline: timeline
                    )
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .clipped()
        .opacity(active ? 1 : 0)
        .transaction(value: active) { $0.animation = nil }
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }
}
