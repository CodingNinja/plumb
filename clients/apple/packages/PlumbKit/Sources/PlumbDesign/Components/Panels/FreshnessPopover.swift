import SwiftUI

/// The freshness popover content (APP_DESIGN §5.7.4), 340 wide: ring, band and explanation; the three clocks (Age,
/// Freshness with the number, Validity); the "Why" list whose signed lines sum to the score; AI signals dashed and
/// unscored; the monitoring line; optional actions. The number appears here and nowhere else.
public struct FreshnessPopover: View {
    public static let width: CGFloat = 340
    /// The column the signed points are right-aligned in.
    static let pointsColumn: CGFloat = 44
    static let clockColumn: CGFloat = 72

    private let model: FreshnessPopoverModel
    private let actions: FreshnessPopoverActions
    private let openContribution: ((FreshnessContribution) -> Void)?
    private let animatesRing: Bool

    /// `openContribution` shows the disclosure chevron on every line and runs when a line is chosen.
    public init(
        _ model: FreshnessPopoverModel,
        actions: FreshnessPopoverActions = FreshnessPopoverActions(),
        openContribution: ((FreshnessContribution) -> Void)? = nil,
        animatesRing: Bool = true
    ) {
        self.model = model
        self.actions = actions
        self.openContribution = openContribution
        self.animatesRing = animatesRing
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            header
            Divider()
            clocks
            Divider()
            why
            if let monitoring = model.monitoring {
                monitoringLine(monitoring)
            }
            if actions.hasAny {
                Divider()
                actionRow
            }
        }
        .padding(DS.Space.l)
        .frame(width: Self.width, alignment: .leading)
        .background(Color.ds.bgRaised)
    }

    private var header: some View {
        HStack(alignment: .top, spacing: DS.Space.m) {
            FreshnessRing(model.band, size: .large, score: model.showsScore ? model.score : nil, reason: model.explanation, animatesOnAppear: animatesRing)
            Text(verbatim: model.explanation)
                .font(Font.ds.callout)
                .foregroundStyle(.dsSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    private var clocks: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            clock(PanelText.string("clock.age", "Age")) {
                Text(verbatim: model.ageText)
            }
            clock(PanelText.string("clock.freshness", "Health")) {
                HStack(spacing: DS.Space.xs) {
                    FreshnessDot(model.band).dsDecorative()
                    Text(verbatim: model.showsScore
                        ? String(format: PanelText.string("clock.freshnessValue", "%@ (%lld)"), model.band.word, model.score)
                        : model.band.word)
                }
            }
            clock(PanelText.string("clock.validity", "Validity")) {
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
                    ValidityMark(model.validity)
                    Text(verbatim: model.validityText).fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func clock(_ title: String, @ViewBuilder value: () -> some View) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Text(verbatim: title)
                .font(Font.ds.caption)
                .foregroundStyle(.dsTertiary)
                .frame(width: Self.clockColumn, alignment: .leading)
            value()
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelPrimary)
            Spacer(minLength: 0)
        }
        .accessibilityElement(children: .combine)
    }

    private var why: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: model.showsScore
                ? PanelText.string("why.title", "What changed")
                : PanelText.string("why.titlePlain", "What changed"))
                .font(Font.ds.sectionLabel)
                .foregroundStyle(.dsTertiary)
                .accessibilityAddTraits(.isHeader)
            ForEach(model.contributions) { line in
                contributionRow(line)
            }
        }
    }

    @ViewBuilder
    private func contributionRow(_ line: FreshnessContribution) -> some View {
        if let openContribution {
            Button { openContribution(line) } label: { rowContent(line, showsChevron: true) }
                .buttonStyle(.plain)
        } else {
            rowContent(line, showsChevron: false)
        }
    }

    private func rowContent(_ line: FreshnessContribution, showsChevron: Bool) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Text(verbatim: line.pointsText)
                .font(Font.ds.caption)
                .monospacedDigit()
                .foregroundStyle(line.isAISignal ? Color.ds.hypothesis : Color.ds.labelPrimary)
                .frame(width: Self.pointsColumn, alignment: .trailing)
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
                if line.isAISignal {
                    Image(systemName: DS.Symbol.Provenance.aiHypothesis.name)
                        .font(Font.ds.caption)
                        .imageScale(.small)
                        .foregroundStyle(Color.ds.hypothesis)
                        .accessibilityHidden(true)
                }
                Text(verbatim: line.text)
                    .font(Font.ds.callout)
                    .foregroundStyle(line.isAISignal ? Color.ds.labelSecondary : Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                if line.isAISignal {
                    Text(verbatim: PanelText.string("why.notScored.parenthesised", "(not scored)"))
                        .font(Font.ds.caption)
                        .foregroundStyle(.dsTertiary)
                }
            }
            Spacer(minLength: 0)
            if showsChevron {
                Image(systemName: "chevron.right")
                    .font(Font.ds.caption.weight(.semibold))
                    .imageScale(.small)
                    .foregroundStyle(.dsTertiary)
            }
        }
        .padding(.vertical, DS.Space.xxs)
        .padding(.horizontal, line.isAISignal ? DS.Space.xs : 0)
        .modifier(AISignalBorder(isAI: line.isAISignal))
        .contentShape(Rectangle())
        .dsA11yGlyph(line.spokenLabel, role: .text)
    }

    private func monitoringLine(_ monitoring: FreshnessMonitoring) -> some View {
        HStack(spacing: DS.Space.xs) {
            Text(verbatim: PanelText.string("monitoring.title", "Monitoring:"))
                .foregroundStyle(.dsTertiary)
            Text(verbatim: monitoring.text)
                .foregroundStyle(.dsSecondary)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
            FreshnessDot(monitoring.band)
        }
        .font(Font.ds.caption)
        .accessibilityElement(children: .combine)
    }

    private var actionRow: some View {
        HStack {
            if let markHistorical = actions.markHistorical {
                Button(PanelText.string("action.markHistorical", "Mark as historical"), action: markHistorical)
            }
            Spacer(minLength: 0)
            if let verify = actions.verify {
                Button(PanelText.string("action.verify", "Verify…"), action: verify)
                    .keyboardShortcut(.defaultAction)
                    .buttonStyle(.borderedProminent)
            }
        }
        .controlSize(.small)
    }
}

