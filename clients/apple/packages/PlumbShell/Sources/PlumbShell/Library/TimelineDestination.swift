import AppKit
import PlumbClient
import SwiftUI

/// The Timeline screen (APP_DESIGN 4.5.12, no Change Report yet): the working tree first, then day groups of
/// commits, each with the documents it touched. Return and a double-click open the document in the reader. M7c
/// replaces this view with the full screen (spine, filters, Change Report).
struct TimelineDestination: View {
    let model: TimelineModel
    let documentOpening: DocumentOpening?
    let now: Date
    var calendar: Calendar = .current
    @State private var selection: Set<String> = []
    @State private var preview: URL?
    /// The Change Report sheet that is open, if any (APP_DESIGN 4.5.12).
    @State private var reporting: ChangeReportModel?
    /// The Compare Versions sheet that is open, if any.
    @State private var comparing: ChangeReportModel?
    /// Said when a commit is opened and none of its changes is a document that is still there (TML-01).
    @State private var notice: LocalizedStringResource?
    /// How many earlier pages the end of the list has asked for since it last came into view (TML-02): a long history is
    /// read a screenful at a time, never in one run.
    @State private var autoPages = 0
    @Environment(\.repositoryLocalRoot) private var localRoot
    @Environment(\.wordRegister) private var register

    private static let autoPageLimit = 3

    var body: some View {
        switch model.phase {
        case .loading:
            LibraryLoadingView()
        case let .failed(error):
            LibraryFailureView(error: error) { model.retry() }
        case .ready:
            let sections = model.sections(calendar: calendar)
            if sections.isEmpty, !model.hasMore {
                VStack(spacing: 0) {
                    TimelineStateBanner(model: model)
                    LibraryEmptyView(title: Self.emptyTitle(model), symbolName: "clock.arrow.circlepath")
                }
            } else {
                list(sections)
            }
        }
    }

    /// "Nothing yet" says why: still reading, or only the recent history has been read.
    private static func emptyTitle(_ model: TimelineModel) -> LocalizedStringResource {
        if case .reading = model.historyNotice { return TimelineStatesText.resource("ts.empty.reading") }
        if let status = model.history.status, !status.complete { return TimelineStatesText.resource("ts.empty.partial") }
        return ShellText.library("library.timeline.empty")
    }

