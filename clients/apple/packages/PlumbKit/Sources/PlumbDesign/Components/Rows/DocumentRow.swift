import SwiftUI

/// The document row (APP_DESIGN §5.7.2): 44pt, or 28pt compact. Glyph tile, title, "path · intent" line, then fixed
/// trailing columns (authority 112, findings 32, freshness 20, age 28). States: default, hover, selected,
/// selectedInactive, uncommitted, unread, superseded, other-branch.
public struct DocumentRow: View {
    @Environment(\.dsAppearance) private var appearance
    @State private var hovering = false
    private let model: DocumentRowModel
    private let selection: DocumentRowSelection
    private let compact: Bool
    private let now: Date
    var forcedHover = false

    /// `now` is the injected clock the age column is computed against.
    public init(_ model: DocumentRowModel, selection: DocumentRowSelection = .none, compact: Bool = false, now: Date) {
        self.model = model
        self.selection = selection
        self.compact = compact
        self.now = now
    }

    enum Column {
        static let authority: CGFloat = 112
        static let finding: CGFloat = 32
        static let freshness: CGFloat = 20
        static let age: CGFloat = 28
    }

    static func height(compact: Bool) -> CGFloat { compact ? DS.Metric.rowCompact : DS.Metric.rowRegular }

    private var isHovering: Bool { hovering || forcedHover }
    private var onAccent: Bool { selection == .active }

    private var background: Color? {
        switch selection {
        case .active: Color.ds.accent
        case .inactive: Color.ds.bgSelectionInactive
        case .none: isHovering ? Color.ds.bgHover : nil
        }
    }

    private var primary: Color {
        if onAccent { return Color.white }
        return model.isSuperseded ? Color.ds.labelSecondary.opacity(0.6) : Color.ds.labelPrimary
    }

    private var secondary: Color { onAccent ? Color.white.opacity(0.8) : Color.ds.labelSecondary }
    private var tertiary: Color { onAccent ? Color.white.opacity(0.7) : Color.ds.labelTertiary }

    public var body: some View {
        HStack(spacing: DS.Space.s) {
            unreadDot
            DSGlyphTile(family: model.family, symbol: model.symbol)
                .background(onAccent ? Color.white.opacity(0.9) : Color.clear, in: RoundedRectangle(cornerRadius: 5))
            VStack(alignment: .leading, spacing: 1) {
                titleView
                if !compact { subtitle }
            }
            Spacer(minLength: DS.Space.s)
            if let branch = model.otherBranch {
                DSPill(branch, symbol: DS.Symbol.Provenance.branch, variant: .outline, compact: true)
            }
            DSAuthorityBadge(model.authority, inferred: model.authorityInferred, compact: true)
                .frame(width: Column.authority, alignment: .trailing)
            findingColumn.frame(width: Column.finding, alignment: .trailing)
            FreshnessDot(model.freshness).frame(width: Column.freshness)
            Text(verbatim: model.modified.map { DocumentAge(from: $0, to: now).compact } ?? "")
                .font(Font.ds.caption).foregroundStyle(tertiary).lineLimit(1)
                .frame(width: Column.age, alignment: .trailing)
        }
        .padding(.horizontal, DS.Space.m)
        .frame(height: Self.height(compact: compact))
        .background {
            if let background {
                RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous).fill(background).padding(.horizontal, DS.Space.xs)
            }
        }
        .contentShape(Rectangle())
        .onHover { hovering = $0 }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(model.spokenLabel(now: now))
        .accessibilityAddTraits(selection == .none ? .isButton : [.isButton, .isSelected])
        .accessibilityInputLabels([model.title])
    }

    private var unreadDot: some View {
        Circle().fill(onAccent ? Color.white : Color.ds.accent)
            .frame(width: 6, height: 6)
            .opacity(model.isUnread ? 1 : 0)
            .frame(width: 6)
    }

    private var titleView: some View {
        Text(verbatim: model.title)
            .font(model.isUnread ? Font.ds.body.weight(.semibold) : Font.ds.body)
            .strikethrough(model.isSuperseded)
            .foregroundStyle(primary)
            .lineLimit(1)
    }

    private var subtitle: some View {
        HStack(spacing: DS.Space.xsPlus) {
            Text(verbatim: "\(model.path) · \(model.intentTitle)")
                .lineLimit(1).truncationMode(.middle)
            if model.isUncommitted {
                Circle().fill(onAccent ? Color.white : Color.ds.accent).frame(width: 6, height: 6)
                Text(verbatim: CompositeText.string("row.modified", "Modified")).fixedSize()
            }
            if appearance.differentiateWithoutColor {
                Text(verbatim: statusWords).fixedSize()
            }
        }
        .font(Font.ds.caption)
        .foregroundStyle(secondary)
    }

    /// Without colour, the compact status glyphs gain their words (APP_DESIGN §5.11).
    private var statusWords: String {
        var words: [String] = []
        if model.freshness != .unknown, model.freshness != .exempt { words.append(model.freshness.word) }
        if model.findingCount > 0 { words.append((model.topSeverity ?? .info).word) }
        return words.isEmpty ? "" : "· " + words.joined(separator: ", ")
    }

    @ViewBuilder private var findingColumn: some View {
        if model.findingCount > 0 {
            HStack(spacing: DS.Space.xxs) {
                FindingDot(model.topSeverity ?? .info)
                Text(verbatim: "\(model.findingCount)").font(Font.ds.caption.monospacedDigit()).foregroundStyle(secondary)
            }
        }
    }

    /// The same row drawn as if the pointer were over it (snapshots and previews).
    func forcingHover(_ on: Bool = true) -> DocumentRow {
        var copy = self
        copy.forcedHover = on
        return copy
    }
}
