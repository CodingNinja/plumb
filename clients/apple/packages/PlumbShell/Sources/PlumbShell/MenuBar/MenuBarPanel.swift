import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// The menu bar extra's window content (APP_DESIGN 4.10), 340 wide: header with the Watching toggle, Today's opening
/// sentence (pp-14) with the top items under it, one row per repository, the focused repository's stats and the footer buttons. System `.window` chrome;
/// the data sits in a solid `bg.raised` well (5.2). Nothing animates. Like Apple's status panels it has a gear menu
/// with Settings and Quit (qa-09). Search arrives with M7c and is absent here; so is Add a repository, which is shown
/// but off until `addRepository` is given (qa-12).
public struct MenuBarPanel: View {
    private let model: MenuBarModel
    private let opening: MenuBarOpening
    private let close: @MainActor () -> Void
    private let addRepository: (@MainActor () -> Void)?

    @FocusState private var focused: Bool
    @Environment(\.openSettings) private var openSettings

    /// `addRepository` is the host's Add Repository action (qa-12 builds it); until it is given the panel shows the
    /// button off and says why.
    public init(
        model: MenuBarModel, opening: MenuBarOpening, close: @escaping @MainActor () -> Void = {},
        addRepository: (@MainActor () -> Void)? = nil
    ) {
        self.model = model
        self.opening = opening
        self.close = close
        self.addRepository = addRepository
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
            VStack(alignment: .leading, spacing: 0) {
                content
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
            .padding(.horizontal, DS.Space.s)
            footer
        }
        .frame(width: 340)
        .transaction { $0.animation = nil }
        .focusable()
        .focused($focused)
        .focusEffectDisabled()
        .onKeyPress(.upArrow) { model.moveSelection(-1); return .handled }
        .onKeyPress(.downArrow) { model.moveSelection(1); return .handled }
        .onKeyPress(.return) { act(model.openSelected(using: opening)); return .handled }
        .onKeyPress(.rightArrow) { act(model.openSelectedTopItem(using: opening)); return .handled }
        .onExitCommand { close() }
        .task { model.start() }
        .onDisappear { model.stop() }
        .onAppear { focused = true }
        .onChange(of: model.selectedItemID) { _, _ in announceSelection() }
        .onChange(of: model.selectedRowID) { _, _ in announceSelection() }
    }

    /// The arrow keys move a highlight VoiceOver can't see, so it is read out as it moves.
    private func announceSelection() {
        if let id = model.selectedItemID, let item = model.briefing.items.first(where: { $0.id == id }) {
            AccessibilityNotification.Announcement(item.label).post()
        } else if let id = model.selectedRowID, let row = model.rows.first(where: { $0.id == id }) {
            AccessibilityNotification.Announcement(String(localized: row.accessibilityLabel)).post()
        }
    }

    private func showSettings() {
        close()
        NSApp.activate()
        openSettings()
    }

    private func act(_ opened: Bool) {
        if opened { close() }
    }

    private func go(_ route: MenuBarRoute) {
        opening(route)
        close()
    }

    // MARK: Header and footer

