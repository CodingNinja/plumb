import Foundation

/// Builds a `git fast-import` stream (binary-safe, C-quoted paths, raw dates in UTC).
struct FastImportStream {
    private(set) var data = Data()

    mutating func line(_ text: String) {
        data.append(Data((text + "\n").utf8))
    }

    mutating func blob(_ bytes: Data) {
        line("data \(bytes.count)")
        data.append(bytes)
        data.append(0x0A)
    }

    mutating func commit(ref: String, mark: Int, meta: CommitMeta, date: Int64, from: Int?, merge: Int?,
                         changes: [(path: String, entry: FileEntry?)]) {
        line("commit \(ref)")
        line("mark :\(mark)")
        line("author \(meta.author.name) <\(meta.author.email)> \(date) +0000")
        let committer = meta.committer ?? meta.author
        line("committer \(committer.name) <\(committer.email)> \(date) +0000")
        blob(Data(meta.fullMessage.utf8))
        if let from { line("from :\(from)") }
        if let merge { line("merge :\(merge)") }
        for change in changes {
            if let entry = change.entry {
                line("M \(entry.mode.rawValue) inline \(Self.quote(change.path))")
                blob(entry.data)
            } else {
                line("D \(Self.quote(change.path))")
            }
        }
    }

    /// Always C-quotes, so spaces, quotes and non-ASCII names survive exactly (UTF-8 bytes pass through raw).
    static func quote(_ path: String) -> String {
        var out = "\""
        for byte in path.utf8 {
            switch byte {
            case 0x22: out += "\\\""
            case 0x5C: out += "\\\\"
            case 0x0A: out += "\\n"
            case 0x09: out += "\\t"
            case 0 ..< 0x20, 0x7F:
                let octal = String(byte, radix: 8)
                out += "\\" + String(repeating: "0", count: 3 - octal.count) + octal
            default:
                out += String(UnicodeScalar(byte))
            }
        }
        return out + "\""
    }
}

/// What assembly produced for one repository: commit ids, dates and the final main tree.
public final class RepoAssembly {
    public let name: String
    public let url: URL
    public let objectFormat: ObjectFormat
    /// Slot → commit date (Unix seconds).
    public let dates: [Int64]
    /// Slot → commit id on main's first-parent line.
    public let mainOIDs: [String]
    /// Branch → its own commits' ids, oldest first.
    public let branchOIDs: [String: [String]]
    public let branchDates: [String: [Int64]]
    /// The tree at main's HEAD, path → entry.
    public let headTree: [String: FileEntry]
    private let plan: RepoPlan

    init(plan: RepoPlan, url: URL, dates: [Int64], mainOIDs: [String], branchOIDs: [String: [String]],
         branchDates: [String: [Int64]], headTree: [String: FileEntry]) {
        self.plan = plan
        name = plan.name
        objectFormat = plan.objectFormat
        self.url = url
        self.dates = dates
        self.mainOIDs = mainOIDs
        self.branchOIDs = branchOIDs
        self.branchDates = branchDates
        self.headTree = headTree
    }

    public func slot(_ position: Position) throws -> Int {
        try plan.resolve(position)
    }

    public func oid(at position: Position) throws -> String {
        try mainOIDs[slot(position)]
    }

    public func date(at position: Position) throws -> Int64 {
        try dates[slot(position)]
    }

    public func content(_ path: String) -> Data? {
        headTree[path]?.data
    }
}

/// Turns a RepoPlan into a real repository: one fast-import stream, then refs, checkout and worktrees.
enum Assembler {
    private struct BranchState {
        var forkTree: [String: FileEntry]
        var tipTree: [String: FileEntry]
        var tipMark: Int
        var tipDate: Int64
    }

