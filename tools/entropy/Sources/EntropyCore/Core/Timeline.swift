import Foundation

/// A git identity. Agent sessions commit under a human identity and add Co-Authored-By/Claude Code trailers.
public struct Identity: Sendable, Equatable, Codable {
    public var name: String
    public var email: String

    public init(name: String, email: String) {
        self.name = name
        self.email = email
    }

    /// The three humans of every generated repository.
    public static let humans = [
        Identity(name: "Mara Lindqvist", email: "mara@telltale.example"),
        Identity(name: "Theo Okafor", email: "theo@telltale.example"),
        Identity(name: "Priya Raman", email: "priya@telltale.example"),
    ]
}

public struct Trailer: Sendable, Equatable {
    public var key: String
    public var value: String

    public init(_ key: String, _ value: String) {
        self.key = key
        self.value = value
    }
}

/// A Claude Code agent session: the commits it makes carry the trailer and the "Generated with" line.
public struct AgentSession: Sendable, Equatable {
    public var id: String
    public var human: Identity

    public init(id: String, human: Identity) {
        self.id = id
        self.human = human
    }

    public static let generatedLine = "🤖 Generated with [Claude Code](https://claude.com/claude-code)"
    public static let coAuthor = Trailer("Co-Authored-By", "Claude <noreply@anthropic.com>")

    /// A commit message body for this session: subject, optional body, the Generated line and the trailer.
    public func message(_ subject: String, body: String? = nil) -> String {
        var text = subject
        if let body { text += "\n\n" + body }
        return text + "\n\n" + Self.generatedLine
    }

    public var trailers: [Trailer] { [Self.coAuthor] }
}

/// Where a main-line commit happens. Resolved after the fill policy has fixed the main-line length.
public indirect enum Position: Sendable, Equatable {
    /// Main-line slot index, 0 = the root commit.
    case slot(Int)
    /// Counted back from HEAD: 0 = HEAD.
    case fromEnd(Int)
    /// `floor((mainLength - 1) * numerator / denominator)`.
    case fraction(Int, of: Int)
    /// The last slot dated at least `days` days before HEAD's date.
    case daysBeforeHead(Int)
    /// A named anchor declared with `RepoPlan.anchor(_:at:)`.
    case anchor(String)
    /// Another position moved by `by` slots.
    case offset(Position, by: Int)
}

public enum FileMode: String, Sendable {
    case regular = "100644"
    case executable = "100755"
    case symlink = "120000"
}

public struct FileEntry: Sendable, Equatable {
    public var data: Data
    public var mode: FileMode

    public init(data: Data, mode: FileMode = .regular) {
        self.data = data
        self.mode = mode
    }
}

/// One file event in a commit.
public enum FileChange {
    case write(String, Data, FileMode)
    case delete(String)
    /// Moves a file; `content` replaces its bytes in the same commit (rename + rewrite) when given.
    case rename(from: String, to: String, content: Data?)
    /// Rewrites the current bytes of a file.
    case modify(String, (Data) throws -> Data)

    public static func write(_ path: String, _ text: String) -> FileChange {
        .write(path, Data(text.utf8), .regular)
    }

    var paths: [String] {
        switch self {
        case let .write(path, _, _), let .delete(path), let .modify(path, _): [path]
        case let .rename(from, to, _): [from, to]
        }
    }
}

public struct CommitMeta {
    public var author: Identity
    public var committer: Identity?
    public var message: String
    public var trailers: [Trailer]

    public init(author: Identity, committer: Identity? = nil, message: String, trailers: [Trailer] = []) {
        self.author = author
        self.committer = committer
        self.message = message
        self.trailers = trailers
    }

    var fullMessage: String {
        var text = message.trimmingCharacters(in: .newlines)
        if !trailers.isEmpty {
            text += "\n\n" + trailers.map { "\($0.key): \($0.value)" }.joined(separator: "\n")
        }
        return text + "\n"
    }
}

public struct BranchCommit {
    public var meta: CommitMeta
    public var changes: [FileChange]
    /// Minutes after the fork commit; nil = `spacingMinutes` after the previous branch commit.
    public var minutesAfterFork: Int?
}