    private var header: some View {
        HStack(spacing: DS.Space.s) {
            Text(ShellText.menuBar("menubar.title")).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            Spacer(minLength: DS.Space.s)
            if !model.isEmpty {
                Toggle(isOn: Binding(
                    get: { !model.isWatchingPaused },
                    set: { _ in Task { await model.toggleWatching() } }
                )) {
                    Text(ShellText.menuBar("menubar.watching")).font(.ds.caption)
                }
                .toggleStyle(.switch)
                .controlSize(.mini)
                .help(model.isWatchingPaused ? ShellTooltip.watchingResume : ShellTooltip.watchingPause)
            }
            gearMenu
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
    }

    /// Settings, pause or resume, and Quit: what Apple's status panels keep behind a gear.
    private var gearMenu: some View {
        Menu {
            Button { showSettings() } label: { Text(ShellText.menuBar("menubar.settings")) }
            if !model.isEmpty {
                Button { Task { await model.toggleWatching() } } label: {
                    Text(ShellText.menuBar(model.isWatchingPaused ? "menubar.watching.resume" : "menubar.watching.pause"))
                }
            }
            Divider()
            Button { NSApp.terminate(nil) } label: { Text(ShellText.menuBar("menubar.quit")) }
        } label: {
            Image(systemName: "gearshape").font(.ds.caption)
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .fixedSize()
        .help(Text(ShellText.menuBar("menubar.more.help")))
        .accessibilityLabel(Text(ShellText.menuBar("menubar.more")))
    }

    private var footer: some View {
        HStack {
            Button { go(.today(.all)) } label: {
                HStack(spacing: DS.Space.xsPlus) {
                    Text(ShellText.menuBar("menubar.open_today"))
                    Text(verbatim: "\u{2318}1").font(.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                        .accessibilityHidden(true)
                }
            }
            .keyboardShortcut("1", modifiers: .command)
            .help(Text(ShellText.menuBar("menubar.open_today.help")))
            Spacer(minLength: DS.Space.s)
            Button { go(.app) } label: { Text(ShellText.menuBar("menubar.open_plumb")) }
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
    }

    // MARK: Content

    @ViewBuilder private var content: some View {
        if model.isEmpty {
            emptyContent
        } else if model.isWatchingPaused {
            pausedContent
        } else {
            briefingView
            Divider()
            rowsList
            if let stats = model.stats {
                Divider()
                statsView(stats)
            }
        }
        if model.watchingError != nil {
            Text(ShellText.menuBar("menubar.watching.error"))
                .font(.ds.caption).foregroundStyle(Color.ds.signalUrgent)
                .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.xsPlus)
        }
    }

    /// No repositories: say so, and offer the way out. Add a repository is off until the host provides it (qa-12).
    private var emptyContent: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(ShellText.menuBar("menubar.empty")).font(.ds.body).foregroundStyle(Color.ds.labelPrimary)
            Text(ShellText.menuBar("menubar.empty.message")).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                .fixedSize(horizontal: false, vertical: true)
            Button { addRepository?(); close() } label: { Text(ShellText.menuBar("menubar.add_repository")) }
                .disabled(addRepository == nil)
                .help(Text(ShellText.menuBar(addRepository == nil ? "menubar.add_repository.unbuilt" : "menubar.add_repository.help")))
        }
        .padding(DS.Space.m)
    }

    /// Today's opening sentence, then the top items. VoiceOver reads the sentence before anything else. A one-second
    /// tick lets the offline wording follow the connection's quiet period; it changes nothing else.
    private var briefingView: some View {
        TimelineView(.periodic(from: .now, by: 1)) { _ in
            briefingContent
        }
    }

    /// Why the panel can't say what needs a look: the connection is down or a subscription ended. Nil otherwise.
    private var offline: Bool {
        if model.subscriptionError != nil { return true }
        guard let presentation = model.connection?.presentation else { return false }
        return presentation == .offline || presentation == .stopped
    }

    private var briefingContent: some View {
        let briefing = model.briefing
        let offline = offline
        return VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(offline ? ShellText.states("state.offline.title") : briefing.opening)
                .font(.ds.title2).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
                .accessibilitySortPriority(10)
                .padding(.horizontal, DS.Space.m).padding(.top, DS.Space.s).padding(.bottom, DS.Space.xs)
            if offline {
                Text(ShellText.menuBar("menubar.offline.message")).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, DS.Space.m).padding(.bottom, DS.Space.xs)
                reconnectControl
            } else if let note = briefing.note {
                Text(note).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, DS.Space.m).padding(.bottom, DS.Space.xs)
            }
            ForEach(briefing.items) { item in
                MenuBarItemRow(item: item, selected: model.selectedItemID == item.id) {
                    go(.item(repoID: item.repoID, itemID: item.itemID))
                }
            }
            if let more = briefing.moreLine {
                Text(more).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.xs)
            }
            if let new = briefing.newLine {
                Text(new).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.xs)
            }
            if briefing.phase == .failed, !offline {
                Button { model.retryBriefing() } label: { Text(ShellText.menuBar("menubar.try_again")) }
                    .padding(.horizontal, DS.Space.m).padding(.bottom, DS.Space.xsPlus)
            }
        }
        .padding(.bottom, DS.Space.xsPlus)
        .accessibilityElement(children: .contain)
    }

    /// Reconnect Now (the app's own reconnect), a quiet spinner while it tries, or Try Again when only a
    /// subscription ended.
    @ViewBuilder private var reconnectControl: some View {
        if let connection = model.connection, connection.isBusy {
            HStack(spacing: DS.Space.xsPlus) {
                ProgressView().controlSize(.small)
                Text(ShellText.menuBar("menubar.offline.trying")).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
            .padding(.horizontal, DS.Space.m).padding(.bottom, DS.Space.xsPlus)
        } else if let connection = model.connection, connection.canReconnect {
            Button { connection.reconnectNow() } label: { Text(ShellText.states("state.offline.reconnect")) }
                .help(Text(ShellText.states("state.offline.reconnect.help")))
                .padding(.horizontal, DS.Space.m).padding(.bottom, DS.Space.xsPlus)
        } else if model.subscriptionError != nil {
            Button { model.start() } label: { Text(ShellText.menuBar("menubar.try_again")) }
                .padding(.horizontal, DS.Space.m).padding(.bottom, DS.Space.xsPlus)
        }
    }

    private var pausedContent: some View {
        HStack {
            Text(ShellText.menuBar("menubar.paused")).font(.ds.body)
            Spacer(minLength: DS.Space.s)
            Button { Task { await model.setWatching(paused: false) } } label: {
                Text(ShellText.menuBar("menubar.resume"))
            }
        }
        .padding(DS.Space.m)
    }

    private var rowsList: some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(model.rows) { row in
                MenuBarRowView(
                    row: row, selected: model.selectedRowID == row.id,
                    openToday: { go(.today(.repo(id: row.id))) },
                    setPaused: { paused in Task { await model.setWatching(paused: paused, repoID: row.id) } }
                )
            }
        }
        .padding(.vertical, DS.Space.xs)
    }

    private func statsView(_ stats: MenuBarStatsText) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            Text(stats.counts).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            if let status = stats.status {
                Text(status).font(.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.s)
    }
}

