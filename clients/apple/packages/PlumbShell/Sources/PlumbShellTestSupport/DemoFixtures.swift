import Foundation

/// Finds the committed demo world (`fixtures-demo/` at the checkout root) for tests. `fixtures-demo` is committed,
/// so a missing directory or file is a failure, never a skip.
///
/// `PLUMB_DEMO_DATA` (set by `make test-shell`) wins; otherwise the locator walks up from the calling source file
/// to the first directory that holds `fixtures-demo/manifest.json`.
public struct DemoFixtures: Sendable {
    public enum LocateError: Error, CustomStringConvertible, Equatable {
        case rootNotFound(startingAt: String)
        case fileMissing(String)

        public var description: String {
            switch self {
            case let .rootNotFound(start):
                "fixtures-demo/manifest.json not found above \(start); fixtures-demo is committed, so the checkout is incomplete"
            case let .fileMissing(path):
                "fixtures-demo file missing: \(path) (regenerate exports only through the Go export test)"
            }
        }
    }

    /// The `fixtures-demo` directory.
    public let root: URL

    public init(root: URL) {
        self.root = root
    }

    /// Locates `fixtures-demo` from `PLUMB_DEMO_DATA` or by walking up from `filePath`.
    public static func locate(
        filePath: String = #filePath,
        environment: [String: String] = ProcessInfo.processInfo.environment
    ) throws -> DemoFixtures {
        if let explicit = environment["PLUMB_DEMO_DATA"], !explicit.isEmpty {
            let root = URL(fileURLWithPath: explicit, isDirectory: true)
            guard FileManager.default.fileExists(atPath: root.appending(path: "manifest.json").path) else {
                throw LocateError.rootNotFound(startingAt: explicit)
            }
            return DemoFixtures(root: root)
        }
        var directory = URL(fileURLWithPath: filePath).deletingLastPathComponent()
        while directory.path != "/" {
            let candidate = directory.appending(path: "fixtures-demo", directoryHint: .isDirectory)
            if FileManager.default.fileExists(atPath: candidate.appending(path: "manifest.json").path) {
                return DemoFixtures(root: candidate)
            }
            directory.deleteLastPathComponent()
        }
        throw LocateError.rootNotFound(startingAt: filePath)
    }

    /// The URL of `relativePath` inside `fixtures-demo`; throws when the file does not exist.
    public func url(_ relativePath: String) throws -> URL {
        let url = root.appending(path: relativePath)
        guard FileManager.default.fileExists(atPath: url.path) else { throw LocateError.fileMissing(relativePath) }
        return url
    }

    /// The bytes of `relativePath` inside `fixtures-demo`; throws when the file does not exist.
    public func data(_ relativePath: String) throws -> Data {
        try Data(contentsOf: url(relativePath))
    }
}