    private func list(_ sections: [TimelineSection]) -> some View {
        List(selection: $selection) {
            ForEach(sections) { section in
                Section {
                    ForEach(section.lines) { line in
                        VStack(alignment: .leading, spacing: 0) {
                            TimelineLineRow(line: line)
                            // The selected document change: "What changed and why", written on this Mac (m89-15).
                            if selection == [line.id], case let .doc(entryID, change) = line,
                               let commit = model.entries.first(where: { $0.entryID == entryID })?.commit?.oid {
                                AIChangeExplanationSlot(
                                    repoID: model.scope.repoID, docUID: change.docUID, commit: commit,
                                    insets: EdgeInsets(top: 6, leading: 50, bottom: 4, trailing: 0)
                                )
                            }
                        }
                        .draggableFile(file(of: line))
                    }
                } header: {
                    TimelineSectionHeader(section: section, now: now, calendar: calendar)
                }
            }
            if model.hasMore || model.moreFailure != nil {
                loadMore
            } else if model.history.isKnown {
                HistoryEdgeLine(model: model.history)
                    .padding(.vertical, 6)
            }
        }
        .contextMenu(forSelectionType: String.self) { ids in
            TimelineContextMenu(lines: lines(ids, in: sections), actions: actions(in: sections))
        } primaryAction: { ids in
            open(ids, in: sections, at: nil)
        }
        .onKeyPress(.return, phases: .down) { press in
            // ⌘↩ and ⌥↩; a plain Return is the list's own primary action.
            guard !selection.isEmpty else { return .ignored }
            if press.modifiers.contains(.option) {
                open(selection, in: sections, at: .init(.newWindow))
            } else if press.modifiers.contains(.command) {
                open(selection, in: sections, at: .init(.newTab, inBackground: false))
            } else {
                return .ignored
            }
            return .handled
        }
        .quickLooks($preview) { selection.count == 1 ? lines(selection, in: sections).first.flatMap(file(of:)) : nil }
        .copiesLink(of: selection.count == 1 ? lines(selection, in: sections).first.flatMap(link(of:)) : nil)
        .onChange(of: selection) { notice = nil }
        .sheet(item: $reporting) { report in
            ChangeReportView(
                model: report,
                review: documentOpening.map { opening in
                    { docUID in
                        opening(DocumentOpening.Request(repoID: model.scope.repoID, docUID: docUID, path: ""))
                    }
                },
                close: { reporting = nil }
            )
            .overlay(alignment: .bottom) {
                Button {
                    reporting = nil
                    comparing = ChangeReportModel(request: report.request, scope: model.scope, backend: model.backend)
                } label: { Text(VersionCompareText.resource("vc.button.fromReport")) }
                    .help(VersionCompareText.plain("vc.button.fromReport.help"))
                    .padding(.bottom, 12)
            }
        }
        .sheet(item: $comparing) { compare in
            VersionCompareView(model: compare, close: { comparing = nil })
        }
        .accessibilityLabel(Text(ShellText.library("library.timeline.list.a11y")))
        // "What the marks mean" (ui-02): a quiet row above the list, nothing at all when hidden.
        .safeAreaInset(edge: .top, spacing: 0) {
            VStack(spacing: 0) {
                TimelineStateBanner(model: model)
                MarkKeyBar(hasOwnRow: true)
            }
        }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if let notice {
                Text(notice)
                    .font(.callout).foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 20).padding(.vertical, 8)
                    .background(.bar)
                    .accessibilityAddTraits(.updatesFrequently)
            }
        }
    }

    private var loadMore: some View {
        HStack {
            if let failure = model.moreFailure {
                Text(failure.copy).foregroundStyle(.secondary)
            }
            Button { Task { await model.loadMore() } } label: {
                Text(ShellText.library(model.moreFailure == nil ? "library.timeline.load_more" : "library.timeline.try_again"))
            }
            .disabled(model.isLoadingMore)
        }
        .onAppear { autoPages = 0 }
        // Reaching the end of the list asks for the next page by itself, a few pages at a time while the end stays in view.
        .task(id: model.entries.count) {
            if model.moreFailure == nil, autoPages < Self.autoPageLimit {
                autoPages += 1
                await model.loadMore()
            }
        }
    }

    // MARK: Lines

    private func lines(_ ids: Set<String>, in sections: [TimelineSection]) -> [TimelineLine] {
        guard !ids.isEmpty else { return [] }
        return sections.flatMap(\.lines).filter { ids.contains($0.id) }
    }

    /// The document a line stands for (its own, or an entry's first one that still exists), nil for a commit with none.
    private func change(of line: TimelineLine) -> TimelineDocChange? {
        switch line {
        case let .doc(_, change): change.change == .deleted ? nil : change
        case let .entry(entry): entry.docs.first { $0.change != .deleted }
        }
    }

    private func file(of line: TimelineLine) -> URL? {
        LocalFiles.url(root: localRoot, path: change(of: line)?.path)
    }

    private func link(of line: TimelineLine) -> PlumbLink? {
        guard case .doc = line, let change = change(of: line) else { return nil }
        return PlumbLink(target: .document(repoID: model.scope.repoID, docUID: change.docUID, anchor: nil))
    }

    private func actions(in sections: [TimelineSection]) -> TimelineActions {
        TimelineActions(
            canOpen: documentOpening != nil,
            hasDocument: { change(of: $0) != nil },
            open: { lines, placement in open(Set(lines.map(\.id)), in: sections, at: placement) },
            quickLook: localRoot == nil ? nil : { line in preview = file(of: line) },
            reveal: localRoot == nil ? nil : { line in if let url = file(of: line) { LocalFiles.reveal(url) } },
            link: link(of:),
            changeReport: { line in
                guard let request = reportRequest(for: line) else { return nil }
                return { reporting = ChangeReportModel(request: request, scope: model.scope, backend: model.backend) }
            },
            compare: { line in
                guard let request = reportRequest(for: line) else { return nil }
                return { comparing = ChangeReportModel(request: request, scope: model.scope, backend: model.backend) }
            },
            copyForAITitle: CommandText.copyForAI(register: register)
        )
    }

    /// A document line of a commit, compared with the commit before it; nil for the working tree and for commit lines.
    private func reportRequest(for line: TimelineLine) -> ChangeReportRequest? {
        guard case let .doc(entryID, change) = line, change.change != .deleted, change.change != .added,
              let commit = model.entries.first(where: { $0.entryID == entryID })?.commit
        else { return nil }
        return ChangeReportRequest(
            repoID: model.scope.repoID, docUID: change.docUID, path: change.path,
            fromCommit: commit.oid + "^", toCommit: commit.oid, subject: commit.subject
        )
    }

    private func open(_ ids: Set<String>, in sections: [TimelineSection], at placement: DocumentOpening.Placement?) {
        guard let documentOpening else { return }
        let chosen = lines(ids, in: sections)
        var opened = false
        for line in chosen {
            guard let request = model.openRequest(for: line) else { continue }
            opened = true
            if let placement { documentOpening.open(request, at: placement) } else { documentOpening(request) }
        }
        if !chosen.isEmpty, !opened {
            let message = ShellText.library("library.timeline.noDocuments")
            notice = message
            AccessibilityNotification.Announcement(String(localized: message)).post()
        } else {
            notice = nil
        }
    }
}