/// One repository row: dot, name, state word, count; the live session line.
struct MenuBarRowView: View {
    let row: MenuBarRepoRow
    let selected: Bool
    let openToday: () -> Void
    let setPaused: (Bool) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            if row.lostAccess {
                HStack(spacing: DS.Space.s) {
                    HealthDot(health: row.health)
                    Text(ShellText.menuBar("menubar.lost_access \(row.name)")).font(.ds.body)
                }
                Text(ShellText.menuBar("menubar.lost_access.message")).font(.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.leading, DS.Space.lPlus)
                if row.localRoot != nil {
                    Button { MenuBarFinder.reveal(row.localRoot) } label: {
                        Text(ShellText.menuBar("menubar.lost_access.show"))
                    }
                    .controlSize(.small)
                    .padding(.leading, DS.Space.lPlus)
                    .help(Text(ShellText.menuBar("menubar.lost_access.show.help")))
                    .accessibilityLabel(Text(ShellText.menuBar("menubar.lost_access.show.label \(row.name)")))
                }
            } else {
                Button(action: openToday) {
                    HStack(spacing: DS.Space.s) {
                        HealthDot(health: row.health, phrase: row.phrase)
                        Text(verbatim: row.name).font(.ds.body)
                        Spacer(minLength: DS.Space.xs)
                        Text(HealthWords.repoWord(word: row.stateWord, phrase: row.phrase, needs: row.needsYouCount))
                            .font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                        if row.needsYouCount > 0, row.phrase != .needsALook {
                            Text(row.needsYouCount, format: .number)
                                .font(.ds.caption).monospacedDigit().foregroundStyle(Color.ds.labelSecondary)
                        }
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help(Text(row.phrase?.tooltip ?? row.stateWord))
                if let live = row.liveLine {
                    Text(live).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary).padding(.leading, DS.Space.lPlus)
                }
            }
        }
        .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.xsPlus)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(MenuBarSelection(selected: selected))
        .accessibilityAddTraits(selected ? .isSelected : [])
        .contextMenu {
            if !row.lostAccess {
                if row.isPaused {
                    Button { setPaused(false) } label: { Text(ShellText.menuBar("menubar.watching.resume_repo")) }
                } else {
                    Button { setPaused(true) } label: { Text(ShellText.menuBar("menubar.watching.pause_repo")) }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(row.accessibilityLabel))
    }
}

/// One of Today's top items: the claim, where it is, and a quiet arrow. It opens the item in the main window.
struct MenuBarItemRow: View {
    let item: MenuBarBriefing.Item
    let selected: Bool
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            HStack(spacing: DS.Space.s) {
                VStack(alignment: .leading, spacing: 1) {
                    Text(verbatim: item.title).font(.ds.body).lineLimit(2)
                    Text(item.isResolved ? String(localized: ShellText.menuBar("menubar.item.resolved")) : item.place).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
                }
                Spacer(minLength: DS.Space.xs)
                Image(systemName: "chevron.right").font(.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                    .accessibilityHidden(true)
            }
            .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.xsPlus)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(MenuBarSelection(selected: selected))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(item.isResolved)
        .opacity(item.isResolved ? 0.5 : 1)
        .help(Text(ShellText.menuBar(item.isResolved ? "menubar.item.resolved.help" : "menubar.item.help")))
        .accessibilityLabel(Text(verbatim: item.isResolved
            ? String(localized: ShellText.menuBar("menubar.item.resolved.label \(item.label)")) : item.label))
        .accessibilityHint(Text(item.isResolved ? "" : String(localized: ShellText.menuBar("menubar.item.hint"))))
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

/// The row the arrow keys are on: a soft highlight in the system accent colour, as a list row in a Mac menu has.
/// Colour is not the only cue: VoiceOver reads the row as selected and announces it when the selection moves.
struct MenuBarSelection: View {
    let selected: Bool

    var body: some View {
        if selected {
            Color.accentColor.opacity(0.18)
        } else {
            Color.clear
        }
    }
}

/// Shows a repository's folder in Finder. When the folder is gone (a disk that isn't plugged in) it shows the
/// nearest folder that is there, so the person can see what is missing.
@MainActor
enum MenuBarFinder {
    static func reveal(_ path: String?) {
        guard let path else { return }
        var url = URL(fileURLWithPath: path)
        while !FileManager.default.fileExists(atPath: url.path), url.pathComponents.count > 1 {
            url.deleteLastPathComponent()
        }
        NSWorkspace.shared.activateFileViewerSelecting([url])
    }
}
