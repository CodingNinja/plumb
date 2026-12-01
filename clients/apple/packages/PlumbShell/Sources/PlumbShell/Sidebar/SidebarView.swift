import PlumbClient
import PlumbDesign
import SwiftUI

/// The sidebar (APP_DESIGN 4.4): repository switcher header, Today, three labelled sections, saved Findings
/// filters and the index footer, in the system sidebar `List` with no custom background and no glass pills (5.2).
/// In "All repositories" it collapses to Today and the repository list with state words.
public struct SidebarView: View {
    private let model: SidebarModel
    /// The inline activity panel's current height, so the rows can scroll clear of it (it floats; it is not an inset).
    @State private var inlineHeight: CGFloat = 0

    public init(model: SidebarModel) {
        self.model = model
    }

    public var body: some View {
        List(selection: selection) {
            // The switcher is the list's first row, not a top safe-area inset. On macOS 26 the sidebar column runs under the
            // window buttons and toolbar, and the list (not the inset) is what knows where that strip ends: an inset
            // can land in the title bar over the window buttons. As a row it always starts below them.
            SidebarHeader(model: model)
                .listRowInsets(EdgeInsets())
                .listRowSeparator(.hidden)
                .listRowBackground(model.isNonDefaultScope ? Color.accentColor.opacity(0.08) : Color.clear)
                .selectionDisabled()
            if model.isAllRepositories {
                allRepositoriesRows
            } else {
                standardRows
            }
        }
        .listStyle(.sidebar)
        .navigationSplitViewColumnWidth(min: SidebarMetrics.minWidth, ideal: SidebarMetrics.idealWidth, max: SidebarMetrics.maxWidth)
        .symbolRenderingMode(.hierarchical)
        // A big run's stages grow out of the footer (b2-32) at their natural height, but as an overlay above it, never
        // as part of the safe-area inset: an inset that changed height re-laid out the whole window and shifted it
        // (lead-126). Only the list's own scroll margin follows the panel, so the rows can still scroll clear of it.
        .contentMargins(.bottom, inlineHeight, for: .scrollContent)
        .overlay(alignment: .bottom) { SidebarInlineActivity(model: model, height: $inlineHeight) }
        .safeAreaInset(edge: .bottom, spacing: 0) { SidebarFooterView(model: model) }
        .task { model.start() }
        .onDisappear { model.stop() }
        .focusedSceneValue(\.indexingActivity, model.activity)
    }

    /// The highlighted row, and what a click or an arrow key on a row does: open the page, or (in "All repositories")
    /// open the repository, the way Finder's and Mail's sidebars act on selection.
    private var selection: Binding<SidebarSelection?> {
        Binding(
            get: { .page(model.selection) },
            set: {
                switch $0 {
                case let .page(destination)?: model.select(destination)
                case let .repo(id)?: model.selectRepo(.repo(id: id))
                case nil: break
                }
            }
        )
    }

    private func pageRow(_ row: SidebarRow) -> some View {
        SidebarRowView(row: row, isSelected: model.selection == row.destination).tag(SidebarSelection.page(row.destination))
    }

    @ViewBuilder private var standardRows: some View {
        if let today = model.todayRow {
            pageRow(today)
        }
        ForEach(model.groups) { group in
            // The system's own section header: it adapts to the sidebar material and, as in Finder, can be collapsed.
            Section(group.section.title) {
                ForEach(group.rows) { row in pageRow(row) }
            }
        }
    }

    @ViewBuilder private var allRepositoriesRows: some View {
        if let today = model.todayRow {
            pageRow(today)
        }
        Section(ShellText.sidebar("sidebar.repos.header")) {
            ForEach(model.switcherRepos) { repo in
                SidebarRepoRow(repo: repo).tag(SidebarSelection.repo(repo.id))
            }
        }
    }
}

