import Foundation
import Observation
import PlumbClient

/// The Settings "Checks" pane's data: the packs of checks Plumb has installed and every check in them
/// (`rules.catalog`, design/architecture-seams.md 59), and which of them the person turned off (the `checks.off`
/// setting, read and written with `settings.get` and `settings.update`, seam 60). It holds no list of its own, so a
/// pack the daemon sends appears here with no app change.
@MainActor
@Observable
final class ChecksCatalogueModel {
    enum Phase: Equatable {
        case loading
        case loaded([RulePack])
        /// Plumb is connected but its background service is older than the app and cannot list its checks.
        case needsRestart
        case failed(ShellError)
    }

    /// What the switches can do.
    enum Switches: Equatable {
        /// Not read yet (the checks show with their switches off the screen until it is known).
        case reading
        /// The service has no `checks.off` setting (older than the app): the switches are there but cannot be used.
        case needsRestart
        /// `locked`: the setting is fixed outside the app (policy, environment or a launch option).
        case ready(off: Set<String>, locked: Bool)
    }

    typealias Load = @Sendable () async throws -> RulesCatalogResult
    typealias ReadSettings = @Sendable () async throws -> SettingsState
    /// Writes the new list of turned-off checks against the revision it was made from.
    typealias WriteSettings = @Sendable (_ off: [String], _ revision: String) async throws -> SettingsState

    private(set) var phase: Phase = .loading
    private(set) var switches: Switches = .reading
    /// What went wrong the last time a switch was used, in plain words; cleared by the next change that works.
    private(set) var switchProblem: ShellError?

    @ObservationIgnored private let load: Load
    @ObservationIgnored private let readSettings: ReadSettings?
    @ObservationIgnored private let writeSettings: WriteSettings?
    @ObservationIgnored private var revision = ""
    @ObservationIgnored private var changing: Task<Void, Never>?
    @ObservationIgnored private var loading: Task<Void, Never>?
    @ObservationIgnored private var started = false

    init(load: @escaping Load, readSettings: ReadSettings? = nil, writeSettings: WriteSettings? = nil) {
        self.load = load
        self.readSettings = readSettings
        self.writeSettings = writeSettings
    }

    /// Reads the catalogue through the app's backend; without one (a preview) it fails as unavailable.
    convenience init(backend: (any ShellBackend)?) {
        self.init(
            load: {
                guard let backend else { throw ShellError.stopped }
                return try await backend.rulesCatalog(RulesCatalogParams())
            },
            readSettings: {
                guard let backend else { throw ShellError.stopped }
                return try await backend.settingsGet(SettingsGetParams(scope: .service))
            },
            writeSettings: { off, revision in
                guard let backend else { throw ShellError.stopped }
                let change = SettingChange(key: ChecksPolicy.offKey, value: SettingData(kind: .stringList, strings: off))
                let params = SettingsUpdateParams(
                    scope: .service, changes: [change], ifRevision: revision, meta: WriteMeta(idempotencyKey: UUID().uuidString)
                )
                return try await backend.settingsUpdate(params).settings
            }
        )
    }

    var packs: [RulePack] {
        if case let .loaded(packs) = phase { packs } else { [] }
    }

    /// Reads the catalogue, once at a time. A reload (Try Again) shows "Loading" again, so the pane never looks idle.
    func reload() {
        guard loading == nil else { return }
        started = true
        if case .loaded = phase {} else { phase = .loading }
        loading = Task { [load] in
            defer { loading = nil }
            do {
                phase = .loaded(try await load().packs)
            } catch let error as ShellError {
                phase = error.isMethodNotFound ? .needsRestart : .failed(error)
            } catch {
                phase = .failed(.stopped)
            }
            await refreshSwitches()
        }
    }

    /// Reads which checks are turned off. A daemon without the setting leaves the switches unusable, said in words.
    private func refreshSwitches() async {
        guard let readSettings else { return switches = .needsRestart }
        do {
            apply(try await readSettings())
        } catch {
            switches = .needsRestart
        }
    }

    private func apply(_ state: SettingsState) {
        revision = state.revision
        guard let value = state.values.first(where: { $0.key == ChecksPolicy.offKey }) else {
            switches = .needsRestart
            return
        }
        switches = .ready(off: Set(value.value.strings ?? []), locked: value.locked)
    }