    static func assemble(_ plan: RepoPlan, git: DeterministicGit) throws -> RepoAssembly {
        let repoURL = git.url(plan.name)
        let length = plan.mainLength
        let dates = try plan.dates()

        var claims = [Int: (meta: CommitMeta, scenario: String)]()
        for claim in plan.claims {
            let slot = try plan.resolve(claim.at)
            if let existing = claims[slot] {
                throw PlanError.slotClaimedTwice(repo: plan.name, slot: slot,
                                                 scenarios: [existing.scenario, claim.scenario])
            }
            claims[slot] = (claim.meta, claim.scenario)
        }

        var events = [Int: [MainEvent]]()
        for event in plan.events {
            try events[plan.resolve(event.at), default: []].append(event)
        }

        let fragmentFiles = Set(plan.fragments.map(\.file))
        for event in plan.events {
            if let path = event.change.paths.first(where: { fragmentFiles.contains($0) }) {
                throw PlanError.fragmentAndWrite(path: path)
            }
        }
        // slot → [(file, fragment index, text)] in registration order
        var fragmentChanges = [Int: [(file: String, index: Int, text: String?)]]()
        for (index, fragment) in plan.fragments.enumerated() {
            for version in fragment.versions {
                try fragmentChanges[plan.resolve(version.at), default: []].append((fragment.file, index, version.text))
            }
        }
        var liveFragments = [String: [Int: String]]()

        var forks = [Int: [BranchPlan]]()
        var mergeAt = [Int: BranchPlan]()
        for branch in plan.branches {
            let fork = try plan.resolve(branch.fork)
            forks[fork, default: []].append(branch)
            switch branch.fate {
            case .unmerged: break
            case let .merged(at, _), let .squashed(at, _):
                let slot = try plan.resolve(at)
                guard slot > fork else { throw PlanError.mergeBeforeBranch(branch: branch.name) }
                mergeAt[slot] = branch
            }
        }

        var authorRNG = SeededRNG(seed: plan.seed, label: "authors:" + plan.name)
        var stream = FastImportStream()
        var tree = [String: FileEntry]()
        var branchStates = [String: BranchState]()
        var branchMarks = [String: [Int]]()
        var branchDates = [String: [Int64]]()
        var nextMark = length + 1

        for slot in 0 ..< length {
            let before = tree
            var mergeMark: Int?
            if let branch = mergeAt[slot], let state = branchStates[branch.name] {
                guard dates[slot] > state.tipDate else { throw PlanError.mergeBeforeBranch(branch: branch.name) }
                for path in Set(state.forkTree.keys).union(state.tipTree.keys).sorted()
                    where state.forkTree[path] != state.tipTree[path] {
                    guard tree[path] == state.forkTree[path] else {
                        throw PlanError.mergeConflict(branch: branch.name, path: path)
                    }
                    tree[path] = state.tipTree[path]
                }
                if case .merged = branch.fate { mergeMark = state.tipMark }
            }
            var writtenThisSlot = Set<String>()
            for event in events[slot] ?? [] {
                if case let .write(path, _, _) = event.change {
                    guard writtenThisSlot.insert(path).inserted else {
                        throw PlanError.conflictingWrites(repo: plan.name, slot: slot, path: path)
                    }
                }
                try apply(event.change, to: &tree, repo: plan.name, context: "slot \(slot), \(event.scenario)")
            }
            if let changes = fragmentChanges[slot] {
                var touched = Set<String>()
                for change in changes {
                    liveFragments[change.file, default: [:]][change.index] = change.text
                    touched.insert(change.file)
                }
                for file in touched.sorted() {
                    let sections: [(order: Int, key: String, text: String)] = (liveFragments[file] ?? [:])
                        .map { index, text in (plan.fragments[index].order, plan.fragments[index].key, text) }
                        .sorted { ($0.order, $0.key) < ($1.order, $1.key) }
                    if sections.isEmpty {
                        tree[file] = nil
                    } else {
                        let body = sections.map { $0.text.hasSuffix("\n") ? $0.text : $0.text + "\n" }
                            .joined(separator: "\n")
                        tree[file] = FileEntry(data: Data(body.utf8))
                    }
                }
            }
            let slotDiff = diff(before, tree)
            let meta: CommitMeta
            if let claim = claims[slot] {
                meta = claim.meta
            } else if let branch = mergeAt[slot] {
                let author = authorRNG.pick(plan.defaultAuthors)
                if case .merged = branch.fate {
                    meta = CommitMeta(author: author, message: "Merge branch '\(branch.name)'")
                } else {
                    meta = CommitMeta(author: author, message: "Squash merge \(branch.name)")
                }
            } else {
                meta = CommitMeta(author: authorRNG.pick(plan.defaultAuthors),
                                  message: plan.defaultMessage(slotDiff.map(\.path)))
            }
            stream.commit(ref: "refs/heads/main", mark: slot + 1, meta: meta, date: dates[slot],
                          from: slot > 0 ? slot : nil, merge: mergeMark, changes: slotDiff)

            for branch in forks[slot] ?? [] {
                var branchTree = tree
                var previousMark = slot + 1
                var previousDate = dates[slot]
                var marks = [Int]()
                var times = [Int64]()
                if branch.commits.isEmpty {
                    stream.line("reset refs/heads/\(branch.name)")
                    stream.line("from :\(slot + 1)")
                }
                for (index, commit) in branch.commits.enumerated() {
                    let branchBefore = branchTree
                    for change in commit.changes {
                        try apply(change, to: &branchTree, repo: plan.name,
                                  context: "branch \(branch.name) commit \(index), \(branch.scenario)")
                    }
                    let date = commit.minutesAfterFork.map { dates[slot] + Int64($0) * 60 }
                        ?? previousDate + Int64(branch.spacingMinutes) * 60
                    stream.commit(ref: "refs/heads/\(branch.name)", mark: nextMark, meta: commit.meta, date: date,
                                  from: previousMark, merge: nil, changes: diff(branchBefore, branchTree))
                    marks.append(nextMark)
                    times.append(date)
                    previousMark = nextMark
                    previousDate = date
                    nextMark += 1
                }
                branchStates[branch.name] = BranchState(forkTree: tree, tipTree: branchTree, tipMark: previousMark,
                                                        tipDate: previousDate)
                branchMarks[branch.name] = marks
                branchDates[branch.name] = times
            }
        }
        stream.line("done")

        try git.initRepository(at: repoURL, format: plan.objectFormat)
        var marks = [Int: String]()
        if length > 0 {
            marks = try git.fastImport(repo: repoURL, stream: stream.data)
            try git.checkoutHead(repo: repoURL)
        }
        for branch in plan.branches {
            switch branch.fate {
            case let .merged(_, deleteRef), let .squashed(_, deleteRef):
                if deleteRef { try git.deleteRef(repo: repoURL, "refs/heads/\(branch.name)") }
            case .unmerged: break
            }
        }
        for worktree in plan.worktrees {
            guard plan.branches.contains(where: { $0.name == worktree.branch }) || worktree.branch == "main" else {
                throw PlanError.unknownBranch(worktree.branch)
            }
            let worktreeURL = git.url(worktree.folder)
            try git.worktreeAdd(repo: repoURL, path: worktreeURL, branch: worktree.branch)
            for edit in worktree.edits {
                let fileURL = worktreeURL.appendingPathComponent(edit.path)
                if let data = edit.data {
                    try FileManager.default.createDirectory(at: fileURL.deletingLastPathComponent(),
                                                            withIntermediateDirectories: true)
                    try data.write(to: fileURL)
                } else {
                    try FileManager.default.removeItem(at: fileURL)
                }
            }
        }
        let mainOIDs = try (0 ..< length).map { slot -> String in
            guard let oid = marks[slot + 1] else { throw GitError.badMarks(":\(slot + 1) missing") }
            return oid
        }
        var branchOIDs = [String: [String]]()
        for (name, list) in branchMarks {
            branchOIDs[name] = try list.map { mark in
                guard let oid = marks[mark] else { throw GitError.badMarks(":\(mark) missing") }
                return oid
            }
        }
        return RepoAssembly(plan: plan, url: repoURL, dates: dates, mainOIDs: mainOIDs, branchOIDs: branchOIDs,
                            branchDates: branchDates, headTree: tree)
    }