enum TimelineStatesText {
    static func resource(_ key: String) -> LocalizedStringResource {
        ShellText.resource(String.LocalizationValue(key), table: "TimelineStates")
    }

    static func plain(_ key: String) -> String { String(localized: resource(key)) }
}

/// A quiet row above the day list that says what is happening to the history (StateMatrix S-6): reading, a shallow
/// copy, or a problem git reported. The list below keeps working.
struct TimelineStateBanner: View {
    let model: TimelineModel

    var body: some View {
        if let notice = model.historyNotice {
            VStack(alignment: .leading, spacing: 6) {
                switch notice {
                case let .reading(done, total):
                    HStack(spacing: 8) {
                        ProgressView().controlSize(.small)
                        Text(Self.readingText(done: done, total: total))
                    }
                case let .shallow(since):
                    Text(TimelineStatesText.plain("ts.shallow").replacingOccurrences(
                        of: "%@", with: since.formatted(date: .long, time: .omitted)))
                    Button { copyToPasteboard("git fetch --unshallow") } label: {
                        Text(TimelineStatesText.resource("ts.shallow.how"))
                    }
                    .help(TimelineStatesText.plain("ts.shallow.how.help"))
                case let .gitError(message):
                    Text(TimelineStatesText.plain("ts.gitError").replacingOccurrences(of: "%@", with: message))
                    Text(TimelineStatesText.resource("ts.gitError.next")).foregroundStyle(.secondary)
                    HStack {
                        Button { copyToPasteboard("git fsck") } label: { Text(TimelineStatesText.resource("ts.gitError.copy")) }
                            .help(TimelineStatesText.plain("ts.gitError.copy.help"))
                        Button { model.retry() } label: { Text(TimelineStatesText.resource("ts.gitError.retry")) }
                            .help(TimelineStatesText.plain("ts.gitError.retry.help"))
                    }
                }
            }
            .font(.callout)
            .foregroundStyle(.primary)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20).padding(.vertical, 8)
            .background(.bar)
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.updatesFrequently)
        }
    }

    private static func readingText(done: Int, total: Int) -> String {
        if done == 0 && total == 0 { return TimelineStatesText.plain("ts.starting") }
        if total > 0 {
            return String(format: TimelineStatesText.plain("ts.reading"), done, total)
        }
        return String(format: TimelineStatesText.plain("ts.readingNoTotal"), done)
    }
}