public enum BranchFate {
    case unmerged
    /// A real merge commit at `at` on main (the branch's commits join main's history).
    case merged(at: Position, deleteRef: Bool)
    /// The branch's net change applied as one ordinary main commit at `at` (squash merge).
    case squashed(at: Position, deleteRef: Bool)
}

public final class BranchPlan {
    public let name: String
    public let fork: Position
    public var fate: BranchFate = .unmerged
    public var spacingMinutes = 45
    public private(set) var commits: [BranchCommit] = []
    let scenario: String

    init(name: String, fork: Position, scenario: String) {
        self.name = name
        self.fork = fork
        self.scenario = scenario
    }

    public func commit(_ meta: CommitMeta, _ changes: [FileChange], minutesAfterFork: Int? = nil) {
        commits.append(BranchCommit(meta: meta, changes: changes, minutesAfterFork: minutesAfterFork))
    }
}

/// A linked worktree at <out>/<folder>, with uncommitted edits applied on disk after `git worktree add`.
public struct WorktreePlan {
    public var folder: String
    public var branch: String
    /// path → new bytes (nil deletes the file).
    public var edits: [(path: String, data: Data?)]
}

/// A shared file (README.md, CLAUDE.md) assembled from ordered sections contributed by several scenarios.
public struct Fragment {
    public var file: String
    public var key: String
    public var order: Int
    /// (from, text) pairs: the section reads `text` from that position on; nil text removes it.
    public var versions: [(at: Position, text: String?)]
    let scenario: String
}

struct MainEvent {
    var at: Position
    var change: FileChange
    var scenario: String
}

public struct ScheduleConfig: Sendable, Equatable {
    /// Unix seconds of the first day (00:00 UTC).
    public var start: Int64
    public var months: Int
    public var maxPerDay: Int

    public init(start: Int64 = 1_756_684_800, months: Int = 14, maxPerDay: Int = 6) {
        self.start = start
        self.months = months
        self.maxPerDay = maxPerDay
    }
}

public enum PlanError: Error, CustomStringConvertible {
    case slotOutOfRange(repo: String, slot: Int, length: Int)
    case unknownAnchor(String)
    case anchorCycle(String)
    case duplicateAnchor(String)
    case slotClaimedTwice(repo: String, slot: Int, scenarios: [String])
    case conflictingWrites(repo: String, slot: Int, path: String)
    case missingFile(repo: String, path: String, context: String)
    case scheduleImpossible(commits: Int, days: Int)
    case mergeBeforeBranch(branch: String)
    case mergeConflict(branch: String, path: String)
    case unknownBranch(String)
    case duplicateRepo(String)
    case unknownRepo(String)
    case fragmentAndWrite(path: String)

    public var description: String {
        switch self {
        case let .slotOutOfRange(repo, slot, length): "\(repo): slot \(slot) is outside 0..<\(length)"
        case let .unknownAnchor(name): "unknown anchor \(name)"
        case let .anchorCycle(name): "anchor cycle through \(name)"
        case let .duplicateAnchor(name): "anchor \(name) declared twice"
        case let .slotClaimedTwice(repo, slot, scenarios): "\(repo): slot \(slot) claimed by \(scenarios)"
        case let .conflictingWrites(repo, slot, path): "\(repo): two writes to \(path) in slot \(slot)"
        case let .missingFile(repo, path, context): "\(repo): \(path) does not exist (\(context))"
        case let .scheduleImpossible(commits, days): "cannot fit \(commits) commits into \(days) days"
        case let .mergeBeforeBranch(branch): "\(branch) is merged before its last commit"
        case let .mergeConflict(branch, path): "merging \(branch): main also changed \(path)"
        case let .unknownBranch(name): "unknown branch \(name)"
        case let .duplicateRepo(name): "repository \(name) planned twice"
        case let .unknownRepo(name): "no repository named \(name)"
        case let .fragmentAndWrite(path): "\(path) is assembled from fragments and must not be written directly"
        }
    }
}

/// The plan of one generated repository: a main line of `mainLength` first-parent commits dated by the seeded
/// schedule, file events at positions, shared-file fragments, branches and worktrees.
public final class RepoPlan {
    public let name: String
    public var objectFormat: ObjectFormat
    public var schedule: ScheduleConfig
    /// First-parent commits on main. The fill policy may change it before assembly.
    public var mainLength: Int
    /// Authors for slots no scenario claimed (picked per slot by the seeded RNG).
    public var defaultAuthors = Identity.humans
    /// Message for unclaimed slots, given the paths the slot changes (sorted).
    public var defaultMessage: ([String]) -> String = { paths in
        paths.isEmpty ? "Routine maintenance" : "Update \(paths[0])"
    }

