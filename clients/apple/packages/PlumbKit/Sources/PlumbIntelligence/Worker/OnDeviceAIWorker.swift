import Foundation
import os
import PlumbClient

/// What the worker is doing, for Settings.
public enum OnDeviceAIPhase: Hashable, Sendable {
    /// Not started, or stopped (the app is quitting).
    case stopped
    /// Waiting for Plumb's background service.
    case connecting
    /// Registered; nothing to do, or waiting for the model.
    case waiting
    /// Running one job.
    case working(AITask)
}

/// One update of the worker's state.
public struct OnDeviceAIWorkerUpdate: Hashable, Sendable {
    public var model: OnDeviceModelState
    public var phase: OnDeviceAIPhase
    public var device: DeviceSnapshot
    /// Jobs answered since launch (any status but a retry).
    public var finished: Int
}

/// The Mac app's on-device AI worker (AM1 §5.7, APP_DESIGN §11.2): registers with plumbd as the Foundation Models
/// worker, keeps plumbd told about power, idle and model state, and runs the jobs plumbd offers, one at a time.
///
/// The loop survives everything but `stop()`: plumbd restarting or going away, the model becoming unavailable, a
/// failed job. Each loss of the registration (the offers stream ending) registers again after a short back-off.
public actor OnDeviceAIWorker {
    /// How long without input counts as idle (intelligence.IdleAfter; not applied by the v1 scheduler).
    public static let idleAfterSeconds = 120
    /// How often the worker re-reads power, idle and model state (§11.2 asks for availability at least every 10 min
    /// while unavailable; this cadence is also what lets plumbd see the Mac go idle).
    public static let tick: Duration = .seconds(30)

    /// After a wake the model can take seconds to become ready: read it at once (so Settings says "Downloading" within
    /// a moment), then again after these pauses, stopping as soon as it is ready.
    public static let wakeChecks: [Duration] = [.seconds(2), .seconds(5), .seconds(10), .seconds(20), .seconds(30)]

    private let transport: any AIWorkerTransport
    private let runner: any AIJobRunner
    private let probe: any ModelProbe
    private let signals: any DeviceSignals
    private let wake: any WakeSource
    private let wakeChecks: [Duration]
    private let generation: String
    private let tick: Duration
    private let onUpdate: @Sendable (OnDeviceAIWorkerUpdate) -> Void
    private let log = Logger(subsystem: "app.plumb.mac", category: "ai-worker")

    private var loop: Task<Void, Never>?
    private var phase: OnDeviceAIPhase = .stopped
    private var model: OnDeviceModelState = .modelDownloading
    private var device = DeviceSnapshot(onPower: true, idleSeconds: 0)
    private var finished = 0
    /// The model asked for a pause (rate limited, busy): not ready until then.
    private var backOffUntil: ContinuousClock.Instant?
    private var backOffStep = 0
    /// What plumbd last heard, to send conditions only when they change what it may offer.
    private var lastSent: SentConditions?
    private var lastProgress: ContinuousClock.Instant?
    private var leaseSeconds: Int64 = 120

    private struct SentConditions: Hashable {
        var ready: Bool
        var reason: AIUnavailableReason?
        var onPower: Bool
        var idle: Bool
    }

    public init(
        transport: any AIWorkerTransport,
        runner: any AIJobRunner,
        probe: any ModelProbe = SystemModelProbe(),
        signals: any DeviceSignals = SystemDeviceSignals(),
        wake: any WakeSource = SystemWakeSource(),
        wakeChecks: [Duration] = OnDeviceAIWorker.wakeChecks,
        generation: String = ModelGeneration.current,
        tick: Duration = OnDeviceAIWorker.tick,
        onUpdate: @escaping @Sendable (OnDeviceAIWorkerUpdate) -> Void = { _ in }
    ) {
        self.transport = transport
        self.runner = runner
        self.probe = probe
        self.signals = signals
        self.wake = wake
        self.wakeChecks = wakeChecks
        self.generation = generation
        self.tick = tick
        self.onUpdate = onUpdate
    }

    /// The worker over a `PlumbClient` of its own, running Apple's system model.
    public static func live(client: PlumbClient, onUpdate: @escaping @Sendable (OnDeviceAIWorkerUpdate) -> Void) -> OnDeviceAIWorker {
        OnDeviceAIWorker(transport: PlumbClientWorkerTransport(client: client), runner: TaskRunner(), onUpdate: onUpdate)
    }

    /// Starts the loop; calling it again does nothing.
    public func start() {
        guard loop == nil else { return }
        loop = Task { await self.run() }
    }

    /// Stops cleanly: the running job is cancelled (plumbd puts it back in the queue when the subscription ends) and
    /// the worker unregisters. Returns once the loop has ended.
    public func stop() async {
        guard let loop else { return }
        loop.cancel()
        await loop.value
        self.loop = nil
        set(phase: .stopped)
    }

    // MARK: Loop

    private func run() async {
        var retry: Duration = .seconds(1)
        while !Task.isCancelled {
            set(phase: .connecting)
            do {
                try await session()
                retry = .seconds(1)
            } catch is CancellationError {
                break
            } catch {
                log.info("on-device AI worker: registration ended (\(String(describing: type(of: error)), privacy: .public)); registering again")
            }
            guard !Task.isCancelled else { break }
            try? await Task.sleep(for: retry)
            retry = min(retry * 2, .seconds(60))
        }
    }

    /// One registration: register, then answer offers and report conditions until plumbd ends the subscription.
    private func session() async throws {
        refresh()
        let registration = try await transport.register(AiWorkerRegisterParams(
            provider: ModelGeneration.provider, model: ModelGeneration.model, generation: generation, onDevice: true,
            contextTokens: Int64(probe.contextSize), conditions: conditions(), meta: Self.meta()
        ))
        let id = registration.workerID
        leaseSeconds = max(10, registration.leaseSeconds)
        lastSent = sent(conditions())
        set(phase: .waiting)
        let offers = await transport.offers(workerID: id)
        try await withThrowingTaskGroup(of: Void.self) { group in
            group.addTask { try await self.reportConditions(workerID: id) }
            group.addTask {
                for try await offer in offers {
                    await self.handle(offer, workerID: id)
                }
                throw OfferStreamEnded()
            }
            defer { group.cancelAll() }
            try await group.next()
        }
    }

    /// Re-reads power, idle and model state every tick, and again when the Mac wakes, and tells plumbd when that
    /// changes what it may offer.
    private func reportConditions(workerID: String) async throws {
        try await withThrowingTaskGroup(of: Void.self) { group in
            group.addTask {
                while true {
                    try await Task.sleep(for: self.tick)
                    try await self.recheck(workerID: workerID)
                }
            }
            group.addTask {
                for await _ in self.wake.wakes() {
                    try await self.recheckAfterWake(workerID: workerID)
                }
            }
            defer { group.cancelAll() }
            try await group.next()
        }
    }

    /// Reads now, then at each settle pause until the model is ready.
    private func recheckAfterWake(workerID: String) async throws {
        try await recheck(workerID: workerID)
        for pause in wakeChecks where !model.isAvailable {
            try await Task.sleep(for: pause)
            try await recheck(workerID: workerID)
        }
    }

    private func recheck(workerID: String) async throws {
        refresh()
        let now = conditions()
        guard sent(now) != lastSent else { return }
        do {
            try await transport.conditions(AiWorkerConditionsParams(workerID: workerID, conditions: now, meta: Self.meta()))
            lastSent = sent(now)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            // plumbd is unreachable or forgot the worker; the offers stream ends and the worker registers again.
        }
    }

    // MARK: Jobs

    func handle(_ offer: AIJobOffer, workerID: String) async {
        guard ready else { return } // the offer expires and plumbd offers it again later
        let claim: AIJobClaimResult
        do {
            claim = try await transport.claim(AiJobClaimParams(workerID: workerID, jobID: offer.jobID, meta: Self.meta()))
        } catch {
            return
        }
        guard claim.claimed else { return }
        let job = claim.job ?? offer
        set(phase: .working(job.task))
        defer { set(phase: .waiting) }
        lastProgress = .now
        let outcome: AIJobOutcome
        do {
            outcome = try await runner.run(job) { [weak self] in await self?.keepLease(workerID: workerID, jobID: job.jobID) }
        } catch {
            // Cancelled (stop) or an unexpected error: answer nothing; plumbd releases the job when the worker goes.
            if !(error is CancellationError) {
                _ = try? await transport.complete(AiJobCompleteParams(
                    workerID: workerID, jobID: job.jobID, status: .failed, skipReason: "The on-device model failed.",
                    meta: Self.meta()
                ))
            }
            return
        }
        if outcome.backOff { beginBackOff() } else { backOffStep = 0 }
        _ = try? await transport.complete(AiJobCompleteParams(
            workerID: workerID, jobID: job.jobID, status: outcome.status, output: outcome.output,
            skipReason: outcome.skipReason, retry: outcome.retry ? true : nil, tokensIn: outcome.tokensIn,
            tokensOut: outcome.tokensOut, durationMS: outcome.durationMS, meta: Self.meta()
        ))
        if !outcome.retry { finished += 1 }
        if outcome.backOff { await sendConditionsNow(workerID: workerID) }
    }

    /// `ai.job.progress`, at most every third of the lease: the lease holds while the model works.
    private func keepLease(workerID: String, jobID: String) async {
        let now = ContinuousClock.now
        if let last = lastProgress, now - last < .seconds(leaseSeconds) / 3 { return }
        lastProgress = now
        try? await transport.progress(AiJobProgressParams(workerID: workerID, jobID: jobID, meta: Self.meta()))
    }

    private func sendConditionsNow(workerID: String) async {
        refresh()
        let now = conditions()
        if (try? await transport.conditions(AiWorkerConditionsParams(workerID: workerID, conditions: now, meta: Self.meta()))) != nil {
            lastSent = sent(now)
        }
    }

    /// Back-off after the model said it was busy: 30 s, doubling, at most 8 minutes (§11.2).
    private func beginBackOff() {
        let seconds = min(30 << backOffStep, 480)
        backOffStep = min(backOffStep + 1, 4)
        backOffUntil = .now + .seconds(seconds)
    }

    // MARK: State

    private var ready: Bool {
        model.isAvailable && !backingOff
    }

    private var backingOff: Bool {
        if let until = backOffUntil, ContinuousClock.now < until { return true }
        return false
    }

    private func refresh() {
        device = signals.snapshot()
        var state = probe.state()
        if state == .available, backingOff { state = .temporarilyUnavailable }
        if state != model {
            model = state
            publish()
        }
    }

    private func conditions() -> AIConditions {
        AIConditions(ready: ready, reason: ready ? nil : (model.wireReason ?? .modelNotReady),
                     onPower: device.onPower, idleSeconds: Int64(device.idleSeconds))
    }

    private func sent(_ c: AIConditions) -> SentConditions {
        SentConditions(ready: c.ready, reason: c.reason, onPower: c.onPower, idle: c.idleSeconds >= Int64(Self.idleAfterSeconds))
    }

    private func set(phase: OnDeviceAIPhase) {
        guard phase != self.phase else { return }
        self.phase = phase
        publish()
    }

    private func publish() {
        onUpdate(OnDeviceAIWorkerUpdate(model: model, phase: phase, device: device, finished: finished))
    }

    static func meta() -> WriteMeta {
        WriteMeta(idempotencyKey: UUID().uuidString)
    }
}
