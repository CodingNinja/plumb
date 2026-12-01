import SwiftUI

/// Where an AI-written summary came from (the HypothesisMark tooltip).
public struct HypothesisSource: Sendable, Hashable {
    public var model: String
    public var promptVersion: Int
    public var date: Date

    public init(model: String, promptVersion: Int, date: Date) {
        self.model = model
        self.promptVersion = promptVersion
        self.date = date
    }
}

/// What a knowledge card shows (APP_DESIGN §5.7.3). All the card's text is worked out once, here, when the model is
/// built (the health words, the tooltip, the sentence VoiceOver reads), so drawing the card, and scrolling a grid of
/// them, does no string work. The fields are `let`: a changed document makes a new model.
public struct KnowledgeCardModel: Sendable, Hashable {
    public let title: String
    public let summary: String
    /// How many lines of summary the card shows: 0 to 3. Documents' "Summary lines" setting sets it; 3 is the card's own.
    public let summaryLines: Int
    /// Non-nil when the summary was written by a model: the card adds the HypothesisMark.
    public let summarySource: HypothesisSource?
    public let intentTitle: String
    public let family: DSIntentFamily
    public let symbol: DS.Symbol.Intent
    /// The intent classification is only an AI hypothesis: the tile gets the dashed outline.
    public let intentHypothesisOnly: Bool
    public let freshness: DSFreshnessBand
    public let validity: DSValidity
    public let authority: DSAuthority
    public let authorityInferred: Bool
    /// Relationship pills ("Implements 3", "Superseded by ADR-12").
    public let relationships: [String]
    /// The caption line under the hairline ("3 wk ago · Claude Code · 1,240 words").
    public let meta: String
    /// The same line for a card too narrow for all of it (without the length); nil when there is nothing shorter.
    public let compactMeta: String?
    /// The card's one health phrase (pp-01): freshness, worsened by the seal; the seal's own words only add detail.
    public let healthPhrase: DSHealthPhrase
    /// The health line's words and its tooltip (what it means and what to do), worked out once.
    public let healthTitle: String
    public let healthTooltip: String
    /// The card read as one sentence, for VoiceOver.
    public let spokenLabel: String

    public init(
        title: String,
        summary: String,
        summaryLines: Int = 3,
        summarySource: HypothesisSource? = nil,
        intentTitle: String,
        family: DSIntentFamily,
        symbol: DS.Symbol.Intent,
        intentHypothesisOnly: Bool = false,
        freshness: DSFreshnessBand = .unknown,
        validity: DSValidity = .unknown,
        authority: DSAuthority = .current,
        authorityInferred: Bool = false,
        relationships: [String] = [],
        meta: String = "",
        compactMeta: String? = nil
    ) {
        self.title = title
        self.summary = summary
        self.summaryLines = min(max(summaryLines, 0), 3)
        self.summarySource = summarySource
        self.intentTitle = intentTitle
        self.family = family
        self.symbol = symbol
        self.intentHypothesisOnly = intentHypothesisOnly
        self.freshness = freshness
        self.validity = validity
        self.authority = authority
        self.authorityInferred = authorityInferred
        self.relationships = relationships
        self.meta = meta
        self.compactMeta = compactMeta
        let phrase = DSHealthPhrase.combined(freshness: freshness, validity: validity)
        healthPhrase = phrase
        healthTitle = phrase.title
        healthTooltip = phrase.tooltip
        spokenLabel = CompositeText.sentence([
            title,
            String(format: CompositeText.string("row.a11y.intent", "%@ document"), intentTitle.lowercased()),
            summary,
            summarySource.map { BasisText.hypothesisAccessibility(model: $0.model) },
            phrase.title.lowercased(),
            validity.detail?.lowercased(),
            authority == .current ? nil : BasisText.label(authority).lowercased(),
            meta,
        ])
    }
}

/// The one document card (APP_DESIGN §5.7.3, design/product-pages.md section 3): min width 240, max 320, padding 16,
/// radius 14, a 2pt intent rule on top. Order: glyph tile and intent label, seal; title (New York, 2 lines); summary
/// (0 to 3 lines, with the HypothesisMark when AI wrote it); the health line in the shared words; authority and
/// relationship pills; hairline; meta caption. Hover lifts it to e1 and shows Quick Look; Reduce Motion switches the
/// lift's ease off. Documents' grid, the reader's hover peek and the catalog all draw this one card.
public struct KnowledgeCard: View {
    @State private var hovering = false
    private let model: KnowledgeCardModel
    private let isSelected: Bool
    private let quickLook: (() -> Void)?
    var forcedHover = false
    var forcedFocus: Bool?

