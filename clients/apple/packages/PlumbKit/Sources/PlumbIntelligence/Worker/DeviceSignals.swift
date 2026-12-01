import Foundation
import FoundationModels
#if os(macOS)
    import AppKit
    import CoreGraphics
    import IOKit.ps
#endif

/// Power and idle state now, reported to plumbd. The v1 scheduler ignores both (it runs every job once the model is ready); they are kept for the Low Power Mode rules to come.
public struct DeviceSnapshot: Hashable, Sendable {
    public var onPower: Bool
    /// Seconds since the last keyboard, mouse or trackpad input.
    public var idleSeconds: Int

    public init(onPower: Bool, idleSeconds: Int) {
        self.onPower = onPower
        self.idleSeconds = idleSeconds
    }
}

/// Reads power and idle state.
public protocol DeviceSignals: Sendable {
    func snapshot() -> DeviceSnapshot
}

/// Tells the worker when the Mac has woken from sleep, so it re-reads the model's availability at once instead of
/// waiting for the next 30-second check. Injectable so a test can wake the worker by hand.
public protocol WakeSource: Sendable {
    /// One element per wake. Ends when the consumer stops listening.
    func wakes() -> AsyncStream<Void>
}

/// This Mac: `NSWorkspace.didWakeNotification`.
public struct SystemWakeSource: WakeSource {
    public init() {}

    public func wakes() -> AsyncStream<Void> {
        #if os(macOS)
            AsyncStream { continuation in
                nonisolated(unsafe) let token = NSWorkspace.shared.notificationCenter.addObserver(
                    forName: NSWorkspace.didWakeNotification, object: nil, queue: nil
                ) { _ in continuation.yield() }
                continuation.onTermination = { _ in NSWorkspace.shared.notificationCenter.removeObserver(token) }
            }
        #else
            AsyncStream { $0.finish() }
        #endif
    }
}

/// A wake source driven by hand (tests, previews).
public final class ManualWakeSource: WakeSource, @unchecked Sendable {
    private let lock = NSLock()
    private var continuations: [UUID: AsyncStream<Void>.Continuation] = [:]

    public init() {}

    public func wake() {
        lock.lock()
        let all = Array(continuations.values)
        lock.unlock()
        for continuation in all { continuation.yield() }
    }

    public func wakes() -> AsyncStream<Void> {
        AsyncStream { continuation in
            let id = UUID()
            lock.lock()
            continuations[id] = continuation
            lock.unlock()
            continuation.onTermination = { [weak self] _ in
                guard let self else { return }
                lock.lock()
                continuations[id] = nil
                lock.unlock()
            }
        }
    }
}

/// Reads the model's availability and context window.
public protocol ModelProbe: Sendable {
    func state() -> OnDeviceModelState
    /// The context window, read at runtime.
    var contextSize: Int { get }
}

/// This Mac: IOKit's power source and the HID idle time.
public struct SystemDeviceSignals: DeviceSignals {
    public init() {}

    public func snapshot() -> DeviceSnapshot {
        #if os(macOS)
            DeviceSnapshot(onPower: Self.onACPower(), idleSeconds: Self.idleSeconds())
        #else
            DeviceSnapshot(onPower: false, idleSeconds: 0)
        #endif
    }

    #if os(macOS)
        /// A Mac with no battery is always on power.
        static func onACPower() -> Bool {
            guard let info = IOPSCopyPowerSourcesInfo()?.takeRetainedValue(),
                  let type = IOPSGetProvidingPowerSourceType(info)?.takeUnretainedValue() as String?
            else { return true }
            return type == "AC Power"
        }

        static func idleSeconds() -> Int {
            // kCGAnyInputEventType (~0): the time since any input event in the login session.
            guard let any = CGEventType(rawValue: ~0) else { return 0 }
            let seconds = CGEventSource.secondsSinceLastEventType(.combinedSessionState, eventType: any)
            return seconds.isFinite ? max(0, Int(seconds)) : 0
        }
    #endif
}

/// Apple's system model.
public struct SystemModelProbe: ModelProbe {
    public init() {}

    public func state() -> OnDeviceModelState {
        Self.state(of: SystemLanguageModel.default.availability)
    }

    public var contextSize: Int { SystemLanguageModel.default.contextSize }

    static func state(of availability: SystemLanguageModel.Availability) -> OnDeviceModelState {
        switch availability {
        case .available: .available
        case .unavailable(.deviceNotEligible): .deviceNotSupported
        case .unavailable(.appleIntelligenceNotEnabled): .appleIntelligenceOff
        case .unavailable(.modelNotReady): .modelDownloading
        case .unavailable: .modelDownloading
        }
    }
}
