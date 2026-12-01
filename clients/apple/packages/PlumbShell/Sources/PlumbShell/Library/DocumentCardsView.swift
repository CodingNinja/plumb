import PlumbClient
import PlumbDesign
import SwiftUI

/// The Cards view of Documents (APP_DESIGN 4.5.8): knowledge cards in an adaptive grid, in sections with pinned,
/// collapsible headers. The arrow keys move between cards across sections, Return and ⌘↩ and ⌥↩ open, Space previews.
struct DocumentCardsView: View {
    let groups: [DocumentGroup]
    let showsHeaders: Bool
    let summaryLines: Int
    let presenter: DocumentCardPresenter
    @Binding var selection: Set<String>
    /// The ids of collapsed sections (stored per window by the screen).
    @Binding var collapsed: Set<String>
    let actions: DocumentActions
    /// The repository the cards are in: each card's AI one-liner (m89-15) is asked for there. Nil: no one-liners.
    var repoID: String?

    @FocusState private var focus: String?
    @State private var columns = 3
    /// Each card's text, worked out once per row (not on every redraw of the grid).
    @State private var models = DocumentCardModels()

    private static let spacing: CGFloat = DS.Space.l

    private var grid: [GridItem] {
        [GridItem(.adaptive(minimum: 240, maximum: 320), spacing: Self.spacing, alignment: .top)]
    }

    /// The sections whose cards are showing: the arrow keys skip a collapsed one.
    private var navigable: [DocumentGroup] {
        showsHeaders ? groups.filter { !collapsed.contains($0.id) } : groups
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVGrid(columns: grid, alignment: .leading, spacing: Self.spacing, pinnedViews: [.sectionHeaders]) {
                    ForEach(groups) { group in
                        if showsHeaders {
                            Section {
                                if !collapsed.contains(group.id) { cards(group) }
                            } header: {
                                DocumentSectionHeader(group: group, isExpanded: !collapsed.contains(group.id)) { toggle(group.id) }
                            }
                        } else {
                            cards(group)
                        }
                    }
                }
                .padding(.horizontal, Self.spacing)
                .padding(.vertical, showsHeaders ? 0 : Self.spacing)
                .padding(.bottom, Self.spacing)
            }
            .background(Color.ds.bgContent)
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width in
                columns = DocumentCardNavigation.columns(width: width - 2 * Self.spacing, minimum: 240, spacing: Self.spacing)
            }
            .onKeyPress(keys: [.leftArrow, .rightArrow, .upArrow, .downArrow], phases: [.down, .repeat]) { press in
                guard press.modifiers.isDisjoint(with: [.command, .option, .control]) else { return .ignored }
                let direction: DocumentCardNavigation.Direction = switch press.key {
                case .leftArrow: .left
                case .rightArrow: .right
                case .upArrow: .up
                default: .down
                }
                let current = focus ?? selection.first
                guard let next = DocumentCardNavigation.move(from: current, direction, in: navigable, columns: columns) else { return .handled }
                select(next)
                proxy.scrollTo(next)
                return .handled
            }
            .onKeyPress(.space, phases: .down) { _ in
                guard let id = focus ?? selection.first, let quickLook = actions.quickLook else { return .ignored }
                quickLook(id)
                return .handled
            }
            .modifier(DocumentOpenKeys(selection: selection, actions: actions, handlesPlainReturn: true))
            .onChange(of: focus) { _, id in
                if let id, selection != [id] { selection = [id] }
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Text(ShellText.library("library.documents.grid.a11y")))
        }
    }

    private func toggle(_ id: String) {
        if collapsed.contains(id) { collapsed.remove(id) } else { collapsed.insert(id) }
    }

    private func select(_ id: String) {
        selection = [id]
        focus = id
    }

    @ViewBuilder private func cards(_ group: DocumentGroup) -> some View {
        ForEach(group.rows) { row in
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                card(row)
                // Under the card, only once written: a hypothesis with its tag and Why? (quiet otherwise).
                AIDocSummarySlot(repoID: repoID, docUID: row.docUID).padding(.horizontal, DS.Space.xs)
            }
        }
    }

    private func card(_ row: WireDocumentRow) -> some View {
        let isSelected = selection.contains(row.docUID)
        return KnowledgeCard(
            models.model(for: row, summaryLines: summaryLines, presenter: presenter),
            isSelected: isSelected && focus != row.docUID,
            quickLook: actions.quickLook.map { quickLook in { quickLook(row.docUID) } }
        )
        .focused($focus, equals: row.docUID)
        .contentShape(Rectangle())
        .onTapGesture(count: 2) {
            if actions.canOpen { actions.open([row.docUID], nil) }
        }
        .onTapGesture { select(row.docUID) }
        .contextMenu { DocumentContextMenu(ids: [row.docUID], actions: actions) }
        .draggableFile(actions.fileURL(row.docUID))
        .help(row.path)
        .id(row.docUID)
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
        .accessibilityHint(Text(ShellText.library("library.documents.card.hint")))
        .accessibilityAction(named: Text(ShellText.window("window.open.open"))) {
            if actions.canOpen { actions.open([row.docUID], nil) }
        }
        .accessibilityAction(named: Text(ShellText.window("window.open.newTab"))) {
            if actions.canOpen { actions.open([row.docUID], .init(.newTab)) }
        }
    }
}