    public init(_ model: KnowledgeCardModel, isSelected: Bool = false, quickLook: (() -> Void)? = nil) {
        self.model = model
        self.isSelected = isSelected
        self.quickLook = quickLook
    }

    public static let minWidth: CGFloat = 240
    public static let maxWidth: CGFloat = 320
    public static let padding: CGFloat = DS.Space.l
    public static let topRuleHeight: CGFloat = 2

    private var isHovering: Bool { hovering || forcedHover }

    public var body: some View {
        card
            .frame(minWidth: Self.minWidth, maxWidth: Self.maxWidth)
            .onHover { hovering = $0 }
            .dsFocusRing(cornerRadius: DS.Radius.l, forced: forcedFocus)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(model.spokenLabel)
            .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
            .accessibilityActions {
                if let quickLook { Button(CompositeText.string("card.quickLook", "Quick Look"), action: quickLook) }
            }
    }

    private var card: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(spacing: DS.Space.s) {
                DSIntentLabel(family: model.family, symbol: model.symbol, title: model.intentTitle, hypothesisOnly: model.intentHypothesisOnly)
                Spacer(minLength: DS.Space.xs)
                if model.validity != .unknown { ValidityMark(model.validity) }
            }
            Text(verbatim: model.title)
                .font(Font.ds.cardTitleSerif).foregroundStyle(Color.ds.labelPrimary)
                .lineLimit(2).fixedSize(horizontal: false, vertical: true)
            summary
            // The health line, in the shared words: always text beside the mark, never colour alone.
            DSHealthLabel(phrase: model.healthPhrase, title: model.healthTitle, tooltip: model.healthTooltip)
                .font(Font.ds.caption).foregroundStyle(.dsSecondary).lineLimit(1)
            pills
            Spacer(minLength: 0)
            Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline)
            HStack {
                meta
                Spacer(minLength: DS.Space.xs)
                quickLookButton
            }
        }
        .dsCardSurface(topRule: model.family.tint, isSelected: isSelected, isHovering: isHovering)
    }

    /// The meta line; a card too narrow for all of it drops the length rather than truncating mid-word.
    @ViewBuilder private var meta: some View {
        if let compact = model.compactMeta, compact != model.meta {
            ViewThatFits(in: .horizontal) {
                Text(verbatim: model.meta).lineLimit(1).fixedSize(horizontal: true, vertical: false)
                Text(verbatim: compact).lineLimit(1)
            }
            .font(Font.ds.caption).foregroundStyle(.dsTertiary)
        } else {
            Text(verbatim: model.meta).font(Font.ds.caption).foregroundStyle(.dsTertiary).lineLimit(1)
        }
    }

    @ViewBuilder private var summary: some View {
        if model.summaryLines > 0 {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Text(verbatim: model.summary)
                    .font(Font.ds.callout).foregroundStyle(.dsSecondary)
                    .lineLimit(model.summaryLines).fixedSize(horizontal: false, vertical: true)
                if let source = model.summarySource {
                    DSHypothesisMark(model: source.model, promptVersion: source.promptVersion, date: source.date)
                }
            }
        }
    }

    @ViewBuilder private var pills: some View {
        if model.authority != .current || !model.relationships.isEmpty {
            FlowLayout {
                DSAuthorityBadge(model.authority, inferred: model.authorityInferred, compact: true)
                ForEach(model.relationships, id: \.self) { DSPill($0, variant: .outline, compact: true) }
            }
        }
    }

    @ViewBuilder private var quickLookButton: some View {
        if let quickLook {
            let label = CompositeText.string("card.quickLook", "Quick Look")
            Button(action: quickLook) {
                Image(systemName: "eye").font(Font.ds.caption).foregroundStyle(.dsSecondary)
                    .frame(width: DS.Metric.hitArea, height: DS.Metric.hitArea)
            }
            .buttonStyle(.plain)
            .help(label)
            .accessibilityLabel(label)
            .accessibilityInputLabels([label])
            .opacity(isHovering ? 1 : 0)
        }
    }

    func forcing(hover: Bool = false, focus: Bool? = nil) -> KnowledgeCard {
        var copy = self
        copy.forcedHover = hover
        copy.forcedFocus = focus
        return copy
    }
}
