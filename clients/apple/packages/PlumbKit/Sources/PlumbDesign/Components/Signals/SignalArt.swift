import SwiftUI
#if canImport(AppKit)
import AppKit
#endif

/// One drawn piece of a small glyph: a path in a square of `SignalArt.side` points, filled and/or stroked in a token.
/// The SwiftUI views and the TextKit image renderers both draw this list, so the two can never disagree.
struct SignalShape {
    var path: CGPath
    var fill: SignalTone?
    var stroke: SignalTone?
    var lineWidth: CGFloat = DS.Stroke.width
    var dash: [CGFloat] = []
    var roundCaps = false

    var strokeStyle: StrokeStyle {
        StrokeStyle(lineWidth: lineWidth, lineCap: roundCaps ? .round : .butt, lineJoin: roundCaps ? .round : .miter, dash: dash)
    }
}

/// Geometry of the 8pt gutter glyphs (claim markers and finding dots).
enum SignalArt {
    static let side: CGFloat = DS.Metric.gutterMarker
    private static let centre = CGPoint(x: side / 2, y: side / 2)

    // MARK: Claim markers (APP_DESIGN §5.7.6)

    static func shapes(for state: DSClaimState, increaseContrast: Bool = false) -> [SignalShape] {
        let width = DS.Stroke.width(increaseContrast: increaseContrast)
        switch state {
        case .supported:
            return [SignalShape(path: disc(), fill: .ok)]
        case .evidenceChanged:
            return [
                SignalShape(path: leftHalfDisc(), fill: .watch),
                SignalShape(path: ring(width), stroke: .watch, lineWidth: width),
            ]
        case .contradicted:
            return [
                SignalShape(path: ring(width), stroke: .act, lineWidth: width),
                SignalShape(path: line(from: CGPoint(x: centre.x, y: 0), to: CGPoint(x: centre.x, y: side * 0.4)), stroke: .act, lineWidth: width * 1.5),
            ]
        case .unsupported:
            return [SignalShape(path: ring(width), stroke: .tertiary, lineWidth: width, dash: DS.Stroke.style(for: .hypothesis).dash)]
        case .aiUnchecked:
            // "Not checked yet" is a plain extraction, no AI: the neutral questionmark.circle (HIG: a question mark says
            // "unknown"), a solid tertiary ring (unsupported is the dashed one) with a small question mark in it.
            return [
                SignalShape(path: ring(width), stroke: .tertiary, lineWidth: width),
                SignalShape(path: questionHook(), stroke: .tertiary, lineWidth: width * 0.8, roundCaps: true),
                SignalShape(path: CGPath(ellipseIn: CGRect(x: centre.x - 0.5, y: 5.6, width: 1, height: 1), transform: nil), fill: .tertiary),
            ]
        case .certaintyEscalation:
            let arrow = CGMutablePath()
            arrow.move(to: CGPoint(x: centre.x, y: side - 1))
            arrow.addLine(to: CGPoint(x: centre.x, y: 1))
            arrow.move(to: CGPoint(x: 1.5, y: 3.5))
            arrow.addLine(to: CGPoint(x: centre.x, y: 1))
            arrow.addLine(to: CGPoint(x: side - 1.5, y: 3.5))
            return [SignalShape(path: arrow, stroke: .watch, lineWidth: width * 1.25, roundCaps: true)]
        case .refuted:
            return [SignalShape(path: outlinedCross(), stroke: .act, lineWidth: width)]
        }
    }

    // MARK: Finding dots (APP_DESIGN §5.7.1)

    static func shapes(for severity: DSSeverity, increaseContrast: Bool = false) -> [SignalShape] {
        let width = DS.Stroke.width(increaseContrast: increaseContrast)
        let tone = severity.tone
        switch severity {
        case .critical:
            return [SignalShape(path: polygon((0 ..< 8).map { index in
                let angle = (Double(index) + 0.5) * .pi / 4
                return CGPoint(x: centre.x + side / 2 * cos(angle), y: centre.y + side / 2 * sin(angle))
            }), fill: tone)]
        case .high:
            return [SignalShape(path: polygon([CGPoint(x: centre.x, y: 0.5), CGPoint(x: side - 0.2, y: side - 1), CGPoint(x: 0.2, y: side - 1)]), fill: tone)]
        case .medium:
            return [SignalShape(path: polygon([CGPoint(x: centre.x, y: 0), CGPoint(x: side, y: centre.y), CGPoint(x: centre.x, y: side), CGPoint(x: 0, y: centre.y)]), fill: tone)]
        case .low:
            return [SignalShape(path: CGPath(ellipseIn: CGRect(x: 1.25, y: 1.25, width: side - 2.5, height: side - 2.5), transform: nil), fill: tone)]
        case .info:
            return [SignalShape(path: ring(width), stroke: tone, lineWidth: width)]
        }
    }

