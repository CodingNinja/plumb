import Foundation
import PlumbClient

extension ShellText {
    /// The table of `Resources/RepositoriesSettings.xcstrings` (Settings › Repositories, b2-31b).
    static let repositoriesTable = "RepositoriesSettings"

    static func repositories(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: repositoriesTable)
    }
}

/// Where File > Manage Repositories… leaves the repository to show (Settings reads it when the pane opens), and where
/// the pane remembers the last one shown.
public enum RepositoriesSelection {
    public static let key = "settings.repositories.selected"

    @MainActor
    public static func request(_ repoID: String?, defaults: UserDefaults = .standard) {
        if let repoID { defaults.set(repoID, forKey: key) }
    }
}

/// The pane's words, as strings where a tooltip, a row and VoiceOver must say the same thing.
enum RepositoriesWords {
    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.repositories(key))
    }

    /// The state of a repository in plain words.
    static func status(_ state: RepoState) -> LocalizedStringResource {
        switch state {
        case .ready: ShellText.repositories("repos.status.ready")
        case .indexing: ShellText.repositories("repos.status.indexing")
        case .stale: ShellText.repositories("repos.status.stale")
        case .missing: ShellText.repositories("repos.status.missing")
        case .paused: ShellText.repositories("repos.status.paused")
        default: ShellText.repositories("repos.status.other")
        }
    }

    /// The list row's second line when the state needs attention; nil when all is well.
    static func listCaption(_ state: RepoState) -> LocalizedStringResource? {
        switch state {
        case .missing: ShellText.repositories("repos.status.missing")
        case .paused: ShellText.repositories("repos.list.paused")
        default: nil
        }
    }

    /// The folder as people read it: "~/code/plumb".
    static func path(_ root: String) -> String {
        (root as NSString).abbreviatingWithTildeInPath
    }

    static func lock(_ reason: RepositoriesModel.LockReason) -> LocalizedStringResource {
        switch reason {
        case .organisation: ShellText.repositories("repos.locked.policy")
        case .launch: ShellText.repositories("repos.locked.launch")
        }
    }

    static func lockHelp(_ reason: RepositoriesModel.LockReason) -> LocalizedStringResource {
        switch reason {
        case .organisation: ShellText.repositories("repos.locked.policy.help")
        case .launch: ShellText.repositories("repos.locked.launch.help")
        }
    }

    static func note(_ note: RepositoriesModel.Note) -> LocalizedStringResource {
        switch note {
        case .reindexing: ShellText.repositories("repos.note.reindex")
        case .checking: ShellText.repositories("repos.note.checking")
        case .rebuilding: ShellText.repositories("repos.note.rebuilding")
        case let .failed(error, retry):
            switch retry {
            case .setting: ShellText.repositories("repos.note.settingFailed \(String(localized: error.copy))")
            case .confidential: ShellText.repositories("repos.note.confidentialFailed \(String(localized: error.copy))")
            case .watching: ShellText.repositories("repos.note.watchingFailed \(String(localized: error.copy))")
            case .reconcile: ShellText.repositories("repos.note.actionFailed \(String(localized: error.copy))")
            }
        }
    }

    static func renameProblem(_ problem: RepositoriesModel.RenameProblem) -> LocalizedStringResource {
        switch problem.kind {
        case .empty: ShellText.repositories("repos.name.empty")
        case .tooLong: ShellText.repositories("repos.name.tooLong \(RepositoriesModel.maxNameLength)")
        case let .failed(error): ShellText.repositories("repos.name.failed \(problem.attempted) \(String(localized: error.copy))")
        }
    }
}
