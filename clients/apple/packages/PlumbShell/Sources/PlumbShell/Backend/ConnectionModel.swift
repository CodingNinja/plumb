import AppKit
import Foundation
import Observation
import PlumbClient

/// Where the shell's connection to plumbd stands, for the window footer and the menu bar (APP_DESIGN 4.5.24).
/// It only mirrors `PlumbClient.states()`; the client owns back-off and resume, so views never retry anything.
@MainActor
@Observable
public final class ConnectionModel {
    public enum Status: Equatable, Sendable {
        /// Opening the first connection.
        case connecting
        /// A session is open.
        case connected
        /// The session dropped; attempt `attempt` is under way or waiting for its back-off.
        case reconnecting(attempt: Int)
        /// The client will not try again.
        case stopped(PlumbStopReason)
    }

    /// Something the app can name about why the service is not running, beyond "can't reach it".
    public enum ServiceProblem: Equatable, Sendable {
        /// The user turned Plumb off in System Settings > General > Login Items; only they can turn it back on.
        case needsApproval
        /// The app could not register or start the service (the log has why); Try Again may help, else reopening Plumb.
        case couldNotStart
    }

    /// What the app learned when it made sure the service runs (at launch, or on Reconnect Now).
    public enum ServiceReport: Equatable, Sendable {
        /// Running as expected (or not managed by the app).
        case fine
        /// The app replaced an older service with the one it ships (after an update).
        case restarted
        case problem(ServiceProblem)

        public var problem: ServiceProblem? {
            if case let .problem(problem) = self { return problem }
            return nil
        }
    }

    /// A short, passing note in the sidebar footer about something that changed by itself (ONB-10), so data that
    /// refreshes after it never changes without a reason shown.
    public enum Notice: Equatable, Sendable {
        /// The session is back after the service was out of reach long enough to say so.
        case reconnected
        /// The app started a newer copy of the service it ships.
        case updated
    }

    /// How long a `Notice` stays.
    public static let noticeDuration: TimeInterval = 6

    /// What the footer, the pane banner and the menu say, derived from `status` and the clock.
    public enum Presentation: Equatable, Sendable {
        case connected
        /// Opening the first connection, or a drop that is young enough to be a restart: no alarm yet.
        case connecting
        /// Cannot reach the service; the client is backing off or trying again.
        case offline
        /// The client will not try again (`status` has the reason).
        case stopped
    }

    /// A drop younger than this reads as "Connecting…", not "Can't reach": a daemon restart or a launch takes seconds.
    public static let quietPeriod: TimeInterval = 3
    /// After this long offline the footer says what to do next.
    public static let longOfflineAfter: TimeInterval = 60

    public private(set) var status: Status = .connecting

    /// True once a session has opened since the model started; tells a first connect from a reconnect.
    public private(set) var hasConnected = false

    /// When the next attempt starts, while the client waits out its back-off; nil while an attempt is under way.
    public private(set) var retryAt: Date?

    /// When the shell lost the service (or first failed to reach it); nil while connected.
    public private(set) var offlineSince: Date?

    /// True while the app's own reconnect action (start the service if it is not running, then retry) is running.
    public private(set) var isRestarting = false

    /// Why the service cannot start, once a reconnect found out; cleared when a session opens.
    public private(set) var serviceProblem: ServiceProblem?

    /// The clock the countdown and the long-offline rule read; tests set it.
    @ObservationIgnored public var now: @MainActor () -> Date = { Date() }

    /// What Reconnect Now does besides telling the client to stop waiting: the Mac app starts plumbd when it is not
    /// running. Returns the problem it found, if any. Nil (the default) leaves the button and the menu item off.
    @ObservationIgnored public var reconnector: (@MainActor () async -> ServiceProblem?)?

    /// Opens System Settings > General > Login Items (for `ServiceProblem.needsApproval`).
    @ObservationIgnored public var openLoginItems: (@MainActor () -> Void)?

    /// Show Log: reveals plumbd.log in Finder. The Mac app reveals it in Finder; tests inject their own.
    @ObservationIgnored public var logOpening = LogOpening(reveal: { NSWorkspace.shared.activateFileViewerSelecting([$0]) })

    /// Reveals the log; false when there is no log file yet.
    @MainActor public func showLog() -> Bool { logOpening.show() }

    @ObservationIgnored private var task: Task<Void, Never>?

    /// The latest notice and when it was posted; `notice` hides it after `noticeDuration`.
    public private(set) var postedNotice: (notice: Notice, at: Date)?

    public init() {}

    /// The notice to show now, if one is recent.
    public var notice: Notice? {
        guard status == .connected, let posted = postedNotice, now().timeIntervalSince(posted.at) < Self.noticeDuration else { return nil }
        return posted.notice
    }

