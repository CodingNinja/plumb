import AppKit
import Darwin
import Foundation
import OSLog
import ServiceManagement

/// What the app found when it made sure `plumbd` runs.
nonisolated enum DaemonState: Equatable, Sendable {
    /// Serving on its socket. `restarted` is true when the app replaced a daemon older than the bundled binary.
    case running(pid: pid_t, restarted: Bool)
    /// The user turned Plumb off in System Settings › General › Login Items; only they can turn it back on.
    case requiresApproval
    /// Not managed: the app runs as a test host, or was pointed at a daemon of its own with `-PlumbSocket`.
    case skipped
    case failed(String)
}

/// Registers the bundled `plumbd` as a per-user LaunchAgent with `SMAppService` and keeps it current (AM1 §3, V58).
///
/// The agent's plist (`Contents/Library/LaunchAgents/app.plumb.plumbd.plist`) has `KeepAlive`, so launchd starts
/// plumbd at login and whenever it exits, and the daemon outlives the app. After an update replaces the app, the
/// running daemon is older than the bundled binary; the app then registers the agent again, which stops the old
/// daemon and starts the new binary.
///
/// A helper that is slow to answer is not restarted while it is alive: on a busy Mac the first start (opening the
/// databases) can take over a minute, and registering again would kill it mid-start. Only a helper that isn't
/// running at all (launchd refused or dropped it, V58) is registered again. If launchd still does not start it (the
/// first launch after an update), the app runs the helper itself for that session (`OwnDaemon`, decisions/fp-03-*).
///
/// Nonisolated, and `ensureRunning` is `@concurrent`: the `SMAppService` calls block for seconds when launchd is busy
/// and the socket wait lasts minutes while a helper is starting, so none of it may run on the main actor (ONB-06).
nonisolated final class DaemonController: Sendable {
    static let plistName = "app.plumb.plumbd.plist"

    private let bundleURL: URL
    private let logger = Logger(subsystem: "app.plumb.mac", category: "daemon")

    init(bundleURL: URL = Bundle.main.bundleURL) {
        self.bundleURL = bundleURL
    }

    /// The helper binary the agent runs.
    var helperURL: URL {
        bundleURL.appending(path: "Contents/Helpers/plumbd")
    }

    /// The agent plist as bundled (its label carries the worktree id in Debug builds).
    var plistURL: URL {
        bundleURL.appending(path: "Contents/Library/LaunchAgents/\(Self.plistName)")
    }

    /// Registers the agent if needed, waits for plumbd's socket and replaces a daemon older than the bundled binary.
    /// When launchd will not start the bundled helper (the first launch after an update, V58), the app runs plumbd
    /// itself for this session. The steps come from `DaemonLaunchPlan.next`; this only carries them out.
    @concurrent func ensureRunning() async -> DaemonState {
        if ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] != nil {
            return .skipped
        }
        // `-PlumbSocket` names the daemon to talk to (UI tests and screenshots run against `plumbd -mode demo`), so the
        // user's LaunchAgent is neither registered nor restarted: the SMAppService calls below block the main actor for
        // seconds, and for much longer when launchd is busy, which kept the first window from showing.
        if ProcessInfo.processInfo.arguments.contains("-PlumbSocket") {
            return .skipped
        }
        let service = SMAppService.agent(plistName: Self.plistName)
        var facts = DaemonLaunchPlan.Facts(registration: Self.registration(of: service))
        if facts.registration == .requiresApproval {
            logger.notice("plumbd needs approval in Login Items")
            return .requiresApproval
        }
        let socket: String
        let arguments: [String]
        do {
            (socket, arguments) = try agentLaunch()
        } catch {
            return .failed("agent plist: \(error.localizedDescription)")
        }
        // A pid the next look must not count: the old daemon being replaced, until it has gone.
        var exclude: pid_t?
        // Each step either finishes or changes what the next one sees; the plan allows at most nine steps.
        for _ in 0..<16 {
            switch DaemonLaunchPlan.next(facts) {
            case .register:
                facts.submitted = true
                do {
                    try service.register()
                } catch {
                    logger.error("registering plumbd failed: \(error.localizedDescription, privacy: .public)")
                    return .failed("register: \(error.localizedDescription)")
                }
                facts.registration = Self.registration(of: service)
            case .look:
                facts.serving = serving(await waitForPeer(socket: socket, other: exclude))
            case .replace(let pid):
                logger.notice("plumbd pid \(pid) predates the bundled binary; restarting it")
                await reRegister(service)
                exclude = pid
                facts.reRegistered = true
                facts.serving = nil
            case .registerAgain:
                // No helper is running: launchd drops a job whose helper failed its launch constraint (the app was
                // replaced and the daemon restarted before this launch); registering again submits the job anew.
                logger.notice("plumbd is not serving on \(socket, privacy: .public); registering it again")
                await reRegister(service)
                facts.reRegistered = true
                facts.serving = nil
            case .stopLeftover(let pid):
                logger.notice("plumbd pid \(pid) is a copy an earlier app run started itself; stopping it")
                await stopLeftover(pid: pid, socket: socket)
                facts.stoppedLeftover = true
                facts.serving = nil
            case .runOwnCopy:
                // V58: in the first app process after an update launchd refuses the new helper ("Launch Constraint
                // Violation") until every process of the new build has quit. The registration stays, so the next
                // launch hands plumbd back to launchd; for this session the app runs the same helper itself.
                logger.notice("launchd did not start plumbd; running it from the app for this session (V58)")
                do {
                    try OwnDaemon.shared.start(helper: helperURL, arguments: arguments, logger: logger)
                } catch {
                    logger.error("running plumbd from the app failed: \(error.localizedDescription, privacy: .public)")
                }
                facts.ranOwnCopy = true
                facts.serving = nil
            case .finish(let state):
                if case .failed(let why) = state {
                    logger.error("plumbd: \(why, privacy: .public)")
                }
                return state
            }
        }
        return .failed("plumbd did not settle")
    }

    private static func registration(of service: SMAppService) -> DaemonLaunchPlan.Registration {
        switch service.status {
        case .enabled: .registered
        case .requiresApproval: .requiresApproval
        case .notRegistered, .notFound: .notRegistered
        @unknown default: .notRegistered
        }
    }

    /// What is serving the socket, as the plan sees it.
    private func serving(_ pid: pid_t?) -> DaemonLaunchPlan.Serving {
        guard let pid else { return .nothing }
        if OwnDaemon.shared.pid != pid, OwnDaemon.isRecordedCopy(pid: pid) {
            return .leftoverCopy(pid)
        }
        return isOlderThanHelper(pid: pid) ? .older(pid) : .bundled(pid)
    }

    /// Unregistering stops the job (launchd sends SIGTERM, a graceful shutdown) and registering again submits it with
    /// the bundled binary.
    ///
    /// Measured on macOS 26 (decisions/verify/V58.md): in the first app process after the bundle was replaced,
    /// launchd still holds the old launch constraint ("needs LWCR update") and refuses the new helper with a Launch
    /// Constraint Violation, whatever the signing and however often this retries. It starts once every process
    /// of the new build has quit and the app runs again; until then the plan runs plumbd from the app.
    ///
    /// Seam (V58 fix a): once Sparkle is built, its will-relaunch hook in the old app unregisters the agent first.
    @concurrent private func reRegister(_ service: SMAppService) async {
        do {
            try await service.unregister()
            try service.register()
        } catch {
            logger.error("re-registering plumbd failed: \(error.localizedDescription, privacy: .public)")
        }
    }

    /// Stops a plumbd an earlier app process ran itself (it was force-quit and left it behind), so launchd can serve
    /// the socket again. Waits up to 10 s for the socket to come free.
    @concurrent private func stopLeftover(pid: pid_t, socket: String) async {
        kill(pid, SIGTERM)
        let start = ContinuousClock.now
        while ContinuousClock.now - start < .seconds(10), Self.peerPID(socket: socket) == pid {
            try? await Task.sleep(for: .milliseconds(100))
        }
        OwnDaemon.forgetRecordedCopy()
    }

    /// The socket plumbd serves and the arguments the agent starts it with. The socket is `<data>/run/plumb.sock`,
    /// where `<data>` is the agent's `-data` argument, else the default plumbd uses (the user's Application
    /// Support/Plumb). The arguments leave out the program name, so a copy the app runs itself uses the same data
    /// folder and socket as the agent would.
    func agentLaunch() throws -> (socket: String, arguments: [String]) {
        let data = try Data(contentsOf: plistURL)
        let plist = try PropertyListSerialization.propertyList(from: data, format: nil) as? [String: Any]
        let args = plist?["ProgramArguments"] as? [String] ?? []
        let arguments = Array(args.dropFirst())
        if let flag = args.firstIndex(of: "-data"), args.indices.contains(flag + 1) {
            let socket = URL(filePath: args[flag + 1]).appending(path: "run/plumb.sock").path(percentEncoded: false)
            return (socket, arguments)
        }
        let support = try FileManager.default.url(
            for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: false
        )
        return (support.appending(path: "Plumb/run/plumb.sock").path(percentEncoded: false), arguments)
    }

    /// Polls the socket until a process other than `other` accepts on it. After `grace` it gives up as soon as no
    /// process started from the bundled helper is alive (nothing is coming), but keeps waiting while one is still
    /// starting, up to `limit`, the deadline that catches a helper that hangs.
    @concurrent private func waitForPeer(
        socket: String, other: pid_t?, grace: Duration = .seconds(10), limit: Duration = .seconds(180)
    ) async -> pid_t? {
        let start = ContinuousClock.now
        var lastCheck = start
        var toldStarting = false
        while ContinuousClock.now - start < limit {
            if let pid = Self.peerPID(socket: socket), pid != other {
                return pid
            }
            let now = ContinuousClock.now
            if now - start >= grace, now - lastCheck >= .seconds(1) {
                lastCheck = now
                let starting = helperPIDs().filter { $0 != other }
                guard let helper = starting.first else { return nil }
                if !toldStarting {
                    toldStarting = true
                    logger.notice("plumbd pid \(helper) is still starting; waiting for it instead of restarting it")
                }
            }
            try? await Task.sleep(for: .milliseconds(100))
        }
        logger.error("plumbd did not answer within \(limit.components.seconds) s")
        return nil
    }

    /// The pids of this user's processes started from the bundled helper file (same device and inode), so another
    /// build's plumbd (a worktree, a test) never counts.
    private func helperPIDs() -> [pid_t] {
        var info = stat()
        guard stat(helperURL.path(percentEncoded: false), &info) == 0 else { return [] }
        let device = UInt64(UInt32(bitPattern: info.st_dev))
        let inode = UInt64(info.st_ino)
        let needed = proc_listpids(UInt32(PROC_UID_ONLY), UInt32(getuid()), nil, 0)
        guard needed > 0 else { return [] }
        var pids = [pid_t](repeating: 0, count: Int(needed) / MemoryLayout<pid_t>.stride + 32)
        let filled = pids.withUnsafeMutableBytes { raw in
            proc_listpids(UInt32(PROC_UID_ONLY), UInt32(getuid()), raw.baseAddress, Int32(raw.count))
        }
        guard filled > 0 else { return [] }
        return pids.prefix(Int(filled) / MemoryLayout<pid_t>.stride).filter { pid in
            guard pid > 0 else { return false }
            var name = [CChar](repeating: 0, count: 64)
            let length = proc_name(pid, &name, UInt32(name.count))
            guard length > 0,
                  String(decoding: name.prefix(Int(length)).map { UInt8(bitPattern: $0) }, as: UTF8.self)
                  == helperURL.lastPathComponent,
                  let running = Self.executableIdentity(pid: pid) else { return false }
            return running.device == device && running.inode == inode
        }
    }

    /// True when the running process was not started from the bundled helper file. Updates (Sparkle's unzip, ditto, a
    /// Finder drag) keep the build's modification date, so only file identity tells: the process's executable
    /// mapping has the device and inode it was launched from, and a replaced helper is a different file.
    private func isOlderThanHelper(pid: pid_t) -> Bool {
        guard let running = Self.executableIdentity(pid: pid) else { return false }
        var info = stat()
        guard stat(helperURL.path(percentEncoded: false), &info) == 0 else { return false }
        return running.inode != UInt64(info.st_ino) || running.device != UInt64(UInt32(bitPattern: info.st_dev))
    }

    /// Device and inode of the file the process's first (text) mapping comes from.
    static func executableIdentity(pid: pid_t) -> (device: UInt64, inode: UInt64)? {
        var info = proc_regionwithpathinfo()
        let size = Int32(MemoryLayout<proc_regionwithpathinfo>.size)
        guard proc_pidinfo(pid, PROC_PIDREGIONPATHINFO, 0, &info, size) == size else { return nil }
        let st = info.prp_vip.vip_vi.vi_stat
        return (UInt64(st.vst_dev), UInt64(st.vst_ino))
    }

    /// The pid of the process serving the Unix socket at `socket`, or nil if nothing accepts there.
    static func peerPID(socket path: String) -> pid_t? {
        let fd = Darwin.socket(AF_UNIX, SOCK_STREAM, 0)
        guard fd >= 0 else { return nil }
        defer { close(fd) }
        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)
        let bytes = Array(path.utf8)
        let capacity = MemoryLayout.size(ofValue: addr.sun_path)
        guard bytes.count < capacity else { return nil }
        withUnsafeMutableBytes(of: &addr.sun_path) { raw in
            raw.copyBytes(from: bytes)
            raw[bytes.count] = 0
        }
        addr.sun_len = UInt8(MemoryLayout<sockaddr_un>.size)
        let connected = withUnsafePointer(to: &addr) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                connect(fd, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }
        guard connected == 0 else { return nil }
        var pid: pid_t = 0
        var length = socklen_t(MemoryLayout<pid_t>.size)
        guard getsockopt(fd, SOL_LOCAL, LOCAL_PEERPID, &pid, &length) == 0 else { return nil }
        return pid
    }
}

