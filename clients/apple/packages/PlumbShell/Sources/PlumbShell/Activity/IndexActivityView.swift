import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// The popover behind the footer's icon (b2-32): the rolled-up activity log, like a small console. Each part of the
/// indexer writes a few lines (one when it starts, one progress line that updates in place, one when it ends) plus the
/// events worth knowing (findings ready, worktrees skipped, paused, resumed). Newest at the bottom, following the end
/// unless the reader scrolled up; the text is selectable and "Copy Log" is in the context menu and on a button. Up to
/// about 420 x 520 pt, like the popovers of Safari's Downloads and Xcode's Report navigator.
public struct IndexActivityPopover: View {
    private let model: IndexActivityModel

    public init(model: IndexActivityModel) {
        self.model = model
    }

    public var body: some View {
        // Times tick once a second (once a minute past an hour) only while a run is shown; with nothing running the
        // clock stops. Nothing else moves (no animation: Reduce Motion safe).
        TimelineView(IndexActivitySchedule(interval: model.popoverTickInterval(now: model.now()))) { _ in
            let now = model.now()
            IndexActivityContent(state: state(now: now), now: now, fileActions: fileActions) { model.refresh() }
        }
    }

    private var fileActions: IndexActivityFileActions? {
        guard model.canPrioritise else { return nil }
        return IndexActivityFileActions(
            state: { model.fileAction(repoID: $0, path: $1) },
            run: { model.prioritise(repoID: $0, path: $1) }
        )
    }

    private func state(now: Date) -> IndexActivityContent.State {
        if model.isDisconnected { return .disconnected }
        switch model.phase {
        case .loading: return .loading
        case .unavailable: return .unavailable
        case .loaded: return .sections(model.sections(now: now))
        }
    }
}

/// What the popover draws, from data alone (the snapshot tests draw it directly with a fixed clock).
struct IndexActivityContent: View {
    enum State: Equatable {
        case loading, unavailable, disconnected
        case sections([IndexActivitySection])
    }

    static let width: CGFloat = 420
    static let maxHeight: CGFloat = 520

    let state: State
    let now: Date
    var fileActions: IndexActivityFileActions?
    var retry: () -> Void = {}

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            switch state {
            case .loading:
                HStack(spacing: 8) {
                    ProgressView().controlSize(.small)
                    Text(ShellText.activity("activity.loading")).font(.ds.body).foregroundStyle(Color.ds.labelSecondary)
                }
                .accessibilityElement(children: .combine)
            case .unavailable:
                message(title: ShellText.activity("activity.unavailable.title"), detail: ShellText.activity("activity.unavailable.detail"))
                Button(action: retry) { Text(ShellText.activity("activity.unavailable.retry")) }
            case .disconnected:
                message(title: ShellText.activity("activity.state.disconnected"), detail: ShellText.activity("activity.disconnected.detail"))
            case let .sections(sections):
                if sections.isEmpty {
                    message(title: ShellText.activity("activity.empty.title"), detail: ShellText.activity("activity.empty.detail"))
                }
                ForEach(sections) { section in
                    IndexActivityLogSection(section: section, now: now, fileActions: fileActions)
                }
            }
        }
        .padding(16)
        .frame(width: Self.width, alignment: .leading)
        .frame(maxHeight: Self.maxHeight, alignment: .top)
    }

    private func message(title: LocalizedStringResource, detail: LocalizedStringResource) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title).font(.ds.bodyEmph)
            Text(detail).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary).fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .combine)
    }
}

/// One repository in the popover: what it is doing in a line, why when it is not simply running, and its log.
struct IndexActivityLogSection: View {
    let section: IndexActivitySection
    let now: Date
    var fileActions: IndexActivityFileActions?

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            header
            IndexActivityLogView(lines: section.log, now: now, repoID: section.id, fileActions: fileActions)
        }
        .accessibilityElement(children: .contain)
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 2) {
            if section.showsName {
                Text(section.name).font(.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
            }
            HStack(alignment: .firstTextBaseline) {
                Text(section.headline).font(.ds.title3)
                Spacer(minLength: 8)
                let elapsed = ElapsedText(section.elapsed, now: now)
                if let total = elapsed.text {
                    Text(total).font(.ds.callout).monospacedDigit().foregroundStyle(Color.ds.labelSecondary)
                        .accessibilityLabel(Text(elapsed.spoken ?? total))
                }
            }
            if let note = section.note {
                Text(note).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary).fixedSize(horizontal: false, vertical: true)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }
}

/// The log: a console of timestamped lines, newest at the bottom. It follows the end while lines arrive, and stops
/// following when the reader scrolls up (it follows again when they scroll back to the end).
struct IndexActivityLogView: View {
    let lines: [IndexActivityLogLine]
    let now: Date
    var repoID = ""
    var fileActions: IndexActivityFileActions?

    @State private var following = true
    @State private var atBottom = true

    private static let rowHeight: CGFloat = 20