/// The cards' models, made when a card first scrolls into view and kept while its row is unchanged, so a redraw (a
/// selection, a resize) does no string work. A changed row, or a changed "Summary lines" setting, makes a new one.
@MainActor
final class DocumentCardModels {
    private var cache: [String: (row: WireDocumentRow, lines: Int, model: KnowledgeCardModel)] = [:]
    private static let limit = 2_000

    func model(for row: WireDocumentRow, summaryLines: Int, presenter: DocumentCardPresenter) -> KnowledgeCardModel {
        if let hit = cache[row.docUID], hit.lines == summaryLines, hit.row == row { return hit.model }
        if cache.count >= Self.limit { cache.removeAll(keepingCapacity: true) }
        let model = presenter.model(for: row, summaryLines: summaryLines)
        cache[row.docUID] = (row, summaryLines, model)
        return model
    }
}

/// A section's pinned header: a disclosure triangle, the group's name and how many documents it holds, with one line
/// under the name saying what belongs in the group. Click or Space collapses it; sentence case, system type.
struct DocumentSectionHeader: View {
    let group: DocumentGroup
    let isExpanded: Bool
    let toggle: () -> Void

    var body: some View {
        Button(action: toggle) {
            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    Image(systemName: "chevron.right")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.secondary)
                        .rotationEffect(.degrees(isExpanded ? 90 : 0))
                        .frame(width: 12)
                    Text(verbatim: group.title).font(.headline)
                    Text(group.count, format: .number)
                        .font(.subheadline.monospacedDigit())
                        .foregroundStyle(.secondary)
                    Spacer(minLength: 0)
                }
                if !group.subtitle.isEmpty {
                    // Lines up with the title, under the triangle's width plus its gap.
                    Text(verbatim: group.subtitle)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.leading, 12 + DS.Space.s)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.top, DS.Space.m)
        .padding(.bottom, DS.Space.s)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.ds.bgContent)
        .accessibilityLabel(Text(verbatim: spoken))
        .accessibilityValue(Text(ShellText.library(isExpanded ? "library.documents.group.expanded" : "library.documents.group.collapsed")))
        .accessibilityAddTraits(.isHeader)
    }

    /// "Architecture, 9 documents. How the parts of the project fit together..."
    private var spoken: String {
        let head = "\(group.title), \(String(localized: ShellText.window("window.count.documents \(group.count)")))"
        return group.subtitle.isEmpty ? head : "\(head). \(group.subtitle)"
    }
}
