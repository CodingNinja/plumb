import Foundation
import PlumbSnapshotSupport

/// A committed snapshot reference, named the way the state matrix and the coverage tests name it: the test file's
/// folder under `Tests/`, the suite's file name, and the reference's own name without its mode, for example
/// `PlumbRenderTests/Reader/Screen/ReaderScreenSnapshotTests/anEmptyFile.empty-file`. The four pictures live at
/// `<folder>/__Snapshots__/<suite>/<name>-<mode>.png` (decisions/m6b-01-snapshot-policy.md).
struct SnapshotReference: Hashable, Sendable, CustomStringConvertible {
    let id: String

    init(_ id: String) {
        self.id = id
    }

    var description: String { id }

    /// The picture file of one mode, under the `Tests` folder `root`.
    func url(in root: URL, mode: DSSnapshotMode) -> URL {
        var parts = id.split(separator: "/").map(String.init)
        let name = parts.removeLast()
        let suite = parts.removeLast()
        return parts.reduce(root) { $0.appendingPathComponent($1, isDirectory: true) }
            .appendingPathComponent("__Snapshots__", isDirectory: true)
            .appendingPathComponent(suite, isDirectory: true)
            .appendingPathComponent("\(name)-\(mode.rawValue).png")
    }

    /// The modes whose picture is not on disk or is empty.
    func missingModes(in root: URL) -> [DSSnapshotMode] {
        DSSnapshotMode.allCases.filter { mode in
            let size = (try? FileManager.default.attributesOfItem(atPath: url(in: root, mode: mode).path)[.size] as? Int) ?? 0
            return size == 0
        }
    }
}

enum SnapshotRoot {
    /// The package's `Tests` folder, found from a test file's path.
    static func tests(filePath: String = #filePath) -> URL {
        var url = URL(fileURLWithPath: filePath)
        while url.lastPathComponent != "Tests", url.pathComponents.count > 1 {
            url.deleteLastPathComponent()
        }
        return url
    }

    /// The checkout's `clients/apple` folder (Config/CurrentMilestone lives there).
    static func apple(filePath: String = #filePath) -> URL {
        tests(filePath: filePath).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
    }

    /// The checkout's root.
    static func checkout(filePath: String = #filePath) -> URL {
        apple(filePath: filePath).deletingLastPathComponent().deletingLastPathComponent()
    }
}

/// One line per reference that lacks pictures: the coverage tests fail with these lines.
func snapshotProblems(_ references: [(subject: String, reference: SnapshotReference)], root: URL) -> [String] {
    references.compactMap { subject, reference in
        let missing = reference.missingModes(in: root)
        return missing.isEmpty ? nil : "\(subject): \(reference) has no picture in \(missing.map(\.rawValue).joined(separator: ", "))"
    }
}