/// One repository in the "All repositories" list: a real, selectable list row (arrow keys, Return and a click all open
/// it), with its health mark, its state in words and its count of items needing a look. Secondary text is the system's
/// `.secondary`, so it turns white on the selected row.
struct SidebarRepoRow: View {
    let repo: SidebarRepo

    var body: some View {
        HStack(spacing: DS.Space.s) {
            HealthDot(health: repo.health, phrase: repo.phrase)
            Text(verbatim: repo.name).font(.ds.body).lineLimit(1).truncationMode(.tail)
            Spacer(minLength: DS.Space.xs)
            Text(HealthWords.repoWord(word: repo.stateWord, phrase: repo.phrase, needs: repo.needsYouCount))
                .font(.ds.caption).foregroundStyle(.secondary)
            if repo.needsYouCount > 0, repo.phrase != .needsALook {
                Text(repo.needsYouCount, format: .number)
                    .font(.ds.caption).monospacedDigit().foregroundStyle(.secondary)
            }
        }
        .help(repo.tooltip)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(repo.accessibilityLabel))
        .accessibilityHint(Text(repo.phrase?.help ?? repo.stateHelp))
    }
}

/// The sidebar column's widths. The default (ideal) width fits the longest English row label with its badge, and the
/// pseudo-localised 140% expansion of it (APP_DESIGN 8.10), without truncating; narrower than that, labels truncate
/// at the tail like Finder's and a tooltip carries the full label.
enum SidebarMetrics {
    static let minWidth: CGFloat = 220
    static let idealWidth: CGFloat = 260
    static let maxWidth: CGFloat = 400
}

/// One row: the lens's title with the destination's symbol, and its accessory. Counts never animate. A count is the
/// system's standard sidebar badge (secondary text, trailing, digit-grouped); a row with nothing to say has none.
struct SidebarRowView: View {
    let row: SidebarRow
    /// True for the row the window shows, so VoiceOver says "selected" as it does for Mail's mailboxes.
    var isSelected = false

    var body: some View {
        Group {
            switch row.accessory {
            case let .badge(count), let .count(count):
                label.badge(Text(count, format: .number))
            case let .warning(count):
                label.badge(warningBadge(count))
            case .live:
                HStack {
                    label
                    Spacer(minLength: 4)
                    HStack(spacing: 4) {
                        Image(systemName: "circle.fill").font(.ds.badge).imageScale(.small).foregroundStyle(Color.ds.signalOk)
                        Text(ShellText.sidebar("sidebar.live")).font(.ds.caption).foregroundStyle(.secondary)
                    }
                }
            case .none:
                label
            }
        }
        .disabled(!row.isAvailable)
        .transaction { $0.animation = nil }
        // No flattening: the list supplies the row's role, and its selected state is added here (SB-01).
        .accessibilityLabel(Text(row.accessibilityLabel))
        .accessibilityHint(Text(verbatim: hint))
        .accessibilityAddTraits(isSelected ? .isSelected : [])
        .help(tooltip)
    }

    /// The title never wraps; when the column is dragged too narrow it truncates at the tail and the tooltip has it all.
    private var label: some View {
        Label { Text(row.title).font(.ds.body).lineLimit(1).truncationMode(.tail) } icon: {
            Image(systemName: row.destination.symbolName)
        }
    }

    /// The warning glyph and the count as one badge, so it lines up with every other badge.
    private func warningBadge(_ count: Int) -> Text {
        Text("\(Image(systemName: "exclamationmark.triangle")) \(count, format: .number)")
    }

    /// The VoiceOver hint: what the count counts, then the row's ⌘ number; empty for a row with neither.
    var hint: String {
        var parts: [String] = []
        if let explanation = row.explanation { parts.append(String(localized: explanation)) }
        if let number = row.shortcutNumber { parts.append(String(localized: ShellText.sidebar("sidebar.a11y.shortcut \(number)"))) }
        return parts.joined(separator: ". ")
    }

