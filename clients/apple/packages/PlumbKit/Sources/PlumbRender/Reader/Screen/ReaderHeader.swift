import PlumbClient
import PlumbDesign
import SwiftUI

/// The header over the text (APP_DESIGN 4.5.9): intent tile, the title in New York, the meta line, the lifecycle pill,
/// tags, the sentence (what to know about this page, in words), the authority badge, and the Properties strip. The
/// verification seal and its text are folded into the sentence (pp-10). Frontmatter is never shown raw at the top.
public struct ReaderHeader: View {
    let model: ReaderHeaderModel
    let openSuccessor: (@MainActor (DocRef) -> Void)?
    /// Shows the findings behind the sentence (the inspector's Findings tab); nil where there is no such place.
    let showFindings: (@MainActor () -> Void)?
    /// What the list of statements behind the sentence needs; nil where the header has no session (the sentence is then
    /// plain text).
    let statements: ReaderStatementsContext?
    /// Bumped by a menu item or shortcut to open the list (`ReaderSession.statementsRequest`).
    let statementsRequest: Int
    @State private var showsFrontmatter = false

    public init(
        _ model: ReaderHeaderModel,
        openSuccessor: (@MainActor (DocRef) -> Void)? = nil,
        showFindings: (@MainActor () -> Void)? = nil,
        statements: ReaderStatementsContext? = nil,
        statementsRequest: Int = 0
    ) {
        self.model = model
        self.showFindings = showFindings
        self.openSuccessor = openSuccessor
        self.statements = statements
        self.statementsRequest = statementsRequest
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .top, spacing: DS.Space.m) {
                DSGlyphTile(family: model.intentFamily, symbol: model.intentSymbol, size: .large)
                    .accessibilityLabel(model.intentTitle)
                    .help(model.intentTitle)
                VStack(alignment: .leading, spacing: DS.Space.xxs) {
                    Text(verbatim: model.title)
                        .font(Font.ds.pageTitle)
                        .foregroundStyle(Color.ds.readerText)
                        .textSelection(.enabled)
                        .accessibilityAddTraits(.isHeader)
                    Text(verbatim: model.metaLine)
                        // A path reads in mono; the reader wording is a sentence fragment and reads in the body face.
                        .font(model.locationHelp == nil ? Font.ds.captionMono : Font.ds.caption)
                        .monospacedDigit()
                        .foregroundStyle(Color.ds.labelSecondary)
                        .lineLimit(2)
                        .help(model.locationHelp ?? "")
                        .accessibilityLabel(model.metaLine)
                        .accessibilityHint(model.locationHelp ?? "")
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                authority
            }
            ReaderSentenceView(sentence: model.sentence, statements: statements, showFindings: showFindings, request: statementsRequest)
            if model.lifecycle != nil || !model.tags.isEmpty {
                statusRow
            }
            if model.hasProperties {
                ReaderPropertiesStrip(model: model, isExpanded: $showsFrontmatter)
            }
        }
        .accessibilityElement(children: .contain)
    }

    @ViewBuilder private var authority: some View {
        if let authority = model.authority {
            DSAuthorityBadge(
                authority.value,
                inferred: authority.isInferred,
                successor: authority.successor.map { $0.title ?? $0.path },
                openSuccessor: authority.successor.flatMap { successor in openSuccessor.map { open in { open(successor) } } },
                reason: authority.reason
            )
        }
    }

    private var statusRow: some View {
        HStack(spacing: DS.Space.m) {
            if let lifecycle = model.lifecycle {
                DSPill(
                    lifecycle.title,
                    symbol: ReaderScreenText.lifecycleSymbol(lifecycle.value),
                    variant: lifecycle.isInferred ? .dashed : .outline
                )
            }
            ForEach(model.tags, id: \.self) { tag in
                Text(verbatim: "#\(tag)")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
            Spacer(minLength: DS.Space.m)
        }
    }
}

