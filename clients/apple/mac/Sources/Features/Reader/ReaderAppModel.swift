import AppKit
import Foundation
import os
import PlumbClient
import PlumbRender
import PlumbShell

/// The launch arguments of the reader (APP_DESIGN 4.2, 8.9): `-PlumbSocket` and `-PlumbFixedClock` are the shell's
/// (`ShellLaunchOptions`), `-PlumbOpenDoc` is the reader's.
struct ReaderLaunchOptions: Equatable {
    static let openDocArgument = "-PlumbOpenDoc"

    var shell: ShellLaunchOptions
    /// `-PlumbOpenDoc <plumb:// link | doc uid | path>`: opens a document window at launch.
    var openDoc: DocumentRoute?

    static func parse(arguments: [String]) -> ReaderLaunchOptions {
        var openDoc: DocumentRoute?
        var index = 1
        while index < arguments.count {
            if arguments[index] == openDocArgument, index + 1 < arguments.count {
                openDoc = DocumentRoute(launchValue: arguments[index + 1])
                index += 1
            }
            index += 1
        }
        return ReaderLaunchOptions(shell: .parse(arguments: arguments), openDoc: openDoc)
    }
}

/// The reader's connection to plumbd (AM1 3: the Mac app is a client of plumbd) and what every reader window shares:
/// the launch options, the clock, Open in editor. The client says hello with the capabilities the reader uses.
@MainActor
final class ReaderAppModel {
    /// What the reader tells plumbd it can do (S48): read the checkout path, open files in the editor, render Mermaid.
    static let capabilities: [ClientCapability] = [.localFiles, .openInEditor, .renderMermaid]

    let options: ReaderLaunchOptions
    let client: PlumbClient
    /// The reader's own connection (it has a client of its own): reader windows show it while plumbd is out of reach.
    let connection = ConnectionModel()
    let managesConnection: Bool
    /// Where the `-PlumbOpenDoc` window starts; consumed once.
    private(set) var launchRoute: DocumentRoute?
    private var started = false
    private static let log = Logger(subsystem: "app.plumb.mac", category: "reader")

    init(
        arguments: [String] = ProcessInfo.processInfo.arguments,
        managesConnection: Bool = ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] == nil
    ) {
        let options = ReaderLaunchOptions.parse(arguments: arguments)
        self.options = options
        launchRoute = options.openDoc
        self.managesConnection = managesConnection
        client = PlumbClient(configuration: Self.configuration(for: options.shell))
    }

    static func configuration(for options: ShellLaunchOptions) -> PlumbClientConfiguration {
        PlumbClientConfiguration(
            endpoint: .unix(path: options.socketPath ?? PlumbClientShellBackend.standardSocketPath()),
            client: ClientInfo(
                name: "plumb-mac-reader",
                version: Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0",
                platform: "macos",
                build: Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "0"
            ),
            capabilities: capabilities
        )
    }

    /// The launch route, once: later windows without a route show nothing.
    func takeLaunchRoute() -> DocumentRoute? {
        defer { launchRoute = nil }
        return launchRoute
    }

    /// Starts connecting (once per process). `PlumbClient.start()` only begins the connection and every request waits
    /// for the session (`connectedSession()`), so a second window that returns here at once is safe: its first call
    /// queues until the hello is done.
    func start() async {
        guard !started, managesConnection else { return }
        started = true
        DaemonReconnect.configure(connection, client: client)
        await client.start()
        connection.observe(await client.states())
    }

    func makeWindowModel(
        route: DocumentRoute,
        openWindow: @escaping @MainActor (DocumentRoute) -> Void,
        openTab: (@MainActor (DocumentRoute, _ inBackground: Bool) -> Void)? = nil
    ) -> ReaderWindowModel {
        ReaderWindowModel(route: route, app: self, openWindow: openWindow, openTab: openTab)
    }

    func makeSession(composition: ReaderComposition) -> ReaderSession {
        let clock: any ReaderClock = options.shell.fixedClockInstant.map { FixedReaderClock($0) } ?? SystemReaderClock()
        return ReaderSession(
            backend: PlumbClientReaderBackend(client: client),
            renderer: RenderService(),
            extensions: composition.extensions,
            positions: ReaderAppearanceOptions.launch.freshReader ? EphemeralReadingPositionStore() : UserDefaultsReadingPositionStore(),
            clock: clock,
            // How documents read comes from Settings > General (the View menu writes the same two values).
            context: ReaderAppearanceOptions.launch.freshReader ? .standard : ReaderPreferences.context()
        )
    }

    /// The scope and document a route names: the route's repository (else the first one), its document by uid or path.
    func resolve(_ route: DocumentRoute) async throws -> (scope: Scope, docUID: String, branch: String?) {
        let repos = try await client.api.reposList(ReposListParams()).repos
        guard let repo = repos.first(where: { $0.repoID == route.repoID }) ?? (route.repoID == nil ? repos.first : nil) else {
            throw ReaderRouteError.unknownRepository(route.repoID)
        }
        let scope = route.commit.map { Scope(repoID: repo.repoID, kind: .commit, commit: $0) } ?? Scope(repoID: repo.repoID, kind: .default)
        if let uid = route.docUID {
            return (scope, uid, repo.defaultBranch)
        }
        guard let path = route.path else { throw ReaderRouteError.noDocument }
        let detail = try await client.api.documentsGet(DocumentsGetParams(scope: scope, path: path))
        return (scope, detail.docUID, repo.defaultBranch)
    }

    /// Open in editor: the file in the repository's checkout, in the default editor (only opens; never writes).
    func openInEditor(repoID: String, path: String, line: Int? = nil) {
        let backend = PlumbClientShellBackend(client: client)
        Task { await ShellEditor.open(EditorOpening.Request(repoID: repoID, path: path, line: line), backend: backend) }
    }
}

/// Why a route could not be resolved to a document.
enum ReaderRouteError: Error, Equatable {
    case unknownRepository(String?)
    case noDocument

    /// The sentence the window shows for a failed open: our own wording for route errors, the reader's plain sentence
    /// for what the service answered (never its raw message), a generic line for anything else (never the Swift
    /// description of an error).
    @MainActor static func message(for error: any Error, bundle: Bundle = .main) -> String {
        switch error {
        case let route as ReaderRouteError:
            switch route {
            case let .unknownRepository(id?):
                ReaderText.format("route.unknownRepository.named", id, bundle: bundle)
            case .unknownRepository:
                ReaderText.string("route.unknownRepository", bundle: bundle)
            case .noDocument:
                ReaderText.string("route.noDocument", bundle: bundle)
            }
        case let PlumbClientError.rpc(rpc):
            ReaderError(rpc).message
        case PlumbClientError.connectionLost, PlumbClientError.stopped:
            ReaderError(error).message
        default:
            ReaderText.string("route.failed", bundle: bundle)
        }
    }
}

/// `-PlumbFixedClock` for the reader: every date the screen shows is relative to this instant.
struct FixedReaderClock: ReaderClock {
    let now: Date

    init(_ now: Date) {
        self.now = now
    }
}

/// `-PlumbFreshReader`: reading positions live only as long as the process, so screenshots and UI tests always start
/// at the top of a document.
final class EphemeralReadingPositionStore: ReadingPositionStore {
    private var positions: [String: ReadingPosition] = [:]

    func position(repoID: String, docUID: String) -> ReadingPosition? {
        positions["\(repoID).\(docUID)"]
    }

    func save(_ position: ReadingPosition, repoID: String, docUID: String) {
        positions["\(repoID).\(docUID)"] = position
    }
}
