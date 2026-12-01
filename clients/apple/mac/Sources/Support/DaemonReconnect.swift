import AppKit
import Foundation
import PlumbClient
import PlumbShell
import ServiceManagement

/// What Reconnect Now does in the Mac app (the footer button, the banner and Repository > Reconnect to Background
/// Service). The app is the one that starts plumbd: `DaemonController` registers its LaunchAgent, and launchd keeps
/// it running. So Reconnect Now first makes sure the agent is registered and serving, which starts the daemon when it
/// is not running, then tells the client to stop waiting and try at once. Under `-PlumbSocket` (a daemon of its own)
/// and in a test host `ensureRunning` does nothing, so there it only retries.
@MainActor
enum DaemonReconnect {
    /// The launch's own `ensureRunning`, started once per process (PlumbApp) before any window exists.
    private static var launch: Task<DaemonState, Never>?
    private static var activationObserver: (any NSObjectProtocol)?

    /// Starts making sure plumbd runs, once per process; later calls do nothing.
    static func beginLaunch() {
        guard launch == nil else { return }
        launch = Task.detached { await DaemonController().ensureRunning() }
    }

    /// Gives `connection` its reconnect action and the Login Items shortcut, for the connection of `client`, and
    /// tells it what the launch found (ONB-01): Login Items approval needed, the service failing to start, or a service
    /// the app just replaced with a newer one (ONB-10).
    static func configure(_ connection: ConnectionModel, client: PlumbClient) {
        connection.reconnector = { await run(client: client) }
        connection.openLoginItems = { SMAppService.openSystemSettingsLoginItems() }
        beginLaunch()
        if let launch {
            Task { @MainActor in
                connection.report(service: Self.report(of: await launch.value))
            }
        }
        // Back from System Settings with Plumb turned on: try again at once, as the user expects, instead of waiting
        // for the next back-off step.
        activationObserver = NotificationCenter.default.addObserver(
            forName: NSApplication.didBecomeActiveNotification, object: nil, queue: .main
        ) { _ in
            MainActor.assumeIsolated {
                if connection.serviceProblem == .needsApproval { connection.reconnectNow() }
            }
        }
    }

    static func run(client: PlumbClient) async -> ConnectionModel.ServiceProblem? {
        // The agent calls can block for seconds (launchd), so never on the main actor (`ensureRunning` is concurrent).
        let state = await DaemonController().ensureRunning()
        await client.reconnectNow()
        return report(of: state).problem
    }

    /// What the connection shows for a launch or reconnect result.
    static func report(of state: DaemonState) -> ConnectionModel.ServiceReport {
        switch state {
        case .requiresApproval: .problem(.needsApproval)
        case .failed: .problem(.couldNotStart)
        case .running(_, restarted: true): .restarted
        case .running, .skipped: .fine
        }
    }
}
