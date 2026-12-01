import SwiftUI

/// The finding card (APP_DESIGN §5.7.5): radius 14, padding 16, a 3pt severity bar on the leading edge.
/// Header (severity glyph and label, state pill, more menu), title, description, evidence chips and a 3-line snippet
/// well, footer actions and "detected 2 h". Suspected and AI findings use the hypothesis grammar (dashed border and
/// bar, HypothesisMark, "Possibly"). Intentional, historical, verified and dismissed findings collapse to one line.
/// An AI finding with no evidence is never rendered.
public struct FindingCard: View {
    private let reading = DSWordingReading()
    private let model: FindingCardModel
    private let now: Date
    private let actions: FindingCardActions
    private let openEvidence: ((FindingEvidence) -> Void)?
    private let isExpanded: Bool
    var forcedFocus: Bool?

    /// `now` is the injected clock the "detected" age is computed against. `isExpanded` opens a collapsed state.
    public init(
        _ model: FindingCardModel,
        now: Date,
        actions: FindingCardActions = FindingCardActions(),
        openEvidence: ((FindingEvidence) -> Void)? = nil,
        isExpanded: Bool = false
    ) {
        self.model = model
        self.now = now
        self.actions = actions
        self.openEvidence = openEvidence
        self.isExpanded = isExpanded
    }

    public static let barWidth: CGFloat = 3
    public static let padding: CGFloat = DS.Space.l

