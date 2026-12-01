import Foundation
import Observation
import PlumbClient
import SwiftUI

/// How far back Plumb has read one repository's history, and the one click that reads further (indexing-limits.md
/// 4.2, 4.3, 7). Used by the Timeline's end row and the Repositories pane's History row. Nothing deepens by itself:
/// only `deepen` starts a read, and progress is followed on `index.progress`, never polled.
@MainActor
@Observable
public final class HistoryEdgeModel {
    public internal(set) var status: HistoryStatusResult?
    public internal(set) var failure: ShellError?
    /// True from the click until the daemon answers.
    public internal(set) var isRequesting = false

    @ObservationIgnored let backend: any ShellBackend
    @ObservationIgnored let repoID: String
    @ObservationIgnored private var task: Task<Void, Never>?
    @ObservationIgnored private var refreshing = false
    /// Called when a read of earlier history ends, so the screen showing the history can read its first page again.
    @ObservationIgnored var onFinished: (@MainActor () -> Void)?

    public init(repoID: String, backend: any ShellBackend) {
        self.repoID = repoID
        self.backend = backend
    }

    isolated deinit { task?.cancel() }

    public func start() {
        guard task == nil else { return }
        task = Task { [weak self] in
            await self?.refresh()
            await self?.follow()
        }
    }

    public func stop() {
        task?.cancel()
        task = nil
    }

    func refresh() async {
        guard !refreshing else { return }
        refreshing = true
        defer { refreshing = false }
        do {
            let before = status?.running ?? false
            let fresh = try await backend.historyStatus(HistoryStatusParams(repoID: repoID))
            status = fresh
            failure = nil
            if before, !fresh.running { onFinished?() }
        } catch is CancellationError {
            return
        } catch {
            // A backend without the history ops simply shows no edge: nothing is promised that cannot be done.
            if status != nil { failure = ShellError(client: error) }
        }
    }

    private func follow() async {
        do {
            for try await update in backend.subscribe(.indexProgress(repoID: repoID)) {
                switch update {
                case let .event(.indexProgressV1(progress)) where progress.repoID == repoID:
                    await refresh()
                case let .event(.indexIdleV1(idle)) where idle.repoID == repoID:
                    await refresh()
                default:
                    break
                }
            }
        } catch {}
    }

    /// One click: read one step further back (`all` reads all of it).
    public func deepen(_ to: HistoryDeepenTo = .step) async {
        guard !isRequesting else { return }
        isRequesting = true
        failure = nil
        defer { isRequesting = false }
        do {
            let result = try await backend.historyDeepen(
                HistoryDeepenParams(repoID: repoID, to: to, meta: WriteMetaFactory().newWrite(repoID: repoID))
            )
            status = result.status
        } catch is CancellationError {
            return
        } catch {
            failure = ShellError(client: error)
        }
    }

    /// True when there is older history to read and nothing is reading it now.
    public var canDeepen: Bool {
        guard let status else { return false }
        return !status.complete && !status.running && !status.paused && !isRequesting
    }

    /// Whether the screens show anything at all.
    public var isKnown: Bool { status != nil }

    /// The state in one plain sentence (CLAUDE.md: every state says what is happening).
    public var sentence: LocalizedStringResource {
        guard let status else { return ShellText.library("library.history.none") }
        let since = status.since.map { $0.formatted(date: .long, time: .omitted) }
        if status.running || isRequesting {
            if status.commits == 0 { return ShellText.library("library.history.starting") }
            if status.total > 0 {
                let done = Int(status.commits), total = Int(max(status.total, status.commits))
                return ShellText.library("library.history.reading \(done) \(total)")
            }
            return ShellText.library("library.history.readingNoTotal \(Int(status.commits))")
        }
        if status.paused { return ShellText.library("library.history.paused") }
        guard let since else { return ShellText.library("library.history.none") }
        if status.complete { return ShellText.library("library.history.complete \(since)") }
        return ShellText.library("library.history.starts \(since)")
    }
}

/// The edge as one line with its button; the Timeline's end row and the Repositories row both use it.
struct HistoryEdgeLine: View {
    let model: HistoryEdgeModel
    var offersAll = false

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                if model.status?.running == true || model.isRequesting {
                    ProgressView().controlSize(.small)
                }
                Text(model.sentence).foregroundStyle(.secondary)
                Spacer(minLength: 8)
                if model.canDeepen {
                    Button { Task { await model.deepen(.step) } } label: {
                        Text(ShellText.library("library.history.button"))
                    }
                    .help(Text(ShellText.library("library.history.button.help")))
                    if offersAll {
                        Button { Task { await model.deepen(.all) } } label: {
                            Text(ShellText.library("library.history.buttonAll"))
                        }
                        .help(Text(ShellText.library("library.history.buttonAll.help")))
                    }
                }
            }
            if let failure = model.failure {
                Text(ShellText.library("library.history.failed \(String(localized: failure.copy))"))
                    .font(.callout).foregroundStyle(.secondary)
            }
        }
        .accessibilityElement(children: .combine)
    }
}