    /// The full title, what its count counts, and the ⌘ number of the row when it has one.
    private var tooltip: Text {
        // The row's spoken label carries the count ("Documents, 152"); the explanation says what it counts, so the badge
        // never stands alone.
        let title = String(localized: row.accessibilityLabel)
        let counted = row.explanation.map { "\n" + String(localized: $0) } ?? ""
        return Text(verbatim: (row.shortcutNumber.map { "\(title)  ⌘\($0)" } ?? title) + counted)
    }
}

/// The state mark of a repository. With a shared health phrase it is that phrase's symbol and colour (each phrase has
/// its own shape, so it reads without colour); paused, lost access and unknown keep the dot (`ShellRepoHealth` gives
/// the tint; a value this build does not know is neutral). The state word always sits beside it.
struct HealthDot: View {
    let health: RepoHealth
    var phrase: HealthPhrase?

    var body: some View {
        let presentation = ShellRepoHealth(health)
        Group {
            if let phrase {
                Image(systemName: phrase.symbol).foregroundStyle(phrase.tint)
            } else {
                Image(systemName: presentation == .paused || presentation == .unknown ? "circle" : "circle.fill")
                    .foregroundStyle(presentation.tint)
            }
        }
        .font(.ds.badge).imageScale(.small)
        .accessibilityHidden(true)
    }
}

extension SidebarRepo {
    /// What the state means and what to do, for paused, lost access, missing and empty (the other states have their
    /// phrase's own explanation).
    var stateHelp: LocalizedStringResource {
        switch versionIssue {
        case .needsRebuild: return ShellText.sidebar("sidebar.state.needs_rebuild.help")
        case .newerVersion: return ShellText.sidebar("sidebar.state.newer_version.help")
        case nil: break
        }
        return switch ShellRepoHealth(health) {
        case .paused: ShellText.sidebar("sidebar.state.paused.help")
        case .lostAccess: ShellText.sidebar("sidebar.state.lost_access.help")
        default: ShellText.sidebar("sidebar.state.other.help")
        }
    }

    /// The row's tooltip: the repository, then its state and what it means.
    var tooltip: LocalizedStringResource {
        ShellText.sidebar("sidebar.repo.tooltip \(name) \(String(localized: phrase?.tooltip ?? stateHelp))")
    }
}