    /// Takes what the app found about the service (ONB-01, ONB-10). A problem shows at once instead of the quiet
    /// "Connecting…" a slow start gets; it clears when a session opens.
    public func report(service report: ServiceReport) {
        switch report {
        case .fine: break
        case .restarted: postedNotice = (.updated, now())
        case let .problem(problem):
            if status != .connected { serviceProblem = problem }
        }
    }

    isolated deinit {
        task?.cancel()
    }

    /// Mirrors `states` until it ends or `stopObserving()` is called.
    public func observe(_ states: AsyncStream<PlumbConnectionState>) {
        task?.cancel()
        task = Task { [weak self] in
            for await state in states {
                guard let self else { return }
                apply(state)
            }
        }
    }

    public func stopObserving() {
        task?.cancel()
        task = nil
    }

    /// Maps one client state to a status.
    public func apply(_ state: PlumbConnectionState) {
        switch state {
        case .idle:
            retryAt = nil
            status = hasConnected ? .reconnecting(attempt: 1) : .connecting
        case let .connecting(attempt):
            retryAt = nil
            status = hasConnected || attempt > 1 ? .reconnecting(attempt: attempt) : .connecting
        case .connected:
            // Back after a drop the user was shown: say so briefly, then the screens refresh with a reason.
            if hasConnected, secondsOffline >= Self.quietPeriod {
                postedNotice = (.reconnected, now())
            }
            hasConnected = true
            status = .connected
            retryAt = nil
            offlineSince = nil
            serviceProblem = nil
        case let .waitingToReconnect(attempt, delay, _):
            let moment = now()
            retryAt = moment.addingTimeInterval(Self.seconds(of: delay))
            offlineSince = offlineSince ?? moment
            status = .reconnecting(attempt: attempt)
        case let .stopped(reason):
            retryAt = nil
            status = .stopped(reason)
        }
        if status != .connected, offlineSince == nil {
            offlineSince = now()
        }
    }

    private static func seconds(of duration: Duration) -> TimeInterval {
        let parts = duration.components
        return TimeInterval(parts.seconds) + TimeInterval(parts.attoseconds) / 1e18
    }

    // MARK: Presentation

    /// How the connection reads right now (the footer, the pane and the menu all follow it).
    public var presentation: Presentation {
        switch status {
        case .connected: .connected
        case .stopped: .stopped
        case .connecting: serviceProblem == nil ? .connecting : .offline
        case .reconnecting: secondsOffline < Self.quietPeriod && serviceProblem == nil ? .connecting : .offline
        }
    }

    /// Seconds since the service was lost; 0 while connected.
    public var secondsOffline: TimeInterval {
        offlineSince.map { max(0, now().timeIntervalSince($0)) } ?? 0
    }

    /// True once the service has been out of reach for over a minute.
    public var isLongOffline: Bool { secondsOffline >= Self.longOfflineAfter }

    /// Whole seconds until the next attempt, rounded up; nil when no wait is under way. 0 means "now".
    public var secondsUntilRetry: Int? {
        guard let retryAt else { return nil }
        return max(0, Int(retryAt.timeIntervalSince(now()).rounded(.up)))
    }

    /// True while an attempt (or the reconnect action) is under way: the control shows a spinner.
    public var isBusy: Bool {
        if isRestarting { return true }
        switch status {
        case .connecting: return true
        case .reconnecting: return retryAt == nil
        case .connected, .stopped: return false
        }
    }

    /// True when Reconnect Now would do something: the client is backing off (or the service needs starting).
    public var canReconnect: Bool {
        guard reconnector != nil, !isRestarting else { return false }
        if case .reconnecting = status { return true }
        return false
    }

    /// Reconnect Now: starts the service when the app can and it is not running, ends the back-off wait and tries at
    /// once. Does nothing when `canReconnect` is false.
    public func reconnectNow() {
        guard canReconnect, let reconnector else { return }
        isRestarting = true
        Task { [weak self] in
            let problem = await reconnector()
            guard let self else { return }
            isRestarting = false
            if status != .connected { serviceProblem = problem }
        }
    }

    /// One sentence for the window's detail pane and the stopped footer; says what to do next only when the user can
    /// do something.
    public var footerText: LocalizedStringResource {
        switch status {
        case .connecting, .reconnecting:
            ShellText.resource("connection.connecting", table: ShellText.connectionTable)
        case .connected: ShellText.resource("connection.connected", table: ShellText.connectionTable)
        case let .stopped(reason):
            switch reason {
            case .requested: ShellText.resource("connection.stopped.requested", table: ShellText.connectionTable)
            case .refused: ShellText.resource("connection.stopped.refused", table: ShellText.connectionTable)
            case .helloRejected: ShellText.resource("connection.stopped.rejected", table: ShellText.connectionTable)
            }
        }
    }

    /// True while the shell has no live session (the footer shows the state and models keep what they have).
    public var isOffline: Bool {
        status != .connected
    }
}

extension ShellText {
    /// The table of `Resources/Connection.xcstrings`.
    static let connectionTable = "Connection"
}