    // MARK: Primitives

    private static func disc() -> CGPath {
        CGPath(ellipseIn: CGRect(x: 0, y: 0, width: side, height: side), transform: nil)
    }

    /// A ring whose stroke stays inside the square.
    private static func ring(_ width: CGFloat) -> CGPath {
        CGPath(ellipseIn: CGRect(x: 0, y: 0, width: side, height: side).insetBy(dx: width / 2, dy: width / 2), transform: nil)
    }

    private static func line(from start: CGPoint, to end: CGPoint) -> CGPath {
        let path = CGMutablePath()
        path.move(to: start)
        path.addLine(to: end)
        return path
    }

    private static func polygon(_ points: [CGPoint]) -> CGPath {
        let path = CGMutablePath()
        path.addLines(between: points)
        path.closeSubpath()
        return path
    }

    private static func leftHalfDisc() -> CGPath {
        // Sampled, so the result does not depend on how an arc's direction is read in a flipped context.
        let radius = side / 2
        let points = (0 ... 24).map { step -> CGPoint in
            let angle = Double.pi / 2 + Double(step) / 24 * .pi
            return CGPoint(x: centre.x + radius * cos(angle), y: centre.y + radius * sin(angle))
        }
        return polygon(points)
    }

    /// The curve of a question mark, inside the ring (the dot is drawn apart).
    private static func questionHook() -> CGPath {
        let path = CGMutablePath()
        path.move(to: CGPoint(x: 2.9, y: 3.2))
        path.addCurve(to: CGPoint(x: 5.1, y: 3.2), control1: CGPoint(x: 2.9, y: 1.7), control2: CGPoint(x: 5.1, y: 1.7))
        path.addCurve(to: CGPoint(x: centre.x, y: 4.5), control1: CGPoint(x: 5.1, y: 3.9), control2: CGPoint(x: centre.x, y: 3.8))
        return path
    }

    /// A plus turned 45 degrees (a cross), drawn as an outline only.
    private static func outlinedCross() -> CGPath {
        let arm: CGFloat = 1.2
        let reach: CGFloat = 3.75
        let plus = [
            (arm, -reach), (arm, -arm), (reach, -arm), (reach, arm), (arm, arm), (arm, reach),
            (-arm, reach), (-arm, arm), (-reach, arm), (-reach, -arm), (-arm, -arm), (-arm, -reach),
        ]
        let turn = Double.pi / 4
        return polygon(plus.map { point in
            CGPoint(
                x: centre.x + point.0 * cos(turn) - point.1 * sin(turn),
                y: centre.y + point.0 * sin(turn) + point.1 * cos(turn)
            )
        })
    }
}

/// Draws shapes into a SwiftUI canvas, resolving tokens from the view's environment.
struct SignalShapesView: View {
    let shapes: [SignalShape]

    var body: some View {
        Canvas { context, _ in
            for shape in shapes {
                let path = Path(shape.path)
                if let fill = shape.fill { context.fill(path, with: .color(fill.color)) }
                if let stroke = shape.stroke { context.stroke(path, with: .color(stroke.color), style: shape.strokeStyle) }
            }
        }
        .frame(width: SignalArt.side, height: SignalArt.side)
    }
}

#if canImport(AppKit)
extension SignalArt {
    /// An image of the shapes for TextKit, resolved for `appearance` each time it is drawn. Not a template image.
    static func image(_ shapes: [SignalShape], appearance: NSAppearance, description: String) -> NSImage {
        let image = NSImage(size: NSSize(width: side, height: side), flipped: true) { _ in
            appearance.performAsCurrentDrawingAppearance {
                guard let context = NSGraphicsContext.current?.cgContext else { return }
                for shape in shapes {
                    if let fill = shape.fill {
                        context.setFillColor(fill.platformColor.cgColor)
                        context.addPath(shape.path)
                        context.fillPath()
                    }
                    if let stroke = shape.stroke {
                        context.setStrokeColor(stroke.platformColor.cgColor)
                        context.setLineWidth(shape.lineWidth)
                        context.setLineCap(shape.roundCaps ? .round : .butt)
                        context.setLineJoin(shape.roundCaps ? .round : .miter)
                        context.setLineDash(phase: 0, lengths: shape.dash)
                        context.addPath(shape.path)
                        context.strokePath()
                    }
                }
            }
            return true
        }
        image.isTemplate = false
        image.accessibilityDescription = description
        return image
    }
}
#endif