    /// A short log is short; a long one scrolls inside this height.
    private var height: CGFloat { min(300, max(72, CGFloat(lines.count) * Self.rowHeight + 16)) }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(ShellText.activity("activity.log.title")).font(.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                    .accessibilityAddTraits(.isHeader)
                Spacer()
                Button(action: copy) { Text(ShellText.activity("activity.log.copy")) }
                    .buttonStyle(.borderless)
                    .font(.ds.caption)
                    .disabled(lines.isEmpty)
            }
            if lines.isEmpty {
                Text(ShellText.activity("activity.log.empty")).font(.ds.callout).foregroundStyle(Color.ds.labelTertiary)
            } else {
                log
            }
        }
    }

    private var log: some View {
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 2) {
                    ForEach(lines) { line in
                        row(line).id(line.id)
                    }
                }
                .padding(8)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .onScrollGeometryChange(for: Bool.self) { geometry in
                geometry.contentOffset.y + geometry.containerSize.height >= geometry.contentSize.height - 12
            } action: { _, isAtBottom in
                atBottom = isAtBottom
            }
            .onScrollPhaseChange { _, phase in
                // The reader let go: follow the end only if that is where they are.
                if phase == .idle { following = atBottom }
            }
            .onChange(of: lines.last) { _, last in
                guard following, let last else { return }
                proxy.scrollTo(last.id, anchor: .bottom)
            }
            .onAppear {
                if let last = lines.last { proxy.scrollTo(last.id, anchor: .bottom) }
            }
        }
        .frame(height: height)
        .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: 6))
        .overlay(RoundedRectangle(cornerRadius: 6).stroke(Color.ds.separator))
        .contextMenu {
            Button(action: copy) { Text(ShellText.activity("activity.log.copy")) }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(ShellText.activity("activity.log.title")))
    }

    private func row(_ line: IndexActivityLogLine) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(line.at, format: .dateTime.hour().minute().second())
                .font(.ds.captionMono).foregroundStyle(Color.ds.labelTertiary)
            VStack(alignment: .leading, spacing: 4) {
                Text(text(of: line)).font(.ds.callout).fixedSize(horizontal: false, vertical: true)
                if let fileActions, let path = IndexUnreadableLine.path(in: line.text) {
                    IndexFileActionButtons(repoID: repoID, path: path, actions: fileActions)
                }
            }
            Spacer(minLength: 0)
        }
        .textSelection(.enabled)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(spokenText(of: line)))
    }

    /// A live line shows the time since it began, ticking: the timer-based line for a step whose total is not known.
    private func text(of line: IndexActivityLogLine) -> String {
        guard line.live else { return line.text }
        return ElapsedText.liveLine(line.text, since: line.at, now: now).visible
    }

    /// The VoiceOver words for the same line: the time spoken as "Running since 23 Oct" or "Running 59 m".
    private func spokenText(of line: IndexActivityLogLine) -> String {
        let time = "\(line.at.formatted(.dateTime.hour().minute().second()))"
        guard line.live else { return "\(time), \(line.text)" }
        return "\(time), \(ElapsedText.liveLine(line.text, since: line.at, now: now).spoken)"
    }

    /// The log as plain text, one line each: "10:03:12  Reading 4,310 files in 3 worktrees…".
    var plainText: String {
        lines.map { line in
            "\(line.at.formatted(.dateTime.hour().minute().second()))  \(text(of: line))"
        }.joined(separator: "\n")
    }

    private func copy() {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(plainText, forType: .string)
    }
}

/// What the buttons under an unreadable file's log line read and do (fp-51b).
struct IndexActivityFileActions {
    let state: (_ repoID: String, _ path: String) -> IndexFileAction?
    let run: (_ repoID: String, _ path: String) -> Void
}

/// [Prioritise] [Try Again] under "docs/BIG.md couldn't be read", and a sentence saying what happened after the click.
struct IndexFileActionButtons: View {
    let repoID: String
    let path: String
    let actions: IndexActivityFileActions

    var body: some View {
        let state = actions.state(repoID, path)
        VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 10) {
                Button { actions.run(repoID, path) } label: { Text(ShellText.activity("activity.file.prioritise")) }
                    .help(Text(ShellText.activity("activity.file.prioritise.help")))
                    .accessibilityHint(Text(ShellText.activity("activity.file.prioritise.help")))
                Button { actions.run(repoID, path) } label: { Text(ShellText.activity("activity.file.retry")) }
                    .help(Text(ShellText.activity("activity.file.retry.help")))
                    .accessibilityHint(Text(ShellText.activity("activity.file.retry.help")))
            }
            .buttonStyle(.borderless)
            .font(.ds.caption)
            .disabled(state == .working)
            if let state {
                Text(message(state)).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
        }
    }

    private func message(_ state: IndexFileAction) -> LocalizedStringResource {
        switch state {
        case .working: ShellText.activity("activity.file.working")
        case let .queued(position): position <= 0
            ? ShellText.activity("activity.file.queued.now")
            : ShellText.activity("activity.file.queued.next \(position)")
        case .failed: ShellText.activity("activity.file.failed")
        }
    }
}