/// The dashed hypothesis border an AI signal row wears; scored rows get none.
private struct AISignalBorder: ViewModifier {
    let isAI: Bool

    func body(content: Content) -> some View {
        if isAI {
            content.dsBasisBorder(.hypothesis, cornerRadius: DS.Radius.xs)
        } else {
            content
        }
    }
}

/// The freshness ring as a button that opens the popover (the control the document header, the inspector and the
/// cards use). Nothing but the band and ring show until it is opened.
public struct FreshnessIndicator: View {
    private let model: FreshnessPopoverModel
    private let size: FreshnessRing.Size
    private let actions: FreshnessPopoverActions
    private let openContribution: ((FreshnessContribution) -> Void)?
    private let animatesRing: Bool
    @State private var isPresented = false

    public init(
        _ model: FreshnessPopoverModel,
        size: FreshnessRing.Size = .medium,
        actions: FreshnessPopoverActions = FreshnessPopoverActions(),
        openContribution: ((FreshnessContribution) -> Void)? = nil,
        animatesRing: Bool = true
    ) {
        self.animatesRing = animatesRing
        self.model = model
        self.size = size
        self.actions = actions
        self.openContribution = openContribution
    }

    public var body: some View {
        Button { isPresented.toggle() } label: {
            FreshnessRing(model.band, size: size, score: model.showsScore ? model.score : nil, reason: model.explanation, animatesOnAppear: animatesRing)
        }
        .buttonStyle(.plain)
        .popover(isPresented: $isPresented, arrowEdge: .bottom) {
            FreshnessPopover(model, actions: actions, openContribution: openContribution, animatesRing: animatesRing)
        }
        .accessibilityHint(PanelText.string("indicator.hint", "Shows why Plumb says this"))
    }
}
