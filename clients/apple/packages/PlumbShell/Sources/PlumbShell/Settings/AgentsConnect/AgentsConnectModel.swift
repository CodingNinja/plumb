import Foundation
import Observation

/// The Connect sheet's state: which assistant, what will change, and what happened after Add.
@MainActor
@Observable
final class AgentsConnectModel {
    enum Outcome: Equatable {
        case none
        case done(backup: String?)
        case failed
    }

    private(set) var plan: ConnectPlan?
    private(set) var outcome: Outcome = .none
    /// Which assistants already have Plumb's entry, shown beside each row.
    private(set) var connected: Set<ConnectTarget> = []
    private let writer: AgentsConnectWriter

    init(home: URL = FileManager.default.homeDirectoryForCurrentUser) {
        writer = AgentsConnectWriter(home: home)
        refresh()
    }

    func refresh() {
        connected = Set(ConnectTarget.allCases.filter { writer.plan($0).alreadyConnected })
    }

    func prepare(_ target: ConnectTarget) {
        outcome = .none
        plan = writer.plan(target)
    }

    func cancel() { plan = nil; outcome = .none }

    func add() {
        guard let plan else { return }
        switch writer.apply(plan) {
        case .connected(let backup): outcome = .done(backup: backup?.lastPathComponent)
        case .failed: outcome = .failed
        }
        refresh()
    }
}