/// The Properties strip: chips for the properties people look for, and the disclosure into every frontmatter key.
struct ReaderPropertiesStrip: View {
    let model: ReaderHeaderModel
    @Binding var isExpanded: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(spacing: DS.Space.s) {
                ForEach(model.properties) { property in
                    chip(property)
                }
                Spacer(minLength: DS.Space.m)
                disclosure
            }
            if isExpanded {
                ReaderFrontmatterGrid(entries: model.frontmatterEntries, problem: model.frontmatterProblem)
            }
        }
        .dsAnimation(DS.Motion.quick, value: isExpanded)
    }

    private func chip(_ property: ReaderHeaderModel.Property) -> some View {
        HStack(spacing: DS.Space.xs) {
            Text(verbatim: property.key).foregroundStyle(Color.ds.labelTertiary)
            Text(verbatim: property.value).foregroundStyle(Color.ds.labelPrimary)
        }
        .font(Font.ds.caption)
        .lineLimit(1)
        .padding(.horizontal, DS.Space.s)
        .padding(.vertical, DS.Space.xxs)
        .frame(minHeight: 20)
        .background(Capsule().fill(Color.ds.bgSunken))
        .accessibilityElement(children: .combine)
    }

    private var disclosure: some View {
        let count = model.frontmatterCount
        return Button {
            isExpanded.toggle()
        } label: {
            HStack(spacing: DS.Space.xs) {
                Image(systemName: isExpanded ? "chevron.down" : "chevron.right").accessibilityHidden(true)
                Text(verbatim: Self.disclosureTitle(count: count, expanded: isExpanded))
            }
            .font(Font.ds.caption)
            .foregroundStyle(Color.ds.labelSecondary)
        }
        .buttonStyle(.plain)
        .accessibilityValue(Text(verbatim: isExpanded ? ReaderCatalogLabels.expanded : ReaderCatalogLabels.collapsed))
        .accessibilityAddTraits(isExpanded ? [.isSelected] : [])
    }

    static func disclosureTitle(count: Int, expanded: Bool) -> String {
        switch (expanded, count) {
        case (false, 1): String(localized: "reader.frontmatter.show.one", table: "ReaderScreen", bundle: .module)
        case (false, _): String(localized: "reader.frontmatter.show \(count)", table: "ReaderScreen", bundle: .module)
        case (true, 1): String(localized: "reader.frontmatter.hide.one", table: "ReaderScreen", bundle: .module)
        case (true, _): String(localized: "reader.frontmatter.hide \(count)", table: "ReaderScreen", bundle: .module)
        }
    }
}

/// The frontmatter as a key/value grid on `bg.sunken`.
struct ReaderFrontmatterGrid: View {
    let entries: [ReaderHeaderModel.Property]
    let problem: String?

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            if let problem {
                Text(verbatim: problem).font(Font.ds.caption).foregroundStyle(Color.ds.signalAct)
            }
            Grid(alignment: .topLeading, horizontalSpacing: DS.Space.m, verticalSpacing: DS.Space.xs) {
                ForEach(entries) { entry in
                    GridRow {
                        Text(verbatim: entry.key)
                            .font(Font.ds.captionMono)
                            .foregroundStyle(Color.ds.labelTertiary)
                            .gridColumnAlignment(.trailing)
                        Text(verbatim: entry.value)
                            .font(Font.ds.captionMono)
                            .foregroundStyle(Color.ds.labelPrimary)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
            }
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: DS.Radius.s).fill(Color.ds.bgSunken))
    }
}

/// The spoken state of a disclosure (VoiceOver announces "expanded" or "collapsed" after the label).
enum ReaderCatalogLabels {
    static var expanded: String { String(localized: "reader.disclosure.expanded", table: "ReaderScreen", bundle: .module) }
    static var collapsed: String { String(localized: "reader.disclosure.collapsed", table: "ReaderScreen", bundle: .module) }
}