/// The repository switcher: current repository (or "All repositories") with its state dot, a check mark on the one
/// shown, and "Add a Repository…" at the bottom; for a non-default scope the accent tint at 8% with
/// `arrow.triangle.branch` and the scope name.
struct SidebarHeader: View {
    let model: SidebarModel
    @Environment(\.dsAppearance) private var appearance

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(spacing: DS.Space.xsPlus) {
                if let repo = current {
                    HealthDot(health: repo.health, phrase: repo.phrase).help(Text(repo.phrase?.tooltip ?? repo.stateHelp))
                }
                switcher
                if model.currentRepo != nil {
                    pageButton
                }
                if appearance.differentiateWithoutColor, let word = current?.stateWord {
                    Text(word).font(.ds.caption).foregroundStyle(.secondary)
                }
            }
            if let name = model.scopeName {
                Label { Text(verbatim: name).font(.ds.caption) } icon: { Image(systemName: "arrow.triangle.branch") }
                    .foregroundStyle(.secondary)
                    .help(Text(ShellText.sidebar("sidebar.scope.help")))
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(Text(ShellText.sidebar("sidebar.a11y.scope \(name)")))
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, DS.Space.s)
        .padding(.horizontal, DS.Space.s)
    }

    private var current: SidebarRepo? {
        model.currentRepo.flatMap { repo in model.switcherRepos.first { $0.id == repo.repoID } }
    }

    private var chosen: Binding<RepoSelection> {
        Binding(get: { model.repoSelection }, set: { model.selectRepo($0) })
    }

    /// The menu's label carries no dot: a menu flattens its label to the label colour, and the dot is the state.
    /// The repositories are one single-choice group (a check mark on the one shown), then Add a Repository…
    private var switcher: some View {
        Menu {
            Picker(selection: chosen) {
                ForEach(model.switcherRepos) { repo in
                    Text(ShellText.sidebar("sidebar.switcher.item \(repo.name) \(String(localized: repo.stateWord))"))
                        .tag(RepoSelection.repo(id: repo.id))
                }
                Text(ShellText.sidebar("sidebar.switcher.all")).tag(RepoSelection.all)
            } label: {
                Text(ShellText.sidebar("sidebar.repos.header"))
            }
            .pickerStyle(.inline)
            .labelsHidden()
            Divider()
            Button(ShellText.sidebar("sidebar.switcher.add")) { model.addRepository() }
                .disabled(model.addRepositoryAction == nil)
        } label: {
            if let repo = model.currentRepo {
                Text(verbatim: repo.name).font(.ds.title3)
            } else {
                Text(ShellText.sidebar("sidebar.switcher.all")).font(.ds.title3)
            }
        }
        .menuStyle(.borderlessButton)
        .fixedSize()
        .help(Text(ShellText.sidebar("sidebar.switcher.help")))
        .accessibilityLabel(switcherLabel)
    }

    /// Opens the Repository page (Go > Repository, ⇧⌘U): the repository's briefing, quality and connected tools.
    private var pageButton: some View {
        Button { model.select(.repository) } label: {
            Image(systemName: SidebarDestination.repository.symbolName)
        }
        .buttonStyle(.borderless)
        .foregroundStyle(.secondary)
        .help(Text(RepositoryPageText.string("repository.header.button.help")))
        .accessibilityLabel(Text(RepositoryPageText.string("repository.header.button.a11y \(model.currentRepo?.name ?? "")")))
    }

    private var switcherLabel: Text {
        if let repo = model.currentRepo {
            Text(ShellText.sidebar("sidebar.a11y.switcher \(repo.name)"))
        } else {
            Text(ShellText.sidebar("sidebar.a11y.switcher_all"))
        }
    }
}

/// The footer: a static caption with a determinate thin bar, only while indexing; "Watching paused" when paused;
/// the connection's state (a calm offline note with a countdown and Reconnect Now) when the shell is not connected. It is the list's bottom safe-area inset (rows scroll
/// and stop above it) on the system bar material with a hairline on top, so a row under it never shows through the
/// text; it is one compact line and a thin bar. The whole footer is one button that opens the indexing activity log
/// popover (b2-22, b2-32); a big run grows the stages inline above it, with a small list glyph at its trailing edge as the affordance; when there is no footer (idle),
/// an empty anchor at the bottom edge carries the popover for Window > Indexing Activity.
/// The inline stages of a big run (b2-32): they grow out of the footer at their natural height, floating over the
/// bottom of the list, and report their height so the list keeps its rows scrollable above them.
struct SidebarInlineActivity: View {
    let model: SidebarModel
    @Binding var height: CGFloat

    @Environment(\.motionPolicy) private var motionPolicy

    var body: some View {
        VStack(spacing: 0) {
            if shown {
                IndexActivityInlinePanel(model: model.activity)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(.bar)
                    .overlay(alignment: .top) { Divider() }
                    .transition(motionPolicy.reduces ? .identity : .move(edge: .bottom).combined(with: .opacity))
            }
        }
        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height = $0 }
        .animation(motionPolicy.reduces ? nil : .smooth(duration: 0.35), value: shown)
    }

    /// Shown only while connected and indexing a big run; the offline footer keeps its own note.
    private var shown: Bool {
        guard !model.connection.isOffline, model.footer != .offline else { return false }
        // The stored, observable flags the panel is earned by; not a build of every section on each body pass (b2-39).
        return model.activity.inlineLatched && model.activity.phase == .loaded && !model.activity.isDisconnected
    }
}

