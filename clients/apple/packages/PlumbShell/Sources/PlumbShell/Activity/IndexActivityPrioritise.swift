import Foundation
import PlumbClient

/// What the Prioritise / Try Again buttons of one unreadable file are doing.
public enum IndexFileAction: Equatable, Sendable {
    case working
    /// Asked: the file stands at this place in the queue (0: being read now).
    case queued(position: Int)
    case failed
}

/// The path in a log line such as "docs/BIG.md couldn't be read" (nil for any other line).
enum IndexUnreadableLine {
    static let endings = ["couldn't be read", "couldn’t be read", "could not be read"]

    static func path(in text: String) -> String? {
        for ending in endings {
            guard let range = text.range(of: ending, options: [.caseInsensitive, .backwards]) else { continue }
            let path = text[..<range.lowerBound].trimmingCharacters(in: CharacterSet(charactersIn: " \t\"'“”‘’`:,-–—"))
            return path.isEmpty || path.contains(" ") && !path.contains("/") ? nil : path
        }
        return nil
    }
}

extension IndexActivityModel {
    static func actionKey(repoID: String, path: String) -> String { "\(repoID)/\(path)" }

    /// True when this backend can move a file to the front, so the buttons are worth showing.
    public var canPrioritise: Bool { prioritiser != nil && !isDisconnected }

    public func fileAction(repoID: String, path: String) -> IndexFileAction? {
        fileActions[Self.actionKey(repoID: repoID, path: path)]
    }

    /// Prioritise and Try Again both ask the daemon to read the file next: a failed file is only read again when it is
    /// asked for, so one op serves both.
    public func prioritise(repoID: String, path: String) {
        guard let prioritiser else { return }
        let key = Self.actionKey(repoID: repoID, path: path)
        if fileActions[key] == .working { return }
        fileActions[key] = .working
        Task { [weak self] in
            do {
                let result = try await prioritiser.indexPrioritise(repoID: repoID, path: path)
                self?.fileActions[key] = .queued(position: Int(result.position))
            } catch {
                self?.fileActions[key] = .failed
            }
            self?.refresh()
        }
    }
}
