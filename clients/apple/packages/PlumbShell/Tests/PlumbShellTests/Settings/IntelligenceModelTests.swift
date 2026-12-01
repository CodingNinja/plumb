import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// Settings > Intelligence (m89-04): the AI switch, one switch per repository, the model line and the activity list,
/// with a stand-in for the daemon. plumbd owns every rule; these tests check the pane asks and shows it faithfully.
@MainActor
@Suite("Intelligence settings model")
struct IntelligenceModelTests {
    nonisolated private static let meta = ResultMeta(snapshotID: "ai", generation: 0, indexedAt: Date(timeIntervalSince1970: 0), stale: false)

    /// What the stand-in daemon holds and what it was asked.
    private final class Daemon: @unchecked Sendable {
        private let lock = NSLock()
        var appEnabled = true
        var appLocked = false
        var repoEnabled: [String: Bool] = ["r1": true, "r2": false]
        var revision = 1
        var hasAISettings = true
        var failUpdate = false
        var readFailure: ShellError?
        var workers: [AIWorkerInfo] = []
        private(set) var updates: [SettingsUpdateParams] = []
        private(set) var activityRepos: [String] = []

        func state(_ p: SettingsGetParams) -> SettingsState {
            lock.withLock {
                var values: [SettingValue] = []
                if p.scope == .service, hasAISettings {
                    values = [SettingValue(key: "ai.enabled", value: SettingData(kind: .bool, bool: appEnabled),
                                           source: appLocked ? .policy : .user, locked: appLocked)]
                } else if p.scope == .repo, let id = p.repoID, let on = repoEnabled[id] {
                    values = [SettingValue(key: "ai.repo_enabled", value: SettingData(kind: .bool, bool: on), source: .user, locked: false)]
                }
                return SettingsState(scope: p.scope, repoID: p.repoID, revision: "r\(revision)", values: values, meta: IntelligenceModelTests.meta)
            }
        }

        func update(_ p: SettingsUpdateParams) throws -> SettingsUpdateResult {
            try lock.withLock {
                updates.append(p)
                if failUpdate { throw ShellError.connectionLost }
                let on = p.changes.first?.value?.bool ?? true
                if p.scope == .repo, let id = p.repoID { repoEnabled[id] = on } else { appEnabled = on }
                revision += 1
            }
            return SettingsUpdateResult(settings: state(SettingsGetParams(scope: p.scope, repoID: p.repoID)), reindex: [])
        }

        func activity(_ p: AiActivityParams) -> AIActivityResult {
            lock.withLock { activityRepos.append(p.repoID) }
            return AIActivityResult(queued: 0, running: 0, workers: workers, rows: [], meta: IntelligenceModelTests.meta)
        }
    }

    private func model(_ daemon: Daemon, withActivity: Bool = true) -> IntelligenceModel {
        let repos = ReposListResult(repos: [RepositoriesFixtures.row("r1", "Plumb"), RepositoriesFixtures.row("r2", "Handbook")], meta: Self.meta)
        return IntelligenceModel(calls: IntelligenceModel.Calls(
            settingsGet: { p in
                if let failure = daemon.readFailure { throw failure }
                return daemon.state(p)
            },
            settingsUpdate: { try daemon.update($0) },
            reposList: { repos },
            aiActivity: withActivity ? { @Sendable p in daemon.activity(p) } : nil
        ))
    }

    private func settle(_ condition: @MainActor () -> Bool) async {
        for _ in 0..<200 where !condition() { try? await Task.sleep(for: .milliseconds(25)) }
    }

    @Test func readsTheAppSwitchAndEachRepositorysSwitch() async {
        let m = model(Daemon())
        #expect(m.phase == .loading)
        await m.readAll()
        #expect(m.phase == .ready)
        #expect(m.enabled)
        #expect(m.repos.map(\.id) == ["r1", "r2"])
        #expect(m.repos.map(\.enabled) == [true, false])
        #expect(m.activityRepoID == "r1", "the activity list starts on the first repository")
    }

    @Test func aServiceWithoutAISettingsSaysItNeedsARestart() async {
        let daemon = Daemon()
        daemon.hasAISettings = false
        let m = model(daemon)
        await m.readAll()
        #expect(m.phase == .needsRestart)
    }

