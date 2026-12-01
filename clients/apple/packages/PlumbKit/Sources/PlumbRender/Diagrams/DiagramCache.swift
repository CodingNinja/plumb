import CryptoKit
import Foundation

/// Content-addressed storage for rendered diagrams (AM1 §12 S6: blobs are named by what they hold, so a hit is always
/// right and nothing ever needs invalidating). The renderer only reads and writes through this seam; the daemon's
/// diagram store can replace the files later without touching the renderer.
public protocol DiagramCache: Sendable {
    func data(forKey key: String) async -> Data?
    func store(_ data: Data, forKey key: String) async
    /// The measured size of a diagram, kept beside its picture so a relaunch reserves the right room before anything
    /// is drawn (ENG-06). Read synchronously because layout asks for it; it is a few bytes. Nil when unknown.
    func size(forKey key: String) -> CGSize?
    func storeSize(_ size: CGSize, forKey key: String) async
}

/// The cache key of a rendered diagram: `sha256(source + theme + renderer version)` as hex (APP_DESIGN §10.3). The
/// three parts are separated by a NUL so no source text can masquerade as a theme.
public enum DiagramCacheKey {
    public static func make(source: String, theme: String, rendererVersion: String) -> String {
        var digest = SHA256()
        digest.update(data: Data(source.utf8))
        digest.update(data: Data([0]))
        digest.update(data: Data(theme.utf8))
        digest.update(data: Data([0]))
        digest.update(data: Data(rendererVersion.utf8))
        return digest.finalize().map { String(format: "%02x", $0) }.joined()
    }
}

/// Files in the user's Caches directory, one per key (`<caches>/Plumb/Diagrams/<key>.pdf`). The system may empty
/// Caches at any time; a miss only costs a re-render. Never inside a repository.
public actor FileDiagramCache: DiagramCache {
    public nonisolated let directory: URL

    /// The default location, from `FileManager.urls(for: .cachesDirectory)`.
    public static func standard() -> FileDiagramCache {
        let caches = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        return FileDiagramCache(directory: caches.appendingPathComponent("Plumb", isDirectory: true).appendingPathComponent("Diagrams", isDirectory: true))
    }

    public init(directory: URL) {
        self.directory = directory
    }

    private nonisolated func url(forKey key: String, extension fileExtension: String = "pdf") -> URL? {
        // Keys are hex digests; refuse anything that could leave the directory.
        guard !key.isEmpty, key.allSatisfy({ $0.isHexDigit }) else { return nil }
        return directory.appendingPathComponent(key).appendingPathExtension(fileExtension)
    }

    /// A size file holds "width height" in points. It is tiny, so reading it on the main thread is cheap.
    public nonisolated func size(forKey key: String) -> CGSize? {
        guard let url = url(forKey: key, extension: "size"), let text = try? String(contentsOf: url, encoding: .utf8) else { return nil }
        let numbers = text.split(separator: " ").compactMap { Double($0) }
        guard numbers.count == 2, numbers[0] > 0, numbers[1] > 0 else { return nil }
        return CGSize(width: numbers[0], height: numbers[1])
    }

    public func storeSize(_ size: CGSize, forKey key: String) {
        guard let url = url(forKey: key, extension: "size") else { return }
        do {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            try Data("\(size.width) \(size.height)".utf8).write(to: url, options: .atomic)
        } catch {
            // Losing a size only means the next launch reserves the placeholder height again.
        }
    }

    public func data(forKey key: String) -> Data? {
        guard let url = url(forKey: key) else { return nil }
        return try? Data(contentsOf: url)
    }

    public func store(_ data: Data, forKey key: String) {
        guard let url = url(forKey: key) else { return }
        do {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            try data.write(to: url, options: .atomic)
        } catch {
            // A cache that cannot write is only slower; the diagram in hand is still shown.
        }
    }
}
