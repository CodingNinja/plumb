import Foundation
import Observation
import PlumbClient

/// What Settings › Advanced shows and changes: where Plumb keeps things (`service.info`), how often it re-checks and
/// how much it writes to its log (service settings), and Reset Plumb (`service.reset`). The service owns every value.
@MainActor
@Observable
final class AdvancedSettingsModel {
    enum Phase: Equatable {
        case loading
        case ready
        /// Plumb is connected but its background service is older than the app.
        case needsRestart
        case failed(ShellError)
    }

    /// Where the Reset Plumb… sheet is.
    enum Reset: Equatable {
        case idle
        /// "Forget what Plumb has read?"
        case asking
        /// The second step, only when the judgments are included: type RESET.
        case confirmingJudgments
        case working
        case done(restartNeeded: Bool, judgments: Bool)
        case failed(ShellError)
    }

    struct Calls: Sendable {
        var settingsGet: @Sendable (SettingsGetParams) async throws -> SettingsState
        var settingsUpdate: @Sendable (SettingsUpdateParams) async throws -> SettingsUpdateResult
        var info: @Sendable () async throws -> ServiceInfoResult
        var reset: @Sendable (Bool) async throws -> ServiceResetResult
        var canReset: Bool

        init(backend: (any ShellBackend)?) {
            let advancing = backend as? any ServiceAdvancing
            settingsGet = { p in
                guard let backend else { throw ShellError.stopped }
                return try await backend.settingsGet(p)
            }
            settingsUpdate = { p in
                guard let backend else { throw ShellError.stopped }
                return try await backend.settingsUpdate(p)
            }
            info = {
                guard let advancing else { throw ShellError.stopped }
                return try await advancing.serviceInfo(ServiceInfoParams())
            }
            reset = { judgments in
                guard let advancing else { throw ShellError.stopped }
                let meta = WriteMetaFactory().newWrite()
                return try await advancing.serviceReset(ServiceResetParams(alsoDeleteJudgments: judgments ? true : nil, meta: meta))
            }
            canReset = advancing != nil
        }
    }

    nonisolated static let intervalKey = "service.check_interval"
    nonisolated static let logLevelKey = "service.log_level"
    nonisolated static let logLevels = ["debug", "info", "warn", "error"]
    nonisolated static let confirmWord = "RESET"
    /// Minutes offered in the menu; the current value is added when it is something else.
    nonisolated static let intervalChoices = [5, 10, 15, 30, 60, 120, 360, 1440]

    private(set) var phase: Phase = .loading
    private(set) var info: ServiceInfoResult?
    private(set) var intervalMinutes = 10
    private(set) var intervalLocked = false
    private(set) var logLevel = "info"
    private(set) var logLevelLocked = false
    private(set) var problem: ShellError?
    private(set) var reset: Reset = .idle
    var alsoDeleteJudgments = false
    var typedConfirmation = ""

    @ObservationIgnored private let calls: Calls
    @ObservationIgnored private var revision = ""
    @ObservationIgnored private var loading: Task<Void, Never>?
    @ObservationIgnored private var lastWrite: Task<Void, Never>?

    init(calls: Calls) { self.calls = calls }

    convenience init(backend: (any ShellBackend)?) { self.init(calls: Calls(backend: backend)) }

    var canReset: Bool { calls.canReset }

    var intervalOptions: [Int] {
        Set(Self.intervalChoices + [intervalMinutes]).sorted()
    }

    var confirmationMatches: Bool {
        typedConfirmation.trimmingCharacters(in: .whitespaces) == Self.confirmWord
    }

    func reload() {
        guard loading == nil else { return }
        if phase != .ready { phase = .loading }
        loading = Task {
            defer { loading = nil }
            await readAll()
        }
    }

    func readAll() async {
        do {
            let state = try await calls.settingsGet(SettingsGetParams(scope: .service))
            revision = state.revision
            if let v = state.values.first(where: { $0.key == Self.intervalKey }) {
                intervalMinutes = Int(v.value.int ?? 10)
                intervalLocked = v.locked
            }
            if let v = state.values.first(where: { $0.key == Self.logLevelKey }) {
                logLevel = v.value.string ?? "info"
                logLevelLocked = v.locked
            }
            // The folders and sizes are a nicety: if only they fail, the two settings still work.
            info = try? await calls.info()
            phase = .ready
        } catch let error as ShellError {
            phase = error.isMethodNotFound ? .needsRestart : .failed(error)
        } catch {
            phase = .failed(.stopped)
        }
    }

    // MARK: Changes

    func setInterval(_ minutes: Int) {
        let previous = intervalMinutes
        guard minutes != previous else { return }
        intervalMinutes = minutes
        queue { [self] in
            await write(Self.intervalKey, SettingData(kind: .int, int: Int64(minutes))) { $0.intervalMinutes = previous }
        }
    }

    func setLogLevel(_ level: String) {
        let previous = logLevel
        guard level != previous else { return }
        logLevel = level
        queue { [self] in
            await write(Self.logLevelKey, SettingData(kind: .enum, string: level)) { $0.logLevel = previous }
        }
    }

    private func queue(_ work: @escaping @MainActor () async -> Void) {
        let before = lastWrite
        lastWrite = Task {
            await before?.value
            await work()
        }
    }

    private func write(_ key: String, _ value: SettingData, undo: (AdvancedSettingsModel) -> Void) async {
        do {
            let params = SettingsUpdateParams(
                scope: .service, changes: [SettingChange(key: key, value: value)], ifRevision: revision,
                meta: WriteMetaFactory().newWrite()
            )
            revision = try await calls.settingsUpdate(params).settings.revision
            problem = nil
        } catch {
            undo(self)
            problem = ShellError(client: error)
        }
    }

    // MARK: Reset Plumb

    func startReset() {
        alsoDeleteJudgments = false
        typedConfirmation = ""
        reset = .asking
    }

    func cancelReset() {
        guard reset != .working else { return }
        reset = .idle
    }

    /// The first button: Reset, or Continue when the judgments are included (they get the second step).
    func confirmFirstStep() {
        if alsoDeleteJudgments { reset = .confirmingJudgments } else { performReset() }
    }

    func confirmSecondStep() {
        guard confirmationMatches else { return }
        performReset()
    }

    func backToFirstStep() { reset = .asking }

    private func performReset() {
        let judgments = alsoDeleteJudgments
        reset = .working
        Task {
            do {
                let result = try await calls.reset(judgments)
                reset = .done(restartNeeded: result.restartNeeded, judgments: judgments)
                await readAll()
            } catch {
                reset = .failed(ShellError(client: error))
            }
        }
    }

    func closeResult() { reset = .idle }
}
