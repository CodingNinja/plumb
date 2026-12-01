import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

@MainActor
@Suite("Settings, Checks")
struct ChecksTests {
    private func settle(_ model: ChecksCatalogueModel) async {
        model.reload()
        for _ in 0 ..< 200 where model.phase == .loading { await Task.yield() }
    }

    @Test func loadsEveryPackTheDaemonSends() async throws {
        let result = try ChecksFixtures.catalogue()
        let model = ChecksCatalogueModel(load: { result })
        #expect(model.phase == .loading)
        await settle(model)
        #expect(model.packs.map(\.id) == ["core"])
        #expect(model.packs.first?.rules.isEmpty == false)
    }

    @Test func aFailureIsKeptAndTryAgainReloads() async throws {
        let result = try ChecksFixtures.catalogue()
        let calls = Counter()
        let model = ChecksCatalogueModel(load: {
            if calls.next() == 1 { throw ShellError.connectionLost }
            return result
        })
        await settle(model)
        #expect(model.phase == .failed(.connectionLost))
        await settle(model)
        #expect(model.packs.count == 1)
    }

    private func model(_ store: OffStore) throws -> ChecksCatalogueModel {
        let result = try ChecksFixtures.catalogue()
        return ChecksCatalogueModel(load: { result }, readSettings: { store.read() }, writeSettings: { try store.write($0, revision: $1) })
    }

    private func settleSwitches(_ model: ChecksCatalogueModel) async {
        await settle(model)
        for _ in 0 ..< 400 where model.switches == .reading { await Task.yield() }
    }

    private func quiet(_ model: ChecksCatalogueModel) throws -> CatalogRule {
        try #require(model.packs.first?.rules.first)
    }

    @Test func aDaemonThatPredatesTheCatalogueSaysToRestartPlumb() async {
        let old = ShellError(rpc: RPCError(code: -32601, message: "method not found"))
        let model = ChecksCatalogueModel(load: { throw old })
        await settle(model)
        #expect(model.phase == .needsRestart, "connected but old is not the same as not connected")
        let down = ChecksCatalogueModel(load: { throw ShellError.connectionLost })
        await settle(down)
        #expect(down.phase == .failed(.connectionLost))
    }

    @Test func aBackendWithoutTheSettingsOpsLeavesTheSwitchesDimmedWithAReason() async throws {
        let result = try ChecksFixtures.catalogue()
        let model = ChecksCatalogueModel(load: { result })
        await settleSwitches(model)
        #expect(model.switches == .needsRestart)
        let rule = try quiet(model)
        #expect(model.switchLockedReason(rule) != nil)
        model.setOn(false, for: rule)
        #expect(!model.isOff(rule))
    }

    @Test func turningACheckOffWritesItsNameAndTurningItOnTakesItBack() async throws {
        let store = OffStore()
        let model = try model(store)
        await settleSwitches(model)
        let rule = try quiet(model)
        #expect(model.switchLockedReason(rule) == nil && !model.isOff(rule))
        model.setOn(false, for: rule)
        #expect(model.isOff(rule), "the switch moves at once")
        for _ in 0 ..< 400 where store.writes.isEmpty { await Task.yield() }
        #expect(store.writes == [[rule.ruleID]])
        model.setOn(true, for: rule)
        for _ in 0 ..< 400 where store.writes.count < 2 { await Task.yield() }
        #expect(store.writes.last == [])
        #expect(!model.isOff(rule))
        #expect(model.switchProblem == nil)
    }