struct TimelineSectionHeader: View {
    let section: TimelineSection
    let now: Date
    let calendar: Calendar

    var body: some View {
        switch section.kind {
        case .workingTree:
            Text(ShellText.library("library.timeline.working_tree"))
        case let .day(date):
            switch section.relative(now: now, calendar: calendar) {
            case .today: Text(ShellText.library("library.timeline.today"))
            case .yesterday: Text(ShellText.library("library.timeline.yesterday"))
            case nil: Text(date, format: .dateTime.weekday(.wide).day().month(.abbreviated))
            }
        }
    }
}

/// What the Timeline's menu can do with a line, given what the host has (a reader, a checkout on this Mac).
struct TimelineActions {
    var canOpen: Bool
    var hasDocument: (TimelineLine) -> Bool
    var open: ([TimelineLine], DocumentOpening.Placement?) -> Void
    /// Nil without a local checkout.
    var quickLook: ((TimelineLine) -> Void)?
    var reveal: ((TimelineLine) -> Void)?
    var link: (TimelineLine) -> PlumbLink?
    /// What opens the Change Report of a line, or nil when the line has none (commits and the working tree).
    var changeReport: (TimelineLine) -> (() -> Void)? = { _ in nil }
    /// What opens Compare Versions for a line, or nil when the line has no earlier version.
    var compare: (TimelineLine) -> (() -> Void)? = { _ in nil }
    var copyForAITitle: String
}

/// The right-click menu of a Timeline row: Open, Open in New Tab, Open in New Window, Quick Look, Show in Finder, then the
/// copies (a document's path and link; a commit's id, message and a note for an assistant).
struct TimelineContextMenu: View {
    let lines: [TimelineLine]
    let actions: TimelineActions

    var body: some View {
        if !lines.isEmpty {
            if actions.canOpen {
                Button { actions.open(lines, nil) } label: { Text(ShellText.window("window.open.open")) }
                Button { actions.open(lines, .init(.newTab)) } label: { Text(ShellText.window("window.open.newTab")) }
                Button { actions.open(lines, .init(.newWindow)) } label: { Text(ShellText.window("window.open.newWindow")) }
                Divider()
            }
            if lines.count == 1, let line = lines.first {
                if actions.hasDocument(line) {
                    if let quickLook = actions.quickLook {
                        Button { quickLook(line) } label: { Text(ShellText.library("library.documents.menu.quickLook")) }
                    }
                    if let reveal = actions.reveal {
                        Button { reveal(line) } label: { Text(ShellText.library("library.documents.menu.showInFinder")) }
                    }
                }
                switch line {
                case let .doc(_, change):
                    if let report = actions.changeReport(line) {
                        Button { report() } label: { Text(ChangeReportText.resource("cr.menu.show")) }
                            .help(ChangeReportText.plain("cr.menu.show.help"))
                        if let compare = actions.compare(line) {
                            Button { compare() } label: { Text(VersionCompareText.resource("vc.menu")) }
                                .help(VersionCompareText.plain("vc.menu.help"))
                        }
                        Divider()
                    }
                    Button { copyToPasteboard(change.path) } label: { Text(ShellText.library("library.documents.menu.copyPath")) }
                    CopyLinkMenuItem(link: actions.link(line))
                case let .entry(entry):
                    if let commit = entry.commit {
                        Button { copyToPasteboard(commit.oid) } label: { Text(ShellText.library("library.menu.copyCommitID")) }
                        Button { copyToPasteboard(commit.subject) } label: { Text(ShellText.library("library.menu.copyCommitMessage")) }
                        Divider()
                        Button { copyToPasteboard(TimelineWords.brief(entry, commit: commit)) } label: { Text(verbatim: actions.copyForAITitle) }
                    }
                }
            }
        }
    }
}

