import Foundation
import PlumbCore

/// Everything a shell view or model needs from its host, in one value, so the Mac app stays thin and every view
/// takes one argument (m7a-13's ShellWindowRoot, m7a-10's menu bar panel).
public struct ShellEnvironment: Sendable {
    public var backend: any ShellBackend
    /// The only source of "now" (S14): models and views never call `Date()`.
    public var clock: any PlumbClock
    /// The `UserDefaults` suite for per-device shell settings (lens default and so on); nil is the standard
    /// defaults. Tests pass a unique suite name.
    public var defaultsSuiteName: String?
    public var writeMeta: WriteMetaFactory
    /// Nil when the host has no reader window: Open and doc-level Verify are then absent.
    public var documentOpening: DocumentOpening?
    /// Nil when the host cannot open files in an editor: Open in Editor is then absent.
    public var editorOpening: EditorOpening?
    public var launchOptions: ShellLaunchOptions
    /// Starts adding a repository (File > Add Repository…, the welcome pane's button). Nil until the host has the flow:
    /// the welcome pane then says it is coming instead of showing a button that does nothing (ONB-02; qa-12 sets it).
    public var addRepository: (@MainActor @Sendable () -> Void)?

    public init(
        backend: any ShellBackend,
        clock: any PlumbClock,
        defaultsSuiteName: String? = nil,
        writeMeta: WriteMetaFactory = WriteMetaFactory(),
        documentOpening: DocumentOpening? = nil,
        editorOpening: EditorOpening? = nil,
        launchOptions: ShellLaunchOptions = ShellLaunchOptions(),
        addRepository: (@MainActor @Sendable () -> Void)? = nil
    ) {
        self.addRepository = addRepository
        self.backend = backend
        self.clock = clock
        self.defaultsSuiteName = defaultsSuiteName
        self.writeMeta = writeMeta
        self.documentOpening = documentOpening
        self.editorOpening = editorOpening
        self.launchOptions = launchOptions
    }

    /// The defaults for `defaultsSuiteName` (the standard defaults when nil, or when the suite name is invalid).
    public func makeDefaults() -> UserDefaults {
        defaultsSuiteName.flatMap { UserDefaults(suiteName: $0) } ?? .standard
    }
}