/// The inline panel of a big run (b2-32): the stage checklist in the sidebar footer, with the running stage alive: a
/// spinner, its count and bar, its time ticking, an estimate once steady, "still working" when the count stands still.
/// It floats over the bottom of the sidebar list at its natural height; the list keeps a matching scroll margin.
public struct IndexActivityInlinePanel: View {
    private let model: IndexActivityModel

    public init(model: IndexActivityModel) {
        self.model = model
    }

    public var body: some View { content }

    private var content: some View {
        // Only this small view ticks: nothing above it reads the clock. It stops when nothing is running.
        TimelineView(IndexActivitySchedule(interval: model.inlineTickInterval(now: model.now()))) { _ in
            let now = model.now()
            if let section = model.inlineSection(now: now) {
                IndexActivityStages(stages: section.stages, now: now)
            }
        }
    }
}

/// The checklist: one row per stage.
struct IndexActivityStages: View {
    let stages: [IndexActivityStageRow]
    let now: Date

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(stages) { IndexActivityStageView(row: $0, now: now) }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
    }
}

/// One stage: a glyph that says its state without colour (a spinner while it runs), the title, its time on the right, and
/// while it runs its live count with a determinate bar, an estimate once steady, or "still working" when the count has
/// not moved. A long string drops the time under the title instead of clipping.
struct IndexActivityStageView: View {
    let row: IndexActivityStageRow
    let now: Date

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            glyph.frame(width: 16)
            VStack(alignment: .leading, spacing: 3) {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        title
                        Spacer(minLength: 8)
                        trailing
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        title
                        trailing
                    }
                }
                if let live = row.live {
                    Text(live).font(.ds.caption).monospacedDigit().foregroundStyle(Color.ds.labelSecondary)
                } else if let detail = row.detail, row.glyph == .running {
                    Text(detail).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                }
                if let fraction = row.fraction {
                    ProgressView(value: fraction).progressViewStyle(.linear).controlSize(.small)
                }
                if let still = row.stillWorking {
                    Text(still).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary).fixedSize(horizontal: false, vertical: true)
                } else if let eta = row.eta {
                    Text(eta).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                }
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(row.spoken))
    }

    private var title: some View {
        Text(row.title).font(row.glyph == .running ? .ds.bodyEmph : .ds.body)
            .foregroundStyle(row.glyph == .waiting ? Color.ds.labelSecondary : Color.ds.labelPrimary)
            .fixedSize(horizontal: false, vertical: true)
    }

    @ViewBuilder private var trailing: some View {
        let parts = [row.count, ElapsedText(row.elapsed, now: now).text].compactMap(\.self)
        if !parts.isEmpty {
            Text(parts.joined(separator: " · ")).font(.ds.caption).monospacedDigit().foregroundStyle(Color.ds.labelSecondary)
        }
    }

    @ViewBuilder private var glyph: some View {
        switch row.glyph {
        case .done: Image(systemName: "checkmark.circle.fill").foregroundStyle(Color.ds.signalOk).help(ShellTooltip.activityDone)
        case .running: ProgressView().controlSize(.small).scaleEffect(0.8).help(ShellTooltip.activityRunning)
        case .waiting: Image(systemName: "circle").foregroundStyle(Color.ds.labelTertiary).help(ShellTooltip.activityWaiting)
        case .failed: Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(Color.ds.signalAct).help(ShellTooltip.activityFailed)
        }
    }
}

/// An elapsed time as text: "12 s", "1 m 40 s", or "since 23 Oct" once a run is a day old. `spoken` is the VoiceOver
/// sentence for the same time.
struct ElapsedText {
    let text: String?
    let spoken: String?

    /// A live log line: its text, then the time since it began, as the screen and as VoiceOver read it.
    static func liveLine(_ text: String, since start: Date, now: Date) -> (visible: String, spoken: String) {
        let elapsed = ElapsedText(.since(start), now: now)
        let time = elapsed.text ?? ""
        return ("\(text) · \(time)", "\(text), \(elapsed.spoken ?? time)")
    }

    init(_ elapsed: IndexActivityElapsed, now: Date) {
        switch elapsed {
        case .none:
            text = nil
            spoken = nil
        case let .since(start):
            let running = IndexActivityPresenter.runningTime(since: start, now: now)
            text = running.text
            spoken = running.isDate
                ? String(localized: ShellText.activity("activity.a11y.since \(running.text)"))
                : String(localized: ShellText.activity("activity.a11y.elapsed \(running.text)"))
        case let .fixed(seconds):
            text = IndexActivityPresenter.duration(seconds)
            spoken = nil
        }
    }
}

/// Redraws every `interval` seconds, or never (just once now) when `interval` is nil: used so a view that shows a
/// running time stops ticking when nothing is running.
struct IndexActivitySchedule: TimelineSchedule {
    let interval: TimeInterval?

    func entries(from start: Date, mode: Mode) -> AnySequence<Date> {
        guard let interval else { return AnySequence([start]) }
        return AnySequence(sequence(first: start) { $0.addingTimeInterval(interval) })
    }
}
