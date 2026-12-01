import Foundation

/// Finds the committed fixtures-demo/ folder (M6a's demo world and its exported responses) by walking up from the
/// calling test file to the checkout root. fixtures-demo is committed, so a missing folder or file is a failure,
/// never a skip.
public enum FixturesDemo {
    public struct Missing: Error, CustomStringConvertible {
        public let path: String
        public var description: String { "fixtures-demo: \(path) does not exist (fixtures-demo is committed; is the checkout complete?)" }
    }

    /// The fixtures-demo folder of the checkout that contains `filePath`.
    public static func root(filePath: StaticString = #filePath) throws -> URL {
        var directory = URL(fileURLWithPath: String(describing: filePath)).deletingLastPathComponent()
        while directory.path != "/" {
            let candidate = directory.appendingPathComponent("fixtures-demo", isDirectory: true)
            if FileManager.default.fileExists(atPath: candidate.appendingPathComponent("manifest.json").path) {
                return candidate
            }
            directory.deleteLastPathComponent()
        }
        throw Missing(path: "fixtures-demo/manifest.json above \(filePath)")
    }

    /// The URL of a file under fixtures-demo, for example `responses/reader/index.json`.
    public static func url(_ relativePath: String, filePath: StaticString = #filePath) throws -> URL {
        let url = try root(filePath: filePath).appendingPathComponent(relativePath)
        guard FileManager.default.fileExists(atPath: url.path) else { throw Missing(path: "fixtures-demo/\(relativePath)") }
        return url
    }

    /// The bytes of a file under fixtures-demo.
    public static func data(_ relativePath: String, filePath: StaticString = #filePath) throws -> Data {
        try Data(contentsOf: url(relativePath, filePath: filePath))
    }
}
