import Foundation
import PlumbClient
import Testing
@testable import PlumbIntelligence

/// A scripted plumbd: one registration, the offers the test pushes, and a log of every call.
final class FakeTransport: AIWorkerTransport, @unchecked Sendable {
    let lock = NSLock()
    var log: [String] = []
    var completions: [AiJobCompleteParams] = []
    var registrations: [AiWorkerRegisterParams] = []
    var claimGranted = true
    let offerStream: AsyncThrowingStream<AIJobOffer, any Error>
    let offerSink: AsyncThrowingStream<AIJobOffer, any Error>.Continuation
    var completed: (() -> Void)?

    init() {
        (offerStream, offerSink) = AsyncThrowingStream.makeStream()
    }

    private func record(_ s: String) { lock.withLock { log.append(s) } }

    func register(_ params: AiWorkerRegisterParams) async throws -> AIWorkerRegistration {
        lock.withLock { registrations.append(params) }
        record("register")
        return AIWorkerRegistration(workerID: "w1", leaseSeconds: 120, tasks: [])
    }

    func offers(workerID: String) async -> AsyncThrowingStream<AIJobOffer, any Error> {
        record("subscribe \(workerID)")
        return offerStream
    }

    func conditions(_ params: AiWorkerConditionsParams) async throws { record("conditions") }

    func claim(_ params: AiJobClaimParams) async throws -> AIJobClaimResult {
        record("claim \(params.jobID)")
        return AIJobClaimResult(claimed: lock.withLock { claimGranted })
    }

    func progress(_ params: AiJobProgressParams) async throws { record("progress") }

    func complete(_ params: AiJobCompleteParams) async throws -> AIJobCompleteResult {
        let done = lock.withLock { () -> (() -> Void)? in
            completions.append(params)
            log.append("complete \(params.jobID) \(params.status.rawValue)")
            return completed
        }
        done?()
        return AIJobCompleteResult(accepted: true, status: params.status)
    }
}

struct FixedProbe: ModelProbe {
    var value: OnDeviceModelState = .available
    func state() -> OnDeviceModelState { value }
    var contextSize: Int { 4096 }
}

struct FixedSignals: DeviceSignals {
    func snapshot() -> DeviceSnapshot { DeviceSnapshot(onPower: true, idleSeconds: 300) }
}

struct ScriptedRunner: AIJobRunner {
    var outcome = AIJobOutcome(status: .ok, output: AIOutput(summary: AIDocSummary(oneLiner: "Hi.", keySentences: [0])))
    var waitForever = false
    var started: @Sendable () -> Void = {}
    func run(_ job: AIJobOffer, heartbeat: @escaping @Sendable () async -> Void) async throws -> AIJobOutcome {
        started()
        await heartbeat()
        if waitForever { try await Task.sleep(for: .seconds(3600)) }
        return outcome
    }
}

@Suite("On-device worker")
struct WorkerTests {
    func worker(_ t: FakeTransport, runner: ScriptedRunner = ScriptedRunner(), probe: FixedProbe = FixedProbe()) -> OnDeviceAIWorker {
        OnDeviceAIWorker(transport: t, runner: runner, probe: probe, signals: FixedSignals(), generation: "fm-26.4", tick: .seconds(3600))
    }

    /// Waits (up to 20 s, returning at once) for `ok`.
    func eventually(_ ok: () -> Bool) async {
        let deadline = ContinuousClock.now + .seconds(20)
        while !ok(), ContinuousClock.now < deadline { try? await Task.sleep(for: .milliseconds(10)) }
    }

    @Test func registersClaimsRunsAndCompletes() async throws {
        let t = FakeTransport()
        let w = worker(t)
        await w.start()
        t.offerSink.yield(job(.docSummarize, evidence(english)))
        await eventually { t.lock.withLock { !t.completions.isEmpty } }
        await w.stop()
        let reg = try #require(t.registrations.first)
        #expect(reg.onDevice && reg.provider == "apple.foundation-models" && reg.generation == "fm-26.4")
        #expect(reg.conditions.ready && reg.conditions.onPower && reg.conditions.idleSeconds == 300 && reg.contextTokens == 4096)
        let done = try #require(t.completions.first)
        #expect(done.status == .ok && done.output?.summary?.oneLiner == "Hi." && done.retry == nil)
        // The claim itself holds the lease, so the first heartbeat sends no progress yet.
        #expect(t.log == ["register", "subscribe w1", "claim j1", "complete j1 ok"])
    }

    @Test func aLostClaimRunsNothing() async {
        let t = FakeTransport()
        t.claimGranted = false
        let w = worker(t)
        await w.start()
        t.offerSink.yield(job(.docSummarize, evidence(english)))
        await eventually { t.lock.withLock { t.log.contains("claim j1") } }
        await w.stop()
        #expect(t.completions.isEmpty && !t.log.contains("progress"))
    }

    @Test func unavailableModelRegistersNotReadyAndClaimsNothing() async throws {
        let t = FakeTransport()
        let w = worker(t, probe: FixedProbe(value: .appleIntelligenceOff))
        await w.start()
        t.offerSink.yield(job(.docSummarize, evidence(english)))
        await eventually { t.lock.withLock { !t.registrations.isEmpty } }
        try? await Task.sleep(for: .milliseconds(100))
        await w.stop()
        let reg = try #require(t.registrations.first)
        #expect(!reg.conditions.ready && reg.conditions.reason == .disabled)
        #expect(!t.log.contains("claim j1"))
    }

    @Test func stopCancelsTheRunningJobWithoutAnAnswer() async {
        let t = FakeTransport()
        let running = Flag()
        let w = worker(t, runner: ScriptedRunner(waitForever: true, started: { running.set() }))
        await w.start()
        t.offerSink.yield(job(.docSummarize, evidence(english)))
        await eventually { running.isSet }
        await w.stop() // returns: the model call was cancelled
        #expect(t.completions.isEmpty)
    }
}

final class Flag: @unchecked Sendable {
    private let lock = NSLock()
    private var value = false
    func set() { lock.withLock { value = true } }
    var isSet: Bool { lock.withLock { value } }
}