/// What `DaemonController.ensureRunning` does next, decided from what it has seen so far (V58, fp-03). Pure: no
/// launchd, no processes, so every case is unit-tested (DaemonUpdateTests).
///
/// The cases that matter:
/// - Fresh install: not registered → register → look → the bundled helper serves.
/// - Same build: registered → look → the bundled helper serves.
/// - Replaced bundle, old daemon still running: look → an older daemon serves → replace it (unregister and register)
///   → look → the new helper serves.
/// - Replaced bundle, launchd refuses the new helper (V58): … → replace → look → nothing serves → run the bundled
///   helper as the app's own child for this session, with the agent's arguments (same data folder, same socket);
///   the registration stays, so the next launch, after every process of the new build has quit, is launchd's again.
nonisolated enum DaemonLaunchPlan {
    enum Registration: Equatable, Sendable {
        case notRegistered
        case registered
        case requiresApproval
    }

    /// What serves plumbd's socket.
    enum Serving: Equatable, Sendable {
        case nothing
        /// Started from this app's helper file: the agent, or the copy this app process runs itself.
        case bundled(pid_t)
        /// Started from a helper file an update has since replaced.
        case older(pid_t)
        /// A copy an earlier app process ran itself and left behind (it was force-quit).
        case leftoverCopy(pid_t)
    }

    struct Facts: Equatable, Sendable {
        var registration: Registration
        /// Nil until the controller has looked at the socket since its last change.
        var serving: Serving?
        /// This launch has registered the agent for the first time.
        var submitted = false
        /// This launch has unregistered and registered the agent again.
        var reRegistered = false
        /// This launch has stopped a copy an earlier app process left behind.
        var stoppedLeftover = false
        /// This launch has started plumbd as its own child.
        var ranOwnCopy = false

        init(
            registration: Registration, serving: Serving? = nil, submitted: Bool = false, reRegistered: Bool = false,
            stoppedLeftover: Bool = false, ranOwnCopy: Bool = false
        ) {
            self.registration = registration
            self.serving = serving
            self.submitted = submitted
            self.reRegistered = reRegistered
            self.stoppedLeftover = stoppedLeftover
            self.ranOwnCopy = ranOwnCopy
        }
    }

    enum Step: Equatable, Sendable {
        /// Register the agent (`SMAppService.register`).
        case register
        /// Wait for plumbd's socket and say who serves it.
        case look
        /// Unregister and register again, which stops this older daemon and submits the bundled helper.
        case replace(pid_t)
        /// Nothing serves: unregister and register again, which submits the job anew.
        case registerAgain
        /// Stop a copy an earlier app process left behind, so launchd can serve again.
        case stopLeftover(pid_t)
        /// launchd will not start the helper this session: run it as the app's own child.
        case runOwnCopy
        case finish(DaemonState)
    }

    static func next(_ facts: Facts) -> Step {
        switch facts.registration {
        case .requiresApproval:
            return .finish(.requiresApproval)
        case .notRegistered where facts.submitted:
            return .finish(.failed("registering plumbd did not take"))
        case .notRegistered:
            return .register
        case .registered:
            break
        }
        guard let serving = facts.serving else { return .look }
        switch serving {
        case .bundled(let pid):
            return .finish(.running(pid: pid, restarted: facts.reRegistered))
        case .older(let pid):
            return facts.reRegistered ? .finish(.failed("an older plumbd (pid \(pid)) kept serving")) : .replace(pid)
        case .leftoverCopy(let pid):
            return facts.stoppedLeftover ? .finish(.failed("plumbd pid \(pid) did not stop")) : .stopLeftover(pid)
        case .nothing:
            if !facts.reRegistered { return .registerAgain }
            if !facts.ranOwnCopy { return .runOwnCopy }
            return .finish(.failed("plumbd is not serving"))
        }
    }
}