    private var collapsed: Bool { model.state.collapsesByDefault && !isExpanded }
    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous) }
    private var tint: Color { model.severity.tone.color }

    public var body: some View {
        if model.isRenderable {
            rendered
        } else {
            refuse()
        }
    }

    /// Debug builds trap so the producer is fixed; release builds draw nothing.
    private func refuse() -> EmptyView {
        assertionFailure("FindingCard: an AI finding with no evidence must never reach the UI")
        return EmptyView()
    }

    private var rendered: some View {
        HStack(spacing: 0) {
            bar
            if collapsed { collapsedContent } else { fullContent }
        }
        .background(Color.ds.bgRaised)
        .clipShape(shape)
        .overlay { if model.isSuspected { DSBasisStroke(.hypothesis, cornerRadius: DS.Radius.l) } }
        .dsElevation(.e0, in: shape)
        .opacity(model.state == .dismissed ? 0.6 : 1)
        .dsFocusRing(cornerRadius: DS.Radius.l, forced: forcedFocus)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(model.spokenLabel(now: now))
    }

    // MARK: Bar

    @ViewBuilder private var bar: some View {
        if model.isSuspected {
            DashedBar().stroke(tint, style: StrokeStyle(lineWidth: Self.barWidth, dash: DS.Stroke.style(for: .hypothesis).dash))
                .frame(width: Self.barWidth)
        } else {
            Rectangle().fill(tint).frame(width: Self.barWidth)
        }
    }

    private struct DashedBar: Shape {
        func path(in rect: CGRect) -> Path {
            var path = Path()
            path.move(to: CGPoint(x: rect.midX, y: rect.minY))
            path.addLine(to: CGPoint(x: rect.midX, y: rect.maxY))
            return path
        }
    }

    // MARK: Collapsed

    private var collapsedContent: some View {
        HStack(spacing: DS.Space.s) {
            SeverityGlyph(model.severity)
            Text(verbatim: model.title).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary).lineLimit(1)
            Spacer(minLength: DS.Space.s)
            statePill
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
    }

    // MARK: Full

    private var fullContent: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            header
            Text(verbatim: model.title).font(Font.ds.title3).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            Text(verbatim: model.shownDescription).font(Font.ds.callout).foregroundStyle(.dsSecondary)
                .fixedSize(horizontal: false, vertical: true)
            if !model.evidence.isEmpty { evidenceChips }
            if let snippet = model.snippet { snippetWell(snippet) }
            footer
            if model.isAnnotation {
                Text(verbatim: CompositeText.string("finding.footnote", "Saved on this Mac. The repository is unchanged."))
                    .font(Font.ds.caption).foregroundStyle(.dsTertiary)
            }
        }
        .padding(Self.padding)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var header: some View {
        HStack(spacing: DS.Space.xsPlus) {
            SeverityGlyph(model.severity).dsDecorative()
            Text(verbatim: model.severity.word).font(Font.ds.sectionLabel).foregroundStyle(tint)
                .help(model.severity.help(wording: reading.wording))
            Spacer(minLength: DS.Space.s)
            if let source = model.hypothesis {
                DSHypothesisMark(model: source.model, promptVersion: source.promptVersion, date: source.date)
            }
            statePill
            moreMenu
        }
    }

    private var pillTint: Color {
        switch model.state {
        case .suspected: Color.ds.hypothesis
        case .verified, .resolved: Color.ds.validityVerified
        case .historical: Color.ds.temporalHistorical
        case .confirmed, .intentional, .dismissed: Color.ds.labelSecondary
        }
    }

    private var statePill: some View {
        DSPill(model.state.word, symbol: model.state.symbol, variant: model.isSuspected ? .dashed : .outline, tint: pillTint)
            .help(model.state.help)
    }

    @ViewBuilder private var moreMenu: some View {
        let items = actions.supplied(wording: reading.wording)
        if !items.isEmpty {
            let label = CompositeText.string("finding.more", "More actions")
            Menu {
                ForEach(items.indices, id: \.self) { index in
                    Button(items[index].title, action: items[index].run)
                }
            } label: {
                Image(systemName: "ellipsis").font(Font.ds.body).foregroundStyle(.dsSecondary)
            }
            .menuStyle(.borderlessButton)
            .menuIndicator(.hidden)
            .fixedSize()
            .accessibilityLabel(label)
            .accessibilityInputLabels([label])
        }
    }

    private var evidenceChips: some View {
        FlowLayout {
            ForEach(model.evidence) { item in
                EvidenceChip(item.kind, text: item.text, changedSinceVerification: item.changedSinceVerification) {
                    openEvidence?(item)
                }
            }
        }
    }

    private func snippetWell(_ snippet: FindingSnippet) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            ForEach(snippet.lines.indices, id: \.self) { index in
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    Text(verbatim: "\(snippet.firstLineNumber + index)")
                        .font(Font.ds.captionMono).foregroundStyle(.dsQuaternary)
                        .frame(minWidth: 18, alignment: .trailing)
                    Text(snippet.attributed(line: index, tint: tint))
                        .font(Font.ds.captionMono).foregroundStyle(Color.ds.labelPrimary)
                        .lineLimit(1).truncationMode(.tail)
                }
            }
        }
        .padding(DS.Space.s)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
        .dsA11yGlyph(snippet.lines.joined(separator: " "), role: .text)
    }

    @ViewBuilder private var footer: some View {
        let items = actions.supplied(wording: reading.wording)
        HStack(spacing: DS.Space.m) {
            ForEach(items.indices, id: \.self) { index in
                Button(action: items[index].run) {
                    Text(verbatim: items[index].title).font(Font.ds.caption)
                        .foregroundStyle(index == 0 ? Color.ds.accent : Color.ds.labelSecondary)
                }
                .buttonStyle(.plain)
                .help(items[index].help)
                .accessibilityInputLabels([items[index].title])
            }
            Spacer(minLength: DS.Space.s)
            Text(verbatim: String(format: CompositeText.string("finding.detected", "Found %@"), DocumentAge(from: model.detectedAt, to: now).inWords))
                .font(Font.ds.caption).foregroundStyle(.dsTertiary)
        }
    }

    func forcing(focus: Bool?) -> FindingCard {
        var copy = self
        copy.forcedFocus = focus
        return copy
    }
}

/// "Show 3 dismissed" / "Hide dismissed": dismissed findings stay hidden until asked for. Renders nothing at zero.
public struct DismissedFindingsToggle: View {
    private let count: Int
    @Binding private var isShown: Bool

    public init(count: Int, isShown: Binding<Bool>) {
        self.count = count
        _isShown = isShown
    }

    static func title(count: Int, isShown: Bool) -> String {
        isShown
            ? CompositeText.string("finding.hideDismissed", "Hide dismissed")
            : String(format: CompositeText.string("finding.showDismissed", "Show %lld dismissed"), count)
    }

    public var body: some View {
        if count > 0 {
            let title = Self.title(count: count, isShown: isShown)
            Button { isShown.toggle() } label: {
                Text(verbatim: title).font(Font.ds.caption).foregroundStyle(.dsSecondary)
            }
            .buttonStyle(.plain)
            .accessibilityInputLabels([title])
        }
    }
}
