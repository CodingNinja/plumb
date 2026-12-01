import Foundation
import Observation
import PlumbClient

/// What a Change Report is about: one document, from an earlier version to a later one (or the copy being worked on).
struct ChangeReportRequest: Identifiable, Equatable {
    let repoID: String
    let docUID: String
    let path: String
    let fromCommit: String
    let toCommit: String?
    /// The commit's own words, for the sheet's title ("Fix the intro").
    let subject: String?

    var id: String { "\(docUID):\(fromCommit):\(toCommit ?? "working")" }
}

/// The Change Report of one document between two versions (APP_DESIGN 4.5.12): the exact facts first, from the
/// daemon; the line changes are read when the Lines tab is first shown.
@MainActor
@Observable
final class ChangeReportModel: Identifiable {
    nonisolated var id: String { request.id }

    enum Phase: Equatable {
        case loading
        case ready
        case unavailable
        case failed(ShellError)
    }

    let request: ChangeReportRequest
    let scope: Scope
    private(set) var phase: Phase = .loading
    private(set) var report: ChangeReport?
    private(set) var lines: [LineChange] = []
    private(set) var linesPhase: Phase = .loading
    private(set) var hasMoreLines = false
    @ObservationIgnored private var nextCursor: String?
    @ObservationIgnored private let source: (any ChangeReporting)?
    @ObservationIgnored private var task: Task<Void, Never>?

    init(request: ChangeReportRequest, scope: Scope, backend: any ShellBackend) {
        self.request = request
        self.scope = scope
        source = backend as? any ChangeReporting
    }

    func start() {
        guard task == nil else { return }
        load()
    }

    func retry() {
        task?.cancel()
        task = nil
        phase = .loading
        load()
    }

    func stop() {
        task?.cancel()
        task = nil
    }

    private func load() {
        guard let source else {
            phase = .unavailable
            return
        }
        task = Task { [request, scope] in
            do {
                let result = try await source.documentsChangeReport(DocumentsChangeReportParams(
                    scope: scope, docUID: request.docUID, fromCommit: request.fromCommit, toCommit: request.toCommit
                ))
                report = result
                phase = .ready
            } catch is CancellationError {
                return
            } catch let error as ShellError {
                phase = .failed(error)
            } catch {
                phase = .failed(ShellError(client: error))
            }
        }
    }

    /// Reads the first (or the next) page of changed lines.
    func loadLines(more: Bool = false) async {
        guard let source, more || lines.isEmpty else { return }
        if !more { linesPhase = .loading }
        do {
            let page = try await source.documentsDiff(DocumentsDiffParams(
                scope: scope, docUID: request.docUID, fromCommit: request.fromCommit, toCommit: request.toCommit,
                cursor: more ? nextCursor : nil, limit: 400
            ))
            lines += page.lines
            nextCursor = page.nextCursor
            hasMoreLines = page.nextCursor != nil
            linesPhase = .ready
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            linesPhase = .failed(error)
        } catch {
            linesPhase = .failed(ShellError(client: error))
        }
    }
}
