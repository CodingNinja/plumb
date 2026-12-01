import CoreGraphics

/// Where the map sits in its window: a zoom and a shift. Screen point = map point x zoom + shift. Plain values, so
/// zooming never touches the layout and a zoom step is one multiplication.
struct MapViewport: Equatable, Sendable {
    static let range: ClosedRange<CGFloat> = 0.02 ... 4
    static let step: CGFloat = 1.25

    var zoom: CGFloat = 1
    var shift: CGSize = .zero

    func toScreen(_ point: CGPoint) -> CGPoint {
        CGPoint(x: point.x * zoom + shift.width, y: point.y * zoom + shift.height)
    }

    func toMap(_ point: CGPoint) -> CGPoint {
        CGPoint(x: (point.x - shift.width) / zoom, y: (point.y - shift.height) / zoom)
    }

    /// The part of the map in view, with some room around it so a line leaving the window is still drawn.
    func visibleMapRect(in size: CGSize, margin: CGFloat = 0) -> CGRect {
        CGRect(x: -shift.width / zoom, y: -shift.height / zoom, width: size.width / zoom, height: size.height / zoom)
            .insetBy(dx: -margin / zoom, dy: -margin / zoom)
    }

    /// Zoom by `factor`, keeping the map point under `anchor` (a screen point) where it is.
    func zoomed(by factor: CGFloat, about anchor: CGPoint) -> MapViewport {
        let target = min(max(zoom * factor, Self.range.lowerBound), Self.range.upperBound)
        let real = target / zoom
        return MapViewport(
            zoom: target,
            shift: CGSize(width: anchor.x - (anchor.x - shift.width) * real, height: anchor.y - (anchor.y - shift.height) * real)
        )
    }

    /// Everything in view, centred, with a little room. Never zoomed in past 1.25 so a few systems stay a few systems.
    static func fitting(_ bounds: CGRect, in size: CGSize, padding: CGFloat = 48) -> MapViewport {
        guard bounds.width > 0, bounds.height > 0, size.width > 0, size.height > 0 else { return MapViewport() }
        let zoom = min(
            max(min((size.width - 2 * padding) / bounds.width, (size.height - 2 * padding) / bounds.height, 1.25), range.lowerBound),
            range.upperBound
        )
        return MapViewport(zoom: zoom, shift: CGSize(
            width: size.width / 2 - bounds.midX * zoom, height: size.height / 2 - bounds.midY * zoom
        ))
    }

    /// The smallest shift that brings `rect` (map units) fully into view, with `padding` of room.
    func revealing(_ rect: CGRect, in size: CGSize, padding: CGFloat = 40) -> MapViewport {
        var result = self
        let screen = CGRect(
            x: rect.minX * zoom + shift.width, y: rect.minY * zoom + shift.height, width: rect.width * zoom, height: rect.height * zoom
        )
        if screen.minX < padding { result.shift.width += padding - screen.minX }
        else if screen.maxX > size.width - padding { result.shift.width -= screen.maxX - (size.width - padding) }
        if screen.minY < padding { result.shift.height += padding - screen.minY }
        else if screen.maxY > size.height - padding { result.shift.height -= screen.maxY - (size.height - padding) }
        return result
    }
}
