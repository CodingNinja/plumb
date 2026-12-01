import SwiftUI

/// The inspector's sections in their fixed order for documents (APP_DESIGN §5.7.13).
public enum InspectorSectionKind: String, CaseIterable, Sendable, Hashable {
    case freshness, authority, claims, findings, references, implementation, history, provenance, branches, aiAnalysis

    public var title: String {
        switch self {
        case .freshness: PanelText.string("inspector.freshness", "Health")
        case .authority: PanelText.string("inspector.authority", "Authority")
        case .claims: PanelText.string("inspector.claims", "Claims")
        case .findings: PanelText.string("inspector.findings", "Findings")
        case .references: PanelText.string("inspector.references", "References")
        case .implementation: PanelText.string("inspector.implementation", "Implementation")
        case .history: PanelText.string("inspector.history", "History")
        case .provenance: PanelText.string("inspector.provenance", "Provenance")
        case .branches: PanelText.string("inspector.branches", "Branches")
        case .aiAnalysis: PanelText.string("inspector.aiAnalysis", "AI analysis")
        }
    }

    /// The title when the person's profile names the Findings page differently ("Things to check"). The caller passes
    /// the page's name from the app's one table of page names (PlumbShell's `PageNames`), so this package keeps no copy
    /// of it; every other section is named as `title`. nil is the developer name.
    public func title(findingsPageName: String?) -> String {
        if self == .findings, let findingsPageName { return findingsPageName }
        return title
    }
}

/// An inspector section: a 28pt header (disclosure, `title3`, trailing count, optional accessory) over its content.
/// The disclosure animates with `DS.Motion.standard`, and with Reduce Motion it is the opacity crossfade.
public struct InspectorSection<Accessory: View, Content: View>: View {
    public static var headerHeight: CGFloat { 28 }

    @Environment(\.dsAppearance) private var appearance
    @Environment(\.motionPolicy) private var motion
    @State private var ownExpansion: Bool
    private let boundExpansion: Binding<Bool>?
    private let title: String
    private let count: Int?
    private let accessory: Accessory
    private let content: Content

    /// Owns its expansion, starting as `initiallyExpanded`.
    public init(
        _ title: String,
        count: Int? = nil,
        initiallyExpanded: Bool = true,
        @ViewBuilder accessory: () -> Accessory,
        @ViewBuilder content: () -> Content
    ) {
        self.title = title
        self.count = count
        _ownExpansion = State(initialValue: initiallyExpanded)
        boundExpansion = nil
        self.accessory = accessory()
        self.content = content()
    }

    /// Expansion kept by the caller (restored per document).
    public init(
        _ title: String,
        count: Int? = nil,
        isExpanded: Binding<Bool>,
        @ViewBuilder accessory: () -> Accessory,
        @ViewBuilder content: () -> Content
    ) {
        self.title = title
        self.count = count
        _ownExpansion = State(initialValue: isExpanded.wrappedValue)
        boundExpansion = isExpanded
        self.accessory = accessory()
        self.content = content()
    }

    private var expanded: Bool { boundExpansion?.wrappedValue ?? ownExpansion }

    private func toggle() {
        if let boundExpansion {
            boundExpansion.wrappedValue.toggle()
        } else {
            ownExpansion.toggle()
        }
    }

    /// "1 item", "3 items": the VoiceOver value of the header (plural from the catalog, DS-10).
    static func countValue(_ count: Int) -> String {
        String(localized: "inspector.countValue \(count)", table: "Panels", bundle: .module)
    }

    /// Rotation of the disclosure chevron: pointing right when closed, down when open.
    static func chevronDegrees(expanded: Bool) -> Double {
        expanded ? 90 : 0
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
            if expanded {
                VStack(alignment: .leading, spacing: DS.Space.xs) { content }
                    .padding(.leading, DS.Space.l)
                    .padding(.bottom, DS.Space.s)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .transition(motion.transition(.opacity.combined(with: .move(edge: .top))))
            }
        }
        .clipped()
        .dsAnimation(DS.Motion.standard, value: expanded)
    }

    private var header: some View {
        HStack(spacing: DS.Space.xs) {
            Button(action: toggle) {
                HStack(spacing: DS.Space.xs) {
                    Image(systemName: "chevron.right")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(.dsTertiary)
                        .rotationEffect(.degrees(Self.chevronDegrees(expanded: expanded)))
                        .frame(width: DS.Space.l)
                    Text(verbatim: title)
                        .font(Font.ds.title3)
                        .foregroundStyle(Color.ds.labelPrimary)
                    Spacer(minLength: DS.Space.xs)
                    if let count {
                        Text(verbatim: "\(count)")
                            .font(Font.ds.caption)
                            .monospacedDigit()
                            .foregroundStyle(.dsTertiary)
                    }
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(title)
            .accessibilityValue(count.map { Self.countValue($0) } ?? "")
            .accessibilityHint(expanded
                ? PanelText.string("inspector.collapse", "Collapses the section")
                : PanelText.string("inspector.expand", "Expands the section"))
            .accessibilityAddTraits(.isHeader)
            accessory
        }
        .frame(height: Self.headerHeight)
    }
}

public extension InspectorSection where Accessory == EmptyView {
    init(_ title: String, count: Int? = nil, initiallyExpanded: Bool = true, @ViewBuilder content: () -> Content) {
        self.init(title, count: count, initiallyExpanded: initiallyExpanded, accessory: { EmptyView() }, content: content)
    }

    init(_ title: String, count: Int? = nil, isExpanded: Binding<Bool>, @ViewBuilder content: () -> Content) {
        self.init(title, count: count, isExpanded: isExpanded, accessory: { EmptyView() }, content: content)
    }
}

public extension InspectorSection {
    /// The section of a kind, titled by the fixed vocabulary.
    init(
        _ kind: InspectorSectionKind,
        count: Int? = nil,
        initiallyExpanded: Bool = true,
        @ViewBuilder accessory: () -> Accessory,
        @ViewBuilder content: () -> Content
    ) {
        self.init(kind.title, count: count, initiallyExpanded: initiallyExpanded, accessory: accessory, content: content)
    }
}

/// A key/value row of an inspector section: the key in `caption`, tertiary, in a 92pt column; the value in `callout`.
public struct InspectorRow<Value: View>: View {
    public static var keyColumn: CGFloat { 92 }

    private let key: String
    private let value: Value

    public init(_ key: String, @ViewBuilder value: () -> Value) {
        self.key = key
        self.value = value()
    }

    public var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Text(verbatim: key)
                .font(Font.ds.caption)
                .foregroundStyle(.dsTertiary)
                .frame(width: Self.keyColumn, alignment: .leading)
            value
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelPrimary)
                // The value takes the width that is left and wraps inside it (never past the inspector's edge).
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .accessibilityElement(children: .combine)
    }
}

public extension InspectorRow where Value == Text {
    init(_ key: String, _ value: String) {
        self.init(key) { Text(verbatim: value) }
    }
}
