import Foundation

/// A path-only simulation of main's HEAD tree from a plan, mirroring the Assembler's slot order: merge, events,
/// fragments, forks. The fill policy uses it to count what scenarios leave behind.
enum TelltaleHead {
    struct Layout {
        var paths: Set<String>
        /// Slots that already carry a scenario's commit: events, fragment versions, claims or a branch merge.
        var busySlots: Set<Int>
    }

    static func layout(of repo: RepoPlan) throws -> Layout {
        let length = repo.mainLength
        var events = [Int: [MainEvent]]()
        var busy = Set<Int>()
        for event in repo.events {
            let slot = try repo.resolve(event.at)
            events[slot, default: []].append(event)
            busy.insert(slot)
        }
        for claim in repo.claims { busy.insert(try repo.resolve(claim.at)) }
        var fragmentChanges = [Int: [(file: String, index: Int, hasText: Bool)]]()
        for (index, fragment) in repo.fragments.enumerated() {
            for version in fragment.versions {
                let slot = try repo.resolve(version.at)
                fragmentChanges[slot, default: []].append((fragment.file, index, version.text != nil))
                busy.insert(slot)
            }
        }
        var forks = [Int: [BranchPlan]]()
        var mergeAt = [Int: BranchPlan]()
        for branch in repo.branches {
            forks[try repo.resolve(branch.fork), default: []].append(branch)
            switch branch.fate {
            case .unmerged: break
            case let .merged(at, _), let .squashed(at, _):
                let slot = try repo.resolve(at)
                mergeAt[slot] = branch
                busy.insert(slot)
            }
        }
        var tree = Set<String>()
        var live = [String: Set<Int>]()
        var states = [String: (fork: Set<String>, tip: Set<String>)]()
        for slot in 0 ..< length {
            if let branch = mergeAt[slot], let state = states[branch.name] {
                for path in state.fork.symmetricDifference(state.tip).sorted() {
                    if state.tip.contains(path) { tree.insert(path) } else { tree.remove(path) }
                }
            }
            for event in events[slot] ?? [] { apply(event.change, to: &tree) }
            for change in fragmentChanges[slot] ?? [] {
                if change.hasText { live[change.file, default: []].insert(change.index) }
                else { live[change.file, default: []].remove(change.index) }
                if live[change.file]?.isEmpty == false { tree.insert(change.file) } else { tree.remove(change.file) }
            }
            for branch in forks[slot] ?? [] {
                var branchTree = tree
                for commit in branch.commits { for change in commit.changes { apply(change, to: &branchTree) } }
                states[branch.name] = (tree, branchTree)
            }
        }
        return Layout(paths: tree, busySlots: busy)
    }

    private static func apply(_ change: FileChange, to tree: inout Set<String>) {
        switch change {
        case let .write(path, _, _): tree.insert(path)
        case let .delete(path): tree.remove(path)
        case let .rename(from, to, _): tree.remove(from); tree.insert(to)
        case .modify: break
        }
    }

    /// Every path any scenario other than `except` plans a change to (main events, branches, worktrees, fragments).
    static func ownedPaths(of repo: RepoPlan, except skeleton: String) -> Set<String> {
        var paths = Set<String>()
        for event in repo.events where event.scenario != skeleton { paths.formUnion(event.change.paths) }
        for branch in repo.branches {
            for commit in branch.commits { for change in commit.changes { paths.formUnion(change.paths) } }
        }
        for worktree in repo.worktrees { paths.formUnion(worktree.edits.map(\.path)) }
        for fragment in repo.fragments where fragment.scenario != skeleton { paths.insert(fragment.file) }
        return paths
    }
}
