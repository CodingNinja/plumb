import PlumbClient

/// The shell-area topics of plumb.v1 (x-area shell), with the params each takes. Models subscribe through
/// `ShellBackend.subscribe(_:)`; the generated `TopicParams` stays on the wire side.
public enum ShellTopic: Hashable, Sendable {
    /// Repository rows; the snapshot is the first page of repos.list.
    case repos
    /// Sidebar counts for one repository and scope (the catalogue requires a repository).
    case reposSummary(Scope)
    /// Index runs and their progress; nil is every repository.
    case indexProgress(repoID: String?)
    /// Today's header and items; nil is "All repositories".
    case today(repoID: String?)
    /// Agent sessions starting, progressing and ending; nil is every repository.
    case agentsActivity(repoID: String?)
    /// Notifications the daemon decided to post (S49: the app only delivers them).
    case notifications
    /// The Documents list of one scope; the snapshot is the first page of documents.list.
    case documentsList(Scope)
    /// Commits and working-tree changes that touch documents in one scope (the Timeline); the snapshot is the first
    /// page of timeline.list.
    case repoChanges(Scope)
    /// Which snapshots are being checked, and one event per settled snapshot (b2-46): Today holds back finding changes
    /// until this says they are published together. nil is every repository.
    case findingsSettled(repoID: String?)
    /// The service's settings and every repository's: the snapshot is the service's settings, then one
    /// settings.updated.v1 per change (Settings › Repositories follows it, b2-31b).
    case settingsChanged

    /// The generated subscribe params for this topic.
    public var params: TopicParams {
        switch self {
        case .repos: .repos(ReposTopicParams())
        case let .reposSummary(scope): .reposSummary(ReposSummaryTopicParams(scope: scope))
        case let .indexProgress(repoID): .indexProgress(IndexProgressTopicParams(repoID: repoID))
        case let .today(repoID): .today(TodayTopicParams(repoID: repoID))
        case let .agentsActivity(repoID): .agentsActivity(AgentsActivityTopicParams(repoID: repoID))
        case .notifications: .notifications(NotificationsTopicParams())
        case let .documentsList(scope): .documentsList(DocumentsListTopicParams(scope: scope))
        case let .repoChanges(scope): .repoChanges(TimelineTopicParams(scope: scope))
        case let .findingsSettled(repoID): .findingsSettled(FindingsSettledTopicParams(repoID: repoID))
        case .settingsChanged: .settingsChanged(SettingsTopicParams())
        }
    }

    /// The catalogue topic name.
    public var topic: Topic {
        params.topic
    }
}

/// One update on a shell subscription. Order and gaps are the backend's job: events arrive in `seq` order with no
/// gaps, and anything else (a gap, a `sub.reset`, a reconnect whose cursor the daemon no longer holds) becomes
/// `.reset` followed by a fresh `.snapshot`.
public enum ShellTopicUpdate: Hashable, Sendable {
    /// The whole current state. Replace the model with it: first, and again after every `.reset`.
    case snapshot(TopicSnapshot)
    /// One delta to apply to the last snapshot.
    case event(EventData)
    /// The state the model holds is no longer a base for deltas. Keep showing it, apply no event until the next
    /// `.snapshot`, then replace (never merge) with that snapshot.
    case reset(SubResetReason)
}