struct SidebarFooterView: View {
    let model: SidebarModel

    @Environment(\.motionPolicy) private var motionPolicy
    var body: some View {
        content
            .popover(isPresented: presented, arrowEdge: .trailing) { IndexActivityPopover(model: model.activity) }
    }

    private var presented: Binding<Bool> {
        Binding(get: { model.activity.isPresented }, set: { model.activity.isPresented = $0 })
    }

    /// What a click on the footer does (and Space with it focused): show or hide the activity popover.
    func openActivity() { model.activity.toggle() }

    @ViewBuilder private var content: some View {
        switch model.footer {
        case .none:
            Color.clear.frame(height: 0).allowsHitTesting(false).accessibilityHidden(true)
        case let .indexing(done, total):
            let counts = (done.formatted(), total.formatted())
            indexingFooter(
                caption: ShellText.sidebar("sidebar.footer.indexing \(counts.0) \(counts.1)"),
                label: ShellText.sidebar("sidebar.a11y.footer_indexing \(counts.0) \(counts.1)")
            ) {
                ProgressView(value: Double(min(done, total)), total: Double(max(total, 1)))
            }
        case let .checking(done, total):
            indexingFooter(
                caption: ShellText.sidebar("sidebar.footer.checking"),
                label: ShellText.sidebar("sidebar.a11y.footer_checking \(Int(Double(done) / Double(max(total, 1)) * 100))")
            ) {
                ProgressView(value: Double(min(done, total)), total: Double(max(total, 1)))
            }
        case .indexingUnknown:
            indexingFooter(
                caption: ShellText.sidebar("sidebar.footer.indexing_unknown"),
                label: ShellText.sidebar("sidebar.a11y.footer_indexing_unknown")
            ) {
                ProgressView()
            }
        case .watchingPaused:
            let caption = ShellText.sidebar("sidebar.footer.paused")
            footerButton(label: caption) { captionRow(caption) }
        case .offline:
            // Not the activity button: the daemon that would answer it is out of reach, and Reconnect Now is a button too.
            ConnectionFooterContent(connection: model.connection)
                .footerFrame()
        }
    }
}

extension SidebarFooterView {
    /// The indexing footer: a static caption (never animated counts, 1368), the activity glyph, and a thin bar;
    /// `bar` is a determinate or an indeterminate ProgressView.
    private func indexingFooter(
        caption: LocalizedStringResource, label: LocalizedStringResource, @ViewBuilder bar: () -> some View
    ) -> some View {
        footerButton(label: label) {
            VStack(alignment: .leading, spacing: 4) {
                captionRow(caption)
                bar()
                    .progressViewStyle(.linear)
                    .controlSize(.small)
            }
        }
    }

    /// The caption and, at the trailing edge, the glyph that says the footer opens the activity.
    private func captionRow(_ caption: LocalizedStringResource) -> some View {
        HStack(spacing: 6) {
            Text(caption)
                .font(.ds.caption)
                .monospacedDigit()
                .lineLimit(1)
                .foregroundStyle(Color.ds.labelSecondary)
            Spacer(minLength: 0)
            Image(systemName: "list.bullet.circle")
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityHidden(true)
        }
    }

    /// One plain button over the whole footer: a click anywhere on it, or Space with it focused, toggles the popover.
    private func footerButton(label: LocalizedStringResource, @ViewBuilder content: () -> some View) -> some View {
        Button(action: openActivity) {
            content()
                .footerFrame()
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(Text(ShellText.sidebar("sidebar.footer.activity_help")))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(label))
        .accessibilityValue(model.indexingPhaseWord.map { Text($0) } ?? Text(""))
        .accessibilityHint(Text(ShellText.sidebar("sidebar.footer.activity_hint")))
    }
}

private extension View {
    func footerFrame() -> some View {
        frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(.bar)
            .overlay(alignment: .top) { Divider() }
            .transaction { $0.animation = nil }
    }
}
