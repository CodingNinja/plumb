import Foundation
import Observation
import PlumbClient

/// The measures on the Quality tab (decisions/fp-46c-measures.md). Each one reads an op the app already uses.
enum QualityMeasureID: String, CaseIterable, Identifiable, Sendable {
    case outOfDate, mayBeWrong, thingsToCheck, noSourceOfTruth, competingSources, decisions

    var id: String { rawValue }

    /// Where the "show me" button goes; nil when there is nothing to show.
    var destination: SidebarDestination? {
        switch self {
        case .outOfDate, .mayBeWrong: .documents
        case .thingsToCheck: .findings(nil)
        case .noSourceOfTruth, .competingSources: .systems
        case .decisions: .decisions
        }
    }
}

/// One measure's answer: `count` of `total` (total is nil when "of" makes no sense).
struct QualityValue: Equatable, Sendable {
    var count: Int
    var total: Int?
}

enum QualityLoad: Equatable, Sendable {
    case measuring
    case value(QualityValue)
    case failed
}

@MainActor @Observable
final class QualityModel {
    private(set) var loads: [QualityMeasureID: QualityLoad] = Dictionary(
        uniqueKeysWithValues: QualityMeasureID.allCases.map { ($0, QualityLoad.measuring) }
    )
    private let backend: any ShellBackend
    private let scope: Scope
    private var task: Task<Void, Never>?

    init(backend: any ShellBackend, scope: Scope) {
        self.backend = backend
        self.scope = scope
    }

    var measuredCount: Int { loads.values.filter { $0 != .measuring }.count }
    var total: Int { QualityMeasureID.allCases.count }
    var isMeasuring: Bool { measuredCount < total }

    func load(_ id: QualityMeasureID) -> QualityLoad { loads[id] ?? .measuring }

    func start() {
        task?.cancel()
        for id in QualityMeasureID.allCases { loads[id] = .measuring }
        task = Task { [weak self] in
            await withTaskGroup(of: Void.self) { group in
                group.addTask { await self?.measureDocuments() }
                group.addTask { await self?.measureFindings() }
                group.addTask { await self?.measureSystems() }
                group.addTask { await self?.measureDecisions() }
            }
        }
    }

    func stop() { task?.cancel() }

    private func set(_ id: QualityMeasureID, _ load: QualityLoad) { loads[id] = load }

    private func measureDocuments() async {
        do {
            var rows: [DocumentRow] = []
            var cursor: String?
            repeat {
                let page = try await backend.documentsList(DocumentsListParams(scope: scope, cursor: cursor, limit: 200))
                rows += page.items
                cursor = page.nextCursor
            } while cursor != nil && !Task.isCancelled
            let stale = rows.filter { $0.freshness?.rawValue == "stale" }.count
            let wrong = rows.filter {
                $0.validity?.rawValue == "evidence_broken" || $0.validity?.rawValue == "suspected_inaccurate"
            }.count
            set(.outOfDate, .value(QualityValue(count: stale, total: rows.count)))
            set(.mayBeWrong, .value(QualityValue(count: wrong, total: rows.count)))
        } catch {
            set(.outOfDate, .failed)
            set(.mayBeWrong, .failed)
        }
    }

    private func measureFindings() async {
        do {
            let result = try await backend.findingsList(FindingsListParams(scope: scope, limit: 1))
            let open = Int(result.counts.confirmed + result.counts.suspected)
            set(.thingsToCheck, .value(QualityValue(count: open, total: nil)))
        } catch {
            set(.thingsToCheck, .failed)
        }
    }

    private func measureSystems() async {
        do {
            var rows: [SystemRow] = []
            var cursor: String?
            repeat {
                let page = try await backend.systemsList(SystemsListParams(scope: scope, cursor: cursor, limit: 200))
                rows += page.systems
                cursor = page.nextCursor
            } while cursor != nil && !Task.isCancelled
            let none = rows.filter { $0.sourceOfTruthDocUID == nil }.count
            let competing = rows.filter { ($0.competing ?? 0) > 0 }.count
            set(.noSourceOfTruth, .value(QualityValue(count: none, total: rows.count)))
            set(.competingSources, .value(QualityValue(count: competing, total: rows.count)))
        } catch {
            set(.noSourceOfTruth, .failed)
            set(.competingSources, .failed)
        }
    }

    private func measureDecisions() async {
        do {
            var count = 0
            var cursor: String?
            repeat {
                let page = try await backend.decisionsList(DecisionsListParams(scope: scope, cursor: cursor, limit: 200))
                count += page.decisions.count
                cursor = page.nextCursor
            } while cursor != nil && !Task.isCancelled
            set(.decisions, .value(QualityValue(count: count, total: nil)))
        } catch {
            set(.decisions, .failed)
        }
    }
}