    var events: [MainEvent] = []
    var claims: [(at: Position, meta: CommitMeta, scenario: String)] = []
    var anchors: [String: Position] = [:]
    var fragments: [Fragment] = []
    public private(set) var branches: [BranchPlan] = []
    public private(set) var worktrees: [WorktreePlan] = []
    let seed: UInt64
    var currentScenario: () -> String
    private var cachedDates: (length: Int, dates: [Int64])?

    init(name: String, seed: UInt64, objectFormat: ObjectFormat, schedule: ScheduleConfig, mainLength: Int,
         currentScenario: @escaping () -> String) {
        self.name = name
        self.seed = seed
        self.objectFormat = objectFormat
        self.schedule = schedule
        self.mainLength = mainLength
        self.currentScenario = currentScenario
    }

    // MARK: Planning

    public func anchor(_ name: String, at position: Position) throws {
        guard anchors[name] == nil else { throw PlanError.duplicateAnchor(name) }
        anchors[name] = position
    }

    /// Sets the author, message and trailers of the main-line commit at `position`.
    public func commit(at position: Position, _ meta: CommitMeta) {
        claims.append((position, meta, currentScenario()))
    }

    public func change(_ change: FileChange, at position: Position) {
        events.append(MainEvent(at: position, change: change, scenario: currentScenario()))
    }

    public func write(_ path: String, _ text: String, at position: Position) {
        change(.write(path, Data(text.utf8), .regular), at: position)
    }

    public func write(_ path: String, data: Data, mode: FileMode = .regular, at position: Position) {
        change(.write(path, data, mode), at: position)
    }

    public func delete(_ path: String, at position: Position) {
        change(.delete(path), at: position)
    }

    public func rename(_ from: String, to: String, content: Data? = nil, at position: Position) {
        change(.rename(from: from, to: to, content: content), at: position)
    }

    public func modify(_ path: String, at position: Position, _ transform: @escaping (Data) throws -> Data) {
        change(.modify(path, transform), at: position)
    }

    /// Contributes a section to a shared file. Sections render sorted by (order, key), separated by a blank line.
    public func fragment(file: String, key: String, order: Int, versions: [(at: Position, text: String?)]) {
        fragments.append(Fragment(file: file, key: key, order: order, versions: versions,
                                  scenario: currentScenario()))
    }

    public func fragment(file: String, key: String, order: Int, text: String, from position: Position = .slot(0)) {
        fragment(file: file, key: key, order: order, versions: [(position, text)])
    }

    @discardableResult
    public func branch(_ name: String, from position: Position) -> BranchPlan {
        let plan = BranchPlan(name: name, fork: position, scenario: currentScenario())
        branches.append(plan)
        return plan
    }

    public func worktree(folder: String, branch: String, edits: [(path: String, data: Data?)]) {
        worktrees.append(WorktreePlan(folder: folder, branch: branch, edits: edits))
    }

    // MARK: Queries (for the fill policy and for scenarios)

    /// Every path any scenario event, branch or fragment touches, sorted. Filler must avoid these.
    public var ownedPaths: [String] {
        var paths = Set<String>()
        for event in events { paths.formUnion(event.change.paths) }
        for branch in branches { for commit in branch.commits { for change in commit.changes {
            paths.formUnion(change.paths)
        } } }
        for worktree in worktrees { paths.formUnion(worktree.edits.map(\.path)) }
        for fragment in fragments { paths.insert(fragment.file) }
        return paths.sorted()
    }

    /// Commits a real merge brings into main's history in addition to the main line.
    public var mergedBranchCommitCount: Int {
        branches.reduce(0) { total, branch in
            if case .merged = branch.fate { return total + branch.commits.count }
            return total
        }
    }

    /// Commits reachable from main: the main line plus merged branch commits.
    public var mainHistoryCount: Int { mainLength + mergedBranchCommitCount }

    public func resolve(_ position: Position) throws -> Int {
        try resolve(position, visiting: [])
    }

