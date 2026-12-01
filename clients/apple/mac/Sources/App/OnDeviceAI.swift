import Foundation
import PlumbClient
import PlumbIntelligence
import PlumbShell

/// The Mac app's on-device AI worker (AM1 §5.7): it runs while the app runs. At launch it connects to plumbd on a
/// connection of its own and registers as the Foundation Models worker; at quit it stops, and plumbd puts any job it
/// held back in the queue. Settings reads `status` (Apple Intelligence availability in plain words, and what the
/// worker is doing).
@MainActor
enum OnDeviceAI {
    /// What Settings › Intelligence shows.
    static let status = OnDeviceAIStatus()

    private static var worker: OnDeviceAIWorker?
    private static var client: PlumbClient?

    /// A test host runs no worker: it would claim jobs of the daemon a test talks to.
    static func runsWorker(environment: [String: String]) -> Bool {
        environment["XCTestConfigurationFilePath"] == nil
    }

    /// Starts the worker, once per process.
    static func start(arguments: [String] = ProcessInfo.processInfo.arguments, environment: [String: String] = ProcessInfo.processInfo.environment) {
        // Settings › Intelligence reads the model's state through PlumbShell's seam, worker or not (m89-15).
        OnDeviceModelReport.current = status
        guard worker == nil, runsWorker(environment: environment) else { return }
        let options = ShellLaunchOptions.parse(arguments: arguments)
        let client = PlumbClient(configuration: PlumbClientConfiguration(
            endpoint: .unix(path: options.socketPath ?? PlumbClientShellBackend.standardSocketPath()),
            client: ClientInfo(
                name: "plumb-mac-ai-worker",
                version: Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0",
                platform: "macos",
                build: Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "0"
            ),
            capabilities: []
        ))
        let status = status
        let worker = OnDeviceAIWorker.live(client: client) { update in status.apply(update) }
        self.client = client
        self.worker = worker
        Task { await worker.start() }
    }

    /// Stops the worker and closes its connection (the app is quitting).
    static func stop() {
        guard let worker, let client else { return }
        self.worker = nil
        self.client = nil
        Task {
            await worker.stop()
            await client.stop()
        }
    }
}

/// Settings › Intelligence's view of the on-device model (PlumbShell's seam; the status stays PlumbIntelligence's).
extension OnDeviceAIStatus: @retroactive OnDeviceModelReporting {
    public var modelTitle: String { model.title }
    public var modelDetail: String { model.detail }
    public var modelActivity: String? { activity }
    public var modelIsAvailable: Bool { model.isAvailable }
    public var modelNextStep: (title: String, url: URL)? {
        model.action == .openAppleIntelligenceSettings
            ? (OnDeviceModelState.openSettingsTitle, OnDeviceModelState.appleIntelligenceSettingsURL)
            : nil
    }
}
