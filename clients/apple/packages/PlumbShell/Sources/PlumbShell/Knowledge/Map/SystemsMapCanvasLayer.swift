import PlumbDesign
import SwiftUI

/// The picture itself: every line and every system, drawn in one `Canvas`. It takes the zoom and shift as animatable
/// numbers, so a zoom step is animated by SwiftUI without touching the layout, and it draws only what is in view.
/// The body does no work: `Canvas` runs the drawing, and everything it needs (words, curves, places) was worked out
/// once in `MapLayoutEngine`.
struct MapCanvasLayer: View, @preconcurrency Animatable {
    let layout: MapLayout
    var zoom: CGFloat
    var shiftX: CGFloat
    var shiftY: CGFloat
    /// What is lit: a system and its connections, or one connection and its two ends. Everything else steps back.
    let focus: MapSelection?
    /// The picked system or connection (it gets the ring); `focus` can also be what the pointer is over.
    let selection: MapSelection?
    /// The keyboard is on the map: the picked system also gets an outer halo, so a keyboard user can see where they are.
    let hasKeyboardFocus: Bool
    let aloneHeading: String

    @Environment(\.colorSchemeContrast) private var contrast
    @Environment(\.accessibilityDifferentiateWithoutColor) private var differentiate

    var animatableData: AnimatablePair<CGFloat, AnimatablePair<CGFloat, CGFloat>> {
        get { AnimatablePair(zoom, AnimatablePair(shiftX, shiftY)) }
        set {
            zoom = newValue.first
            shiftX = newValue.second.first
            shiftY = newValue.second.second
        }
    }

    /// Drawing more than this many titles in one frame would cost more than a frame at 120 Hz, so past it the systems
    /// are drawn as shapes only until the person zooms in.
    private static let labelBudget = 140

    var body: some View {
        Canvas(opaque: false, rendersAsynchronously: false) { context, size in
            draw(&context, size: size)
        }
    }

    // MARK: Drawing

    private func draw(_ context: inout GraphicsContext, size: CGSize) {
        let viewport = MapViewport(zoom: zoom, shift: CGSize(width: shiftX, height: shiftY))
        let visible = viewport.visibleMapRect(in: size, margin: 60)
        let lit = litSets()

        let base: Color = contrast == .increased ? Color.ds.labelPrimary : Color.ds.labelSecondary
        let lineScale = min(max(zoom.squareRoot(), 0.7), 1.5)

        // Lines: quiet ones first, lit ones on top.
        for pass in 0 ..< 2 {
            for edge in layout.edges {
                let isLit = lit.edges.contains(edge.id)
                guard isLit == (pass == 1), edge.box.intersects(visible) else { continue }
                var path = Path()
                let start = viewport.toScreen(edge.start), end = viewport.toScreen(edge.end)
                path.move(to: start)
                path.addCurve(to: end, control1: viewport.toScreen(edge.control1), control2: viewport.toScreen(edge.control2))
                var width = (0.9 + 3.6 * edge.strength) * lineScale
                if isLit { width += differentiate ? 2 : 1 }
                let dimmed = lit.isActive && !isLit
                let color = isLit ? Color.ds.accent : base.opacity(dimmed ? 0.18 : 0.55)
                context.stroke(path, with: .color(color), style: StrokeStyle(lineWidth: width, lineCap: .round, dash: edge.isCode ? [width * 2.5 + 3, width * 2 + 3] : []))
                if zoom >= 0.3 {
                    context.fill(
                        arrowhead(at: end, from: viewport.toScreen(edge.control2), size: 6 + width * 1.4),
                        with: .color(color)
                    )
                }
            }
        }

        // Systems.
        if let heading = layout.aloneHeading, heading.intersects(visible) {
            let at = viewport.toScreen(CGPoint(x: heading.minX, y: heading.midY))
            let text = context.resolve(Text(verbatim: aloneHeading).font(.system(size: min(max(13 * zoom, 9), 20), weight: .medium))
                .foregroundStyle(Color.ds.labelSecondary))
            context.draw(text, at: at, anchor: .leading)
        }
        let inView = layout.nodes.filter { $0.rect.intersects(visible) }
        let showTitles = inView.count <= Self.labelBudget && NodeGeometry.width(zoom) >= 70
        for node in inView {
            let rect = CGRect(
                origin: viewport.toScreen(node.rect.origin),
                size: CGSize(width: node.rect.width * zoom, height: node.rect.height * zoom)
            )
            let isLit = lit.nodes.contains(node.id)
            let isPicked = selection == .system(node.id)
            let dimmed = lit.isActive && !isLit
            let corner = min(max(12 * zoom, 3), 18)
            let shape = Path(roundedRect: rect, cornerRadius: corner, style: .continuous)

            context.opacity = dimmed ? 0.4 : 1
            context.fill(shape, with: .color(node.isAlone ? Color.ds.bgSunken : Color.ds.bgRaised))
            if isPicked {
                if hasKeyboardFocus {
                    let halo = Path(roundedRect: rect.insetBy(dx: -4, dy: -4), cornerRadius: corner + 4, style: .continuous)
                    context.stroke(halo, with: .color(Color.ds.accent.opacity(0.45)), lineWidth: 3)
                }
                context.stroke(shape, with: .color(Color.ds.accent), lineWidth: 2.5)
            } else if isLit {
                context.stroke(shape, with: .color(Color.ds.accent.opacity(0.8)), lineWidth: 1.5)
            } else {
                let style = StrokeStyle(lineWidth: 1, dash: node.isAlone ? [4, 3] : [])
                context.stroke(shape, with: .color(Color.ds.separator), style: style)
            }
            if showTitles { drawTitles(&context, node: node, rect: rect) }
            context.opacity = 1
        }
    }

