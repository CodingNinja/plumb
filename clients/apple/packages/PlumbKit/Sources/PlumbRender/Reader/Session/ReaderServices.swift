import Foundation

/// Where the reader gets the time (S14: all code gets time from an injected clock, tests use a fake one).
public protocol ReaderClock: Sendable {
    var now: Date { get }
}

public struct SystemReaderClock: ReaderClock {
    public init() {}
    public var now: Date { Date() }
}

/// Where a reader stood in a document: a UTF-8 source offset, so the position survives a re-render, a text size
/// change and an edit that leaves the text above it alone (APP_DESIGN 4.5.9).
public struct ReadingPosition: Codable, Hashable, Sendable {
    public var sourceOffset: Int
    /// The content the offset was taken in.
    public var contentOid: String?
    public var savedAt: Date

    public init(sourceOffset: Int, contentOid: String?, savedAt: Date) {
        self.sourceOffset = sourceOffset
        self.contentOid = contentOid
        self.savedAt = savedAt
    }
}

/// Reading position per document (it also feeds Handoff). Used from the main actor only.
public protocol ReadingPositionStore {
    func position(repoID: String, docUID: String) -> ReadingPosition?
    func save(_ position: ReadingPosition, repoID: String, docUID: String)
}

/// The default store: one JSON value per document in UserDefaults.
public struct UserDefaultsReadingPositionStore: ReadingPositionStore {
    private let defaults: UserDefaults
    private let prefix: String

    public init(defaults: UserDefaults = .standard, prefix: String = "plumb.reader.position.") {
        self.defaults = defaults
        self.prefix = prefix
    }

    public func position(repoID: String, docUID: String) -> ReadingPosition? {
        defaults.data(forKey: key(repoID, docUID)).flatMap { try? JSONDecoder().decode(ReadingPosition.self, from: $0) }
    }

    public func save(_ position: ReadingPosition, repoID: String, docUID: String) {
        if let data = try? JSONEncoder().encode(position) {
            defaults.set(data, forKey: key(repoID, docUID))
        }
    }

    private func key(_ repoID: String, _ docUID: String) -> String {
        "\(prefix)\(repoID).\(docUID)"
    }
}