    /// Whether `rule` is turned off.
    func isOff(_ rule: CatalogRule) -> Bool {
        if case let .ready(off, _) = switches { off.contains(rule.ruleID) } else { false }
    }

    /// Why the switch of `rule` cannot be used, in words (also its tooltip); nil when it can.
    func switchLockedReason(_ rule: CatalogRule) -> String? {
        switch switches {
        case .reading: return ChecksWords.string("checks.switch.reading.help")
        case .needsRestart: return ChecksWords.string("checks.switch.restart.help")
        case let .ready(_, locked): return locked ? ChecksWords.string("checks.switch.locked.help") : nil
        }
    }

    /// Turns `rule` on or off. The switch moves at once; if the service says no, it moves back and the pane says so.
    func setOn(_ on: Bool, for rule: CatalogRule) {
        guard case let .ready(before, locked) = switches, !locked, let writeSettings else { return }
        var after = before
        if on { after.remove(rule.ruleID) } else { after.insert(rule.ruleID) }
        guard after != before else { return }
        switches = .ready(off: after, locked: false)
        switchProblem = nil
        let previous = changing
        changing = Task {
            await previous?.value
            do {
                apply(try await writeSettings(after.sorted(), revision))
            } catch let error as ShellError {
                switchProblem = error
                await refreshSwitches()
            } catch {
                switchProblem = .stopped
                await refreshSwitches()
            }
        }
    }

    /// Reads the catalogue the first time the pane appears. A later failure waits for Try Again, so the pane never
    /// retries behind the person's back.
    func loadIfNeeded() {
        if !started { reload() }
    }

    /// The pack to show: the one asked for if it exists, else the pack that holds `ruleID`, else the first.
    func pack(id: String?, containing ruleID: String?) -> RulePack? {
        if let id, let pack = packs.first(where: { $0.id == id }) { return pack }
        if let ruleID, let pack = packs.first(where: { $0.rules.contains { $0.ruleID == ruleID } }) { return pack }
        return packs.first
    }
}

/// The setting that holds the checks the person turned off. Every check can be turned off, whatever it finds: the
/// person decides what matters to them (the service reads the same list, `service/rules.IsOff`).
enum ChecksPolicy {
    static let offKey = "checks.off"
}

/// What the Checks pane remembers and what other windows can ask it to show: the pack and the check selected, kept in
/// the defaults like the pane the window was left on (`SettingsPane.storageKey`).
enum ChecksSelection {
    static let packKey = "settings.checks.pack"
    static let ruleKey = "settings.checks.rule"

    /// Opens Settings on the Checks pane with `ruleID` selected (a finding's "Show the check behind this").
    @MainActor
    static func show(ruleID: String, packID: String? = nil, opening openSettings: () -> Void, defaults: UserDefaults = .standard) {
        defaults.set(ruleID, forKey: ruleKey)
        defaults.set(packID ?? "", forKey: packKey)
        defaults.set(SettingsPane.checks.rawValue, forKey: SettingsPane.storageKey)
        openSettings()
    }
}

/// A check grouped under its kind of problem, the way the pane lists a pack.
struct ChecksGroup: Identifiable, Equatable {
    var category: FindingCategory
    var rules: [CatalogRule]
    var id: String { category.rawValue }

    /// The pack's checks grouped by category, in the order Findings lists categories (what hurts readers first);
    /// a category this build does not know goes last. Within a group the pack's own order stays.
    static func groups(of pack: RulePack) -> [ChecksGroup] {
        var byCategory: [String: [CatalogRule]] = [:]
        var seen: [FindingCategory] = []
        for rule in pack.rules {
            if byCategory[rule.category.rawValue] == nil { seen.append(rule.category) }
            byCategory[rule.category.rawValue, default: []].append(rule)
        }
        let order = FindingsWords.categoryOrder
        let rank = { (c: FindingCategory) in order.firstIndex(of: c.rawValue) ?? order.count }
        return seen.sorted { (rank($0), $0.rawValue) < (rank($1), $1.rawValue) }.map { ChecksGroup(category: $0, rules: byCategory[$0.rawValue] ?? []) }
    }
}