    private func drawTitles(_ context: inout GraphicsContext, node: MapNode, rect: CGRect) {
        let inset = min(max(10 * zoom, 5), 14)
        let area = rect.insetBy(dx: inset, dy: 6 * zoom)
        let titleSize = min(max(13 * zoom, 8), 20)
        let title = context.resolve(
            Text(verbatim: node.title).font(.system(size: titleSize, weight: .semibold)).foregroundStyle(Color.ds.labelPrimary)
        )
        let caption = context.resolve(
            Text(verbatim: node.caption).font(.system(size: max(titleSize - 2, 7))).foregroundStyle(Color.ds.labelSecondary)
        )
        context.drawLayer { layer in
            layer.clip(to: Path(area))
            layer.draw(title, at: CGPoint(x: area.minX, y: area.minY + area.height * 0.06), anchor: .topLeading)
            layer.draw(caption, at: CGPoint(x: area.minX, y: area.maxY - area.height * 0.04), anchor: .bottomLeading)
        }
    }

    // MARK: Helpers

    private struct Lit {
        var nodes: Set<Int> = []
        var edges: Set<Int> = []
        var isActive: Bool { !nodes.isEmpty }
    }

    private func litSets() -> Lit {
        var lit = Lit()
        switch focus {
        case let .system(index)?:
            guard layout.nodes.indices.contains(index) else { return lit }
            lit.nodes.insert(index)
            for id in layout.edgesOfNode[index] {
                lit.edges.insert(id)
                lit.nodes.insert(layout.edges[id].from)
                lit.nodes.insert(layout.edges[id].to)
            }
        case let .connection(id)?:
            guard layout.edges.indices.contains(id) else { return lit }
            lit.edges.insert(id)
            lit.nodes = [layout.edges[id].from, layout.edges[id].to]
        case nil:
            break
        }
        return lit
    }

    private func arrowhead(at tip: CGPoint, from control: CGPoint, size: CGFloat) -> Path {
        let angle = atan2(tip.y - control.y, tip.x - control.x)
        var path = Path()
        path.move(to: tip)
        path.addLine(to: CGPoint(x: tip.x - size * cos(angle - 0.42), y: tip.y - size * sin(angle - 0.42)))
        path.addLine(to: CGPoint(x: tip.x - size * cos(angle + 0.42), y: tip.y - size * sin(angle + 0.42)))
        path.closeSubpath()
        return path
    }
}

private enum NodeGeometry {
    static func width(_ zoom: CGFloat) -> CGFloat { MapLayoutEngine.nodeSize.width * zoom }
}