    @Test func everyCheckCanBeTurnedOffWhateverItFinds() async throws {
        let store = OffStore()
        let model = try model(store)
        await settleSwitches(model)
        let rules = try #require(model.packs.first?.rules)
        let serious = try #require(rules.first { $0.defaultSeverity == .critical || $0.defaultSeverity == .high })
        for rule in rules { #expect(model.switchLockedReason(rule) == nil, "\(rule.ruleID): the switch is enabled") }
        model.setOn(false, for: serious)
        #expect(model.isOff(serious), "a check that finds serious problems turns off like any other: the person decides")
        for _ in 0 ..< 400 where store.writes.isEmpty { await Task.yield() }
        #expect(store.writes == [[serious.ruleID]])
    }

    @Test func aTurnedOffCheckSaysSoAndWhatThatMeans() throws {
        let rule = try #require(try ChecksFixtures.catalogue().packs.first?.rules.first)
        #expect(ChecksWords.spoken(rule, isOff: true).contains(ChecksWords.string("checks.rule.off")))
        #expect(!ChecksWords.spoken(rule).contains(ChecksWords.string("checks.rule.off")))
        #expect(ChecksWords.string("checks.rule.off") == "Turned off")
        #expect(ChecksWords.string("checks.rule.off.help") == "Plumb won't raise findings for this. Turn it back on any time.")
    }

    @Test func aRefusedChangeMovesTheSwitchBackAndSaysSo() async throws {
        let store = OffStore(failing: ShellError(plumbCode: .forbidden, messageKey: "error.settings.locked", retryable: false))
        let model = try model(store)
        await settleSwitches(model)
        let rule = try quiet(model)
        model.setOn(false, for: rule)
        for _ in 0 ..< 400 where model.switchProblem == nil { await Task.yield() }
        for _ in 0 ..< 50 { await Task.yield() }
        #expect(model.switchProblem?.plumbCode == .forbidden)
        #expect(!model.isOff(rule), "the switch is back where the service has it")
    }

    @Test func aSettingFixedOutsideTheAppDimsEverySwitch() async throws {
        let store = OffStore(off: ["integrity.broken_link"], locked: true)
        let model = try model(store)
        await settleSwitches(model)
        let rule = try quiet(model)
        #expect(model.switchLockedReason(rule) == ChecksWords.string("checks.switch.locked.help"))
        #expect(model.switches == .ready(off: ["integrity.broken_link"], locked: true))
    }

    @Test func theSwitchIsSpokenAsCheckForNameAndItsValue() throws {
        let rule = try #require(ChecksFixtures.catalogue().packs.first?.rules.first)
        #expect(ChecksWords.switchLabel(rule) == "Check for \(rule.label)")
        #expect(ChecksWords.switchValue(on: true) == "on" && ChecksWords.switchValue(on: false) == "off")
        #expect(ChecksWords.spoken(rule, isOff: true).contains("Turned off"))
    }

    @Test func aBackendWithoutTheMethodFailsAsUnavailable() async {
        let model = ChecksCatalogueModel(backend: nil)
        await settle(model)
        #expect(model.phase == .failed(.stopped))
    }

    @Test func aPackThisBuildNeverSawIsListedLikeAnyOther() async throws {
        var result = try ChecksFixtures.catalogue()
        let core = try #require(result.packs.first)
        let extra = ChecksFixtures.pack(id: "ruby", title: "Ruby projects", summary: "Checks for Ruby gems.", rules: [core.rules[0]])
        result.packs.append(extra)
        let sent = result
        let model = ChecksCatalogueModel(load: { sent })
        await settle(model)
        #expect(model.packs.map(\.id) == ["core", "ruby"])
        #expect(model.pack(id: "ruby", containing: nil)?.title == "Ruby projects")
        #expect(model.pack(id: "gone", containing: nil)?.id == "core", "an unknown remembered pack falls back to the first")
    }

    @Test func aCheckAskedForOpensItsOwnPack() async throws {
        var result = try ChecksFixtures.catalogue()
        let rule = try #require(result.packs.first?.rules.last)
        result.packs.insert(ChecksFixtures.pack(id: "alpha", title: "Alpha", summary: "Others."), at: 0)
        let sent = result
        let model = ChecksCatalogueModel(load: { sent })
        await settle(model)
        #expect(model.pack(id: nil, containing: rule.ruleID)?.id == "core")
    }

    @Test func checksAreGroupedByKindOfProblemInFindingsOrder() throws {
        let pack = try #require(ChecksFixtures.catalogue().packs.first)
        let groups = ChecksGroup.groups(of: pack)
        #expect(groups.flatMap(\.rules).count == pack.rules.count)
        let order = FindingsWords.categoryOrder
        let ranks = groups.map { order.firstIndex(of: $0.category.rawValue) ?? order.count }
        #expect(ranks == ranks.sorted())
    }

    @Test func showingACheckSetsWhatTheWindowReopensOn() {
        let name = "plumb.test.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: name)!
        var opened = 0
        ChecksSelection.show(ruleID: "integrity.broken_link", opening: { opened += 1 }, defaults: defaults)
        #expect(opened == 1)
        #expect(defaults.string(forKey: SettingsPane.storageKey) == "checks")
        #expect(defaults.string(forKey: ChecksSelection.ruleKey) == "integrity.broken_link")
        defaults.removePersistentDomain(forName: name)
    }

    @Test func everyRowIsSpokenWithItsUrgencyAndHowPlumbKnows() throws {
        let rule = try #require(ChecksFixtures.catalogue().packs.first?.rules.first { $0.languages != nil })
        let spoken = ChecksWords.spoken(rule)
        #expect(spoken.contains(rule.label) && spoken.contains(rule.description))
        #expect(spoken.contains("Urgency:") && spoken.contains("How Plumb knows:"))
        #expect(!ChecksWords.spokenHint(rule).isEmpty)
    }
}

/// The service's `checks.off` setting, in memory: what `settings.get` and `settings.update` would answer.
final class OffStore: @unchecked Sendable {
    private let lock = NSLock()
    private var off: [String]
    private var revision = 1
    private var written: [[String]] = []
    private var locked = false
    private var failure: ShellError?

    init(off: [String] = [], locked: Bool = false, failing: ShellError? = nil) {
        self.off = off
        self.locked = locked
        failure = failing
    }

    var writes: [[String]] {
        lock.lock()
        defer { lock.unlock() }
        return written
    }

    private func state() -> SettingsState {
        let value = SettingValue(key: ChecksPolicy.offKey, value: SettingData(kind: .stringList, strings: off), source: locked ? .policy : .user, locked: locked)
        return SettingsState(
            scope: .service, revision: "r\(revision)", values: [value],
            meta: ResultMeta(snapshotID: "settings", generation: 0, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
        )
    }

    func read() -> SettingsState {
        lock.lock()
        defer { lock.unlock() }
        return state()
    }

    func write(_ names: [String], revision sent: String) throws -> SettingsState {
        lock.lock()
        defer { lock.unlock() }
        if let error = failure {
            failure = nil
            throw error
        }
        guard sent == "r\(revision)" else { throw ShellError(plumbCode: .conflict, messageKey: "error.settings.conflict", retryable: false) }
        written.append(names)
        off = names
        revision += 1
        return state()
    }
}

private final class Counter: @unchecked Sendable {
    private let lock = NSLock()
    private var n = 0
    func next() -> Int {
        lock.lock()
        defer { lock.unlock() }
        n += 1
        return n
    }
}