    static func apply(_ change: FileChange, to tree: inout [String: FileEntry], repo: String, context: String) throws {
        switch change {
        case let .write(path, data, mode):
            tree[path] = FileEntry(data: data, mode: mode)
        case let .delete(path):
            guard tree.removeValue(forKey: path) != nil else {
                throw PlanError.missingFile(repo: repo, path: path, context: "delete, " + context)
            }
        case let .rename(from, to, content):
            guard let entry = tree.removeValue(forKey: from) else {
                throw PlanError.missingFile(repo: repo, path: from, context: "rename, " + context)
            }
            tree[to] = FileEntry(data: content ?? entry.data, mode: entry.mode)
        case let .modify(path, transform):
            guard let entry = tree[path] else {
                throw PlanError.missingFile(repo: repo, path: path, context: "modify, " + context)
            }
            tree[path] = try FileEntry(data: transform(entry.data), mode: entry.mode)
        }
    }

    /// Deletes first, then writes, each sorted by UTF-8 path bytes.
    static func diff(_ old: [String: FileEntry], _ new: [String: FileEntry]) -> [(path: String, entry: FileEntry?)] {
        let byBytes: (String, String) -> Bool = { Array($0.utf8).lexicographicallyPrecedes(Array($1.utf8)) }
        let deleted = old.keys.filter { new[$0] == nil }.sorted(by: byBytes).map { (path: $0, entry: FileEntry?.none) }
        let written = new.keys.filter { old[$0] != new[$0] }.sorted(by: byBytes).map { (path: $0, entry: new[$0]) }
        return deleted + written
    }
}