    private func resolve(_ position: Position, visiting: [String]) throws -> Int {
        let slot: Int
        switch position {
        case let .slot(index): slot = index
        case let .fromEnd(back): slot = mainLength - 1 - back
        case let .fraction(numerator, denominator):
            slot = (mainLength - 1) * numerator / max(denominator, 1)
        case let .daysBeforeHead(days):
            let dates = try self.dates()
            guard let head = dates.last else { throw PlanError.slotOutOfRange(repo: name, slot: 0, length: 0) }
            let limit = head - Int64(days) * 86400
            slot = dates.lastIndex(where: { $0 <= limit }) ?? -1
        case let .anchor(anchorName):
            guard !visiting.contains(anchorName) else { throw PlanError.anchorCycle(anchorName) }
            guard let target = anchors[anchorName] else { throw PlanError.unknownAnchor(anchorName) }
            return try resolve(target, visiting: visiting + [anchorName])
        case let .offset(base, delta):
            slot = try resolve(base, visiting: visiting) + delta
        }
        guard slot >= 0, slot < mainLength else {
            throw PlanError.slotOutOfRange(repo: name, slot: slot, length: mainLength)
        }
        return slot
    }

    /// The commit date (Unix seconds, UTC) of every main-line slot.
    public func dates() throws -> [Int64] {
        if let cachedDates, cachedDates.length == mainLength { return cachedDates.dates }
        var rng = SeededRNG(seed: seed, label: "schedule:" + name)
        let dates = try Schedule.make(count: mainLength, config: schedule, rng: &rng)
        cachedDates = (mainLength, dates)
        return dates
    }
}

/// The seeded commit schedule: active days with 1…maxPerDay commits, seeded gaps, chronological.
public enum Schedule {
    public static func dayCount(_ config: ScheduleConfig) -> Int {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC") ?? .gmt
        let start = Date(timeIntervalSince1970: TimeInterval(config.start))
        let end = calendar.date(byAdding: .month, value: config.months, to: start) ?? start
        return Int((end.timeIntervalSince1970 - start.timeIntervalSince1970) / 86400)
    }

    public static func make(count: Int, config: ScheduleConfig, rng: inout SeededRNG) throws -> [Int64] {
        if count == 0 { return [] }
        let days = dayCount(config)
        guard days > 0, count <= days * config.maxPerDay else {
            throw PlanError.scheduleImpossible(commits: count, days: days)
        }
        var active = [Bool](repeating: true, count: days)
        var day = 0
        while day < days {
            if rng.chance(6, in: 100) {
                let length = rng.int(in: 2 ... 9)
                for gap in day ..< min(days, day + length) { active[gap] = false }
                day += length
            } else {
                day += 1
            }
        }
        active[0] = true
        let activeCount = active.filter(\.self).count
        let mean = max(1, (2 * count + activeCount - 1) / max(activeCount, 1) - 1)
        var counts = active.map { $0 ? rng.int(in: 1 ... min(config.maxPerDay, max(1, mean))) : 0 }
        var total = counts.reduce(0, +)
        while total > count {
            let reducible = counts.indices.filter { counts[$0] > 1 }
            if !reducible.isEmpty {
                counts[rng.pick(reducible)] -= 1
            } else {
                let removable = counts.indices.filter { counts[$0] == 1 && $0 != 0 }
                counts[rng.pick(removable)] = 0
            }
            total -= 1
        }
        while total < count {
            let growable = counts.indices.filter { counts[$0] > 0 && counts[$0] < config.maxPerDay }
            let idle = counts.indices.filter { counts[$0] == 0 }
            if growable.isEmpty || (!idle.isEmpty && rng.chance(1, in: 4)) {
                counts[rng.pick(idle)] = 1
            } else {
                counts[rng.pick(growable)] += 1
            }
            total += 1
        }
        var dates = [Int64]()
        for (index, perDay) in counts.enumerated() where perDay > 0 {
            let dayStart = config.start + Int64(index) * 86400
            var minutes = Set<Int>()
            while minutes.count < perDay {
                minutes.insert(rng.int(in: 8 * 60 ..< 23 * 60))
            }
            for minute in minutes.sorted() {
                dates.append(dayStart + Int64(minute) * 60 + Int64(rng.int(in: 0 ..< 60)))
            }
        }
        return dates
    }
}