/// The plumbd this app process runs itself when launchd will not (V58). It stops when the app quits, so the next
/// launch hands plumbd back to launchd. Its pid and start time are recorded, so a launch after a force quit (which
/// leaves it running) can tell it apart from the agent and stop it.
nonisolated final class OwnDaemon: @unchecked Sendable {
    static let shared = OwnDaemon()
    private static let recordKey = "PlumbDaemonOwnCopy"

    private let lock = NSLock()
    private var process: Process?
    private var quitObserver: (any NSObjectProtocol)?

    /// The running copy's pid, if this app process runs one.
    var pid: pid_t? {
        lock.withLock { process.flatMap { $0.isRunning ? $0.processIdentifier : nil } }
    }

    func start(helper: URL, arguments: [String], logger: Logger) throws {
        try lock.withLock {
            if let process, process.isRunning { return }
            let child = Process()
            child.executableURL = helper
            child.arguments = arguments
            child.standardInput = FileHandle.nullDevice
            child.standardOutput = FileHandle.nullDevice
            child.standardError = FileHandle.nullDevice
            child.terminationHandler = { ended in
                logger.notice("plumbd run by the app exited, status \(ended.terminationStatus)")
            }
            try child.run()
            process = child
            if let started = Self.startTime(pid: child.processIdentifier) {
                UserDefaults.standard.set("\(child.processIdentifier) \(started)", forKey: Self.recordKey)
            }
            if quitObserver == nil {
                quitObserver = NotificationCenter.default.addObserver(
                    forName: NSApplication.willTerminateNotification, object: nil, queue: nil
                ) { [weak self] _ in self?.stop() }
            }
        }
    }

    /// Asks the copy to shut down (SIGTERM, plumbd's graceful stop). Called when the app quits.
    func stop() {
        lock.withLock {
            guard let process, process.isRunning else { return }
            kill(process.processIdentifier, SIGTERM)
        }
    }

    /// True when `pid` is the copy an earlier app process recorded and it is still that process (same start time).
    static func isRecordedCopy(pid: pid_t) -> Bool {
        guard let record = UserDefaults.standard.string(forKey: recordKey),
              let started = startTime(pid: pid) else { return false }
        return record == "\(pid) \(started)"
    }

    static func forgetRecordedCopy() {
        UserDefaults.standard.removeObject(forKey: recordKey)
    }

    /// The process's start time in microseconds since 1970, which tells a pid's process from a later one reusing it.
    private static func startTime(pid: pid_t) -> UInt64? {
        var info = proc_bsdinfo()
        let size = Int32(MemoryLayout<proc_bsdinfo>.size)
        guard proc_pidinfo(pid, PROC_PIDTBSDINFO, 0, &info, size) == size else { return nil }
        return info.pbi_start_tvsec * 1_000_000 + info.pbi_start_tvusec
    }
}
