import SwiftUI

/// The freshness ring (APP_DESIGN §5.4.3) in three sizes. The ring holds no words or numbers (the health
/// phrase is in its tooltip and VoiceOver label, and beside it where a page shows it); the arc length is the score. Stale gets a notch at 12 o'clock, unknown a dashed track with no arc, exempt shows the
/// history glyph instead of a ring. The arc fills once, on first appearance (final value under Reduce Motion).
public struct FreshnessRing: View {
    public enum Size: CaseIterable, Sendable {
        case small, medium, large

        public var side: CGFloat {
            switch self {
            case .small: 16
            case .medium: 28
            case .large: 56
            }
        }

        var lineWidth: CGFloat {
            switch self {
            case .small: 2
            case .medium: 3
            case .large: 5
            }
        }
    }

    public let band: DSFreshnessBand
    public let size: Size
    public let score: Int?
    public let reason: String?
    private let animatesOnAppear: Bool

    @Environment(\.dsAppearance) private var appearance
    @Environment(\.motionPolicy) private var motion
    @State private var filled: Bool

    /// - Parameter animatesOnAppear: false draws the final value at once (snapshots, previews).
    public init(_ band: DSFreshnessBand, size: Size = .medium, score: Int? = nil, reason: String? = nil, animatesOnAppear: Bool = true) {
        self.band = band
        self.size = size
        self.score = score
        self.reason = reason
        self.animatesOnAppear = animatesOnAppear
        _filled = State(initialValue: !animatesOnAppear)
    }

    /// The animation of the first fill: none under Reduce Motion, which draws the final value.
    static func fillAnimation(reduceMotion: Bool) -> Animation? {
        MotionPolicy(reduces: reduceMotion).animation(DS.Motion.ringFill)
    }

    /// Arc length as a fraction of the circle; the band's own representative value when no score is given.
    static func fraction(band: DSFreshnessBand, score: Int?) -> Double {
        switch band {
        case .unknown, .exempt: 0
        case .fresh, .drifting, .stale:
            Double(min(max(score ?? representativeScore(band), 0), 100)) / 100
        }
    }

    private static func representativeScore(_ band: DSFreshnessBand) -> Int {
        switch band {
        case .fresh: 100
        case .drifting: 55
        default: 20
        }
    }

    public var body: some View {
        ring
            .frame(width: size.side, height: size.side)
            .onAppear {
                guard !filled else { return }
                if let animation = Self.fillAnimation(reduceMotion: motion.reduces) {
                    withAnimation(animation) { filled = true }
                } else {
                    filled = true
                }
            }
            .accessibilityElement()
            .accessibilityLabel(band.spokenLabel(reason: reason, score: score))
            .help(SignalText.spoken(band.word, reason: reason) + ". " + band.help)
    }

    @ViewBuilder
    private var ring: some View {
        if band == .exempt {
            Image(systemName: band.symbol.name)
                .font(.system(size: size.side * 0.7))
                .foregroundStyle(band.tone.color)
        } else {
            ZStack {
                track
                if band != .unknown {
                    Circle().inset(by: size.lineWidth / 2)
                        .trim(from: 0, to: filled ? Self.fraction(band: band, score: score) : 0)
                        .stroke(band.tone.color, style: StrokeStyle(lineWidth: size.lineWidth, lineCap: .butt))
                        .rotationEffect(.degrees(-90))
                }
                if band == .stale {
                    Capsule().fill(band.tone.color)
                        .frame(width: size.lineWidth * 0.6, height: size.lineWidth * 2)
                        .offset(y: -(size.side / 2 - size.lineWidth / 2))
                }
            }
        }
    }

    @ViewBuilder
    private var track: some View {
        if band == .unknown {
            Circle().inset(by: size.lineWidth / 2)
                .stroke(Color.ds.labelTertiary, style: StrokeStyle(lineWidth: size.lineWidth, dash: DS.Stroke.style(for: .hypothesis).dash))
        } else {
            Circle().inset(by: size.lineWidth / 2)
                .stroke(Color.ds.separator, lineWidth: size.lineWidth)
        }
    }
}
