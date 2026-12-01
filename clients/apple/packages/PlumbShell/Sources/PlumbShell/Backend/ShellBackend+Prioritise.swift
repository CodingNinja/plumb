import PlumbClient

/// A backend that can move one file to the front of the queue of files Plumb reads (`index.prioritise`, fp-51b). Its own
/// small protocol, like `IndexActivityReading`: a backend that predates the op simply does not conform, and the activity
/// log then shows no Prioritise / Try Again buttons.
public protocol IndexPrioritising: Sendable {
    /// Reads `path` next. Answers where the file now stands in the queue (0: being read now, or just read).
    func indexPrioritise(repoID: String, path: String) async throws -> IndexPrioritiseResult
}

extension PlumbClientShellBackend: IndexPrioritising {
    public func indexPrioritise(repoID: String, path: String) async throws -> IndexPrioritiseResult {
        let params = IndexPrioritiseParams(repoID: repoID, path: path, meta: WriteMetaFactory().newWrite(repoID: repoID))
        do {
            return try await client.api.indexPrioritise(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}