    @Test func anOlderServiceThatDoesNotKnowTheCallAlsoNeedsARestart() async {
        let daemon = Daemon()
        daemon.readFailure = ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false)
        let m = model(daemon)
        await m.readAll()
        #expect(m.phase == .needsRestart)
    }

    @Test func aFailedReadIsAFailureTheScreenCanRetry() async {
        let daemon = Daemon()
        daemon.readFailure = .connectionLost
        let m = model(daemon)
        await m.readAll()
        #expect(m.phase == .failed(.connectionLost))
        daemon.readFailure = nil
        await m.readAll()
        #expect(m.phase == .ready)
    }

    @Test func aPolicyLockedSwitchIsReportedLocked() async {
        let daemon = Daemon()
        daemon.appLocked = true
        let m = model(daemon)
        await m.readAll()
        #expect(m.enabledLocked)
    }

    @Test func turningTheAppSwitchOffWritesTheServiceSettingWithTheRevisionItRead() async {
        let daemon = Daemon()
        let m = model(daemon)
        await m.readAll()
        m.setEnabled(false)
        #expect(!m.enabled, "the switch moves at once")
        await settle { !daemon.updates.isEmpty }
        let sent = daemon.updates.first
        #expect(sent?.scope == .service)
        #expect(sent?.ifRevision == "r1")
        #expect(sent?.changes.first?.key == "ai.enabled")
        #expect(sent?.changes.first?.value?.bool == false)
        #expect(sent?.meta.idempotencyKey.isEmpty == false)
        #expect(m.switchProblem == nil)
    }

    @Test func aRefusedAppSwitchSnapsBackAndSaysWhy() async {
        let daemon = Daemon()
        daemon.failUpdate = true
        let m = model(daemon)
        await m.readAll()
        m.setEnabled(false)
        await settle { m.switchProblem != nil }
        #expect(m.enabled, "the switch goes back to what is true")
        #expect(m.switchProblem != nil)
    }

    @Test func aRepositorySwitchWritesThatRepositoryOnlyAndALaterWorkingChangeClearsTheProblem() async {
        let daemon = Daemon()
        let m = model(daemon)
        await m.readAll()
        daemon.failUpdate = true
        m.setRepo("r2", enabled: true)
        #expect(m.repos[1].enabled)
        await settle { m.switchProblem != nil }
        #expect(!m.repos[1].enabled, "snapped back")
        #expect(m.repos[0].enabled, "the other repository is untouched")

        daemon.failUpdate = false
        m.setRepo("r2", enabled: true)
        await settle { m.switchProblem == nil && daemon.updates.count == 2 }
        let sent = daemon.updates.last
        #expect(sent?.scope == .repo)
        #expect(sent?.repoID == "r2")
        #expect(sent?.changes.first?.key == "ai.repo_enabled")
        #expect(m.switchProblem == nil)
        #expect(m.repos[1].enabled)
    }

    @Test func anUnknownRepositoryIsIgnored() async {
        let daemon = Daemon()
        let m = model(daemon)
        await m.readAll()
        m.setRepo("nope", enabled: false)
        #expect(daemon.updates.isEmpty)
    }

    @Test func changingTheActivityRepositoryReadsThatRepositorysList() async {
        let daemon = Daemon()
        let m = model(daemon)
        await m.readAll()
        m.activityRepoID = "r2"
        await settle { daemon.activityRepos.contains("r2") }
        #expect(daemon.activityRepos.contains("r2"))
    }

    @Test func aServiceWithoutAnActivityListShowsNoneInsteadOfFailing() async {
        let m = model(Daemon(), withActivity: false)
        await m.readAll()
        #expect(m.phase == .ready)
        #expect(m.activity == nil)
    }

    @Test func theModelLineSaysOffThenUnknownThenNoModelThenReady() async {
        let daemon = Daemon()
        let m = model(daemon)
        await m.readAll()
        #expect(m.availability == IntelligenceWords.string("intel.avail.unknown"), "activity not read yet")
        await settle { m.activity != nil }
        #expect(m.availability == IntelligenceWords.string("intel.avail.notRunning"))

        daemon.workers = [AIWorkerInfo(provider: "apple", model: "Foundation", generation: "1", onDevice: true,
                                       conditions: AIConditions(ready: true, onPower: true, idleSeconds: 0))]
        m.loadActivity()
        await settle { m.activity?.workers.isEmpty == false }
        #expect(m.availability == IntelligenceWords.string("intel.avail.ready"))

        m.setEnabled(false)
        #expect(m.availability == IntelligenceWords.string("intel.avail.off"))
    }

    /// One state, one sentence: whatever plumbd's worker list says, the app's own report of this Mac's model decides,
    /// so "no model" never sits above "ready".
    @Test func theStatusSentenceIsOneConsistentSentenceForEveryCombination() {
        let ready = IntelligenceWords.string("intel.avail.ready")
        let worker = AIWorkerInfo(provider: "apple", model: "Foundation", generation: "1", onDevice: true,
                                  conditions: AIConditions(ready: true, onPower: true, idleSeconds: 0))
        let device = { (available: Bool) in FakeDevice(isAvailable: available) }
        let unavailable = IntelligenceWords.string("intel.avail.unavailable \(FakeDevice.detail)")
        let off = IntelligenceWords.string("intel.avail.off")
        // (enabled, on-device report, workers plumbd knows, expected)
        let table: [(Bool, FakeDevice?, [AIWorkerInfo], String)] = [
            (true, device(true), [], ready),
            (true, device(true), [worker], ready),
            (true, device(false), [], unavailable),
            (true, device(false), [worker], unavailable),
            (true, nil, [worker], ready),
            (true, nil, [], IntelligenceWords.string("intel.avail.notRunning")),
            (false, device(true), [worker], off),
        ]
        for (enabled, dev, workers, expected) in table {
            let said = IntelligenceWords.availability(enabled: enabled, activityRead: true, workers: workers, device: dev)
            #expect(said == expected)
            #expect(!said.contains("No model is connected"))
        }
        #expect(ready == "On-device AI is ready. It runs on this Mac and sends nothing out.")
    }
}

@MainActor
private final class FakeDevice: OnDeviceModelReporting {
    static let detail = "Apple Intelligence is off. Turn it on in System Settings."
    let isAvailable: Bool
    init(isAvailable: Bool) { self.isAvailable = isAvailable }
    var modelTitle: String { isAvailable ? "Ready" : "Apple Intelligence is off" }
    var modelDetail: String { Self.detail }
    var modelActivity: String? { nil }
    var modelIsAvailable: Bool { isAvailable }
    var modelNextStep: (title: String, url: URL)? { nil }
}