enum TimelineWords {
    /// What kind of entry a line is, in words: "Commit", "Branch merged"; a kind this version does not know is spelled out
    /// from its name, never shown as the raw key (TML-03).
    static func kind(_ raw: String) -> String {
        switch raw {
        case "commit": String(localized: ShellText.library("library.timeline.kind.commit"))
        case "working_tree": String(localized: ShellText.library("library.timeline.kind.working_tree"))
        case "branch_merged": String(localized: ShellText.library("library.timeline.kind.branch_merged"))
        default: raw.replacingOccurrences(of: "_", with: " ").prefix(1).uppercased() + raw.replacingOccurrences(of: "_", with: " ").dropFirst()
        }
    }

    /// A commit as a few lines an assistant can read: what it was, who made it and which documents it changed.
    static func brief(_ entry: TimelineEntry, commit: TimelineCommit) -> String {
        var lines = [commit.subject, "\(String(commit.oid.prefix(12))) · \(commit.author.name)"]
        for doc in entry.docs { lines.append("\(String(localized: TimelineLineRow.label(doc.change))): \(doc.path)") }
        return lines.joined(separator: "\n")
    }

    /// One sentence for VoiceOver: "Commit: Fix the intro, Ada, 14:20" or "Added: docs/a.md".
    static func spoken(_ line: TimelineLine) -> String {
        switch line {
        case let .entry(entry):
            let time = entry.at.formatted(.dateTime.hour().minute())
            guard let commit = entry.commit else { return "\(kind(entry.kind)), \(time)" }
            return "\(kind(entry.kind)): \(commit.subject), \(commit.author.name), \(time)"
        case let .doc(_, change):
            var text = "\(String(localized: TimelineLineRow.label(change.change)).localizedCapitalized): \(change.path)"
            if let from = change.renamedFrom { text += ", " + String(localized: ShellText.library("library.timeline.renamed_from \(from)")) }
            return text
        }
    }
}

/// One line: an entry (a commit, or any kind a newer daemon adds, shown generically per S54) or a document it
/// touched. VoiceOver reads each as one sentence.
struct TimelineLineRow: View {
    let line: TimelineLine

    var body: some View {
        Group {
            switch line {
            case let .entry(entry):
                HStack(spacing: 8) {
                    Image(systemName: Self.symbol(entry.kind)).foregroundStyle(.secondary).frame(width: 18)
                        .help(entry.kind == "commit" ? ShellTooltip.timelineCommit : ShellTooltip.timelineOther)
                    Text(entry.at, format: .dateTime.hour().minute()).monospacedDigit().foregroundStyle(.secondary)
                    Text(verbatim: entry.commit?.subject ?? TimelineWords.kind(entry.kind)).fontWeight(.medium).lineLimit(1)
                    Spacer(minLength: 8)
                    if let commit = entry.commit {
                        Text(verbatim: commit.author.name).foregroundStyle(.secondary)
                        Text(verbatim: String(commit.oid.prefix(7))).monospaced().foregroundStyle(.tertiary)
                    }
                }
            case let .doc(_, change):
                HStack(spacing: 8) {
                    Image(systemName: Self.symbol(change: change.change)).foregroundStyle(.secondary).frame(width: 18)
                    Text(verbatim: change.path).lineLimit(1)
                    Text(Self.label(change.change)).foregroundStyle(.secondary)
                    if let from = change.renamedFrom {
                        Text(ShellText.library("library.timeline.renamed_from \(from)")).foregroundStyle(.secondary)
                    }
                }
                .padding(.leading, 24)
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: TimelineWords.spoken(line)))
    }

    static func symbol(_ kind: String) -> String {
        kind == "commit" ? "smallcircle.filled.circle" : "circle.dashed"
    }

    static func symbol(change: CommitChange) -> String {
        switch change {
        case .added: "plus"
        case .modified: "pencil"
        case .renamed: "arrow.right"
        case .deleted: "minus"
        default: "doc"
        }
    }

    static func label(_ change: CommitChange) -> LocalizedStringResource {
        switch change {
        case .added: ShellText.library("library.change.added")
        case .modified: ShellText.library("library.change.modified")
        case .renamed: ShellText.library("library.change.renamed")
        case .deleted: ShellText.library("library.change.deleted")
        default: ShellText.library("library.change.other \(change.rawValue)")
        }
    }
}
