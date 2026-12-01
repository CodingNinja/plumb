import Foundation

/// A named scenario (§15.4: tests reference scenarios by name; expectations carry `scenario`).
/// `plan` runs before assembly and only plans; work that needs commit ids goes in `ScenarioContext.afterImport`.
public struct Scenario: Sendable {
    public let name: String
    public let plan: @Sendable (ScenarioContext) throws -> Void

    public init(_ name: String, _ plan: @escaping @Sendable (ScenarioContext) throws -> Void) {
        self.name = name
        self.plan = plan
    }
}

/// Shared expectation recording for the planning and the after-import phases.
public protocol ExpectationRecorder: AnyObject {
    var scenarioName: String { get }
    var primaryRepoName: String? { get }
    var builder: ExpectationsBuilder { get }
}

public extension ExpectationRecorder {
    /// Records an expected finding. Its line is resolved from the final files (by needle) after assembly.
    func expect(rule: String, path: String, line: LineTarget, severity: Severity, basis: Basis,
                repo: String? = nil, snapshot: Snapshot = .head, details: [String: JSONValue]? = nil) throws {
        guard let repoName = repo ?? primaryRepoName else {
            throw ExpectationError.noPrimaryRepo(scenario: scenarioName)
        }
        let finding = ExpectedFinding(
            scenario: scenarioName, rule: rule, repo: repoName, path: path, line: 0, severity: severity,
            basis: basis, defaultState: FindingState.defaultState(for: basis), snapshot: snapshot.encoded,
            needle: nil, byteOffset: nil, details: details
        )
        builder.addFinding(finding, target: line, snapshot: snapshot)
    }

    /// Appends to any other section (`$0.expectedClusters.append(…)`, `$0.negative.append(…)`, …).
    func record(_ body: (inout Expectations) -> Void) {
        body(&builder.expectations)
    }
}

/// What a scenario sees while planning.
public final class ScenarioContext: ExpectationRecorder {
    public let seed: UInt64
    public let profile: ProfileSpec
    public internal(set) var scenarioName = "setup"
    public let builder: ExpectationsBuilder
    var repos: [String: RepoPlan] = [:]
    var repoOrder: [String] = []
    var hooks: [(scenario: String, hook: (AssemblyEnvironment) throws -> Void)] = []

    init(seed: UInt64, profile: ProfileSpec) {
        self.seed = seed
        self.profile = profile
        builder = ExpectationsBuilder(seed: seed, profile: profile.name, asOf: profile.asOf)
    }

    public var primaryRepoName: String? { profile.primaryRepo }

    /// An RNG stream private to the current scenario (and `label`): adding a scenario never shifts another's.
    public func rng(_ label: String = "") -> SeededRNG {
        SeededRNG(seed: seed, label: scenarioName + "/" + label)
    }

    /// Plans a new repository at <out>/<name>.
    @discardableResult
    public func createRepo(_ name: String, mainLength: Int, objectFormat: ObjectFormat = .sha1,
                           schedule: ScheduleConfig = ScheduleConfig()) throws -> RepoPlan {
        guard repos[name] == nil else { throw PlanError.duplicateRepo(name) }
        let plan = RepoPlan(name: name, seed: seed, objectFormat: objectFormat, schedule: schedule,
                            mainLength: mainLength, currentScenario: { [unowned self] in scenarioName })
        repos[name] = plan
        repoOrder.append(name)
        return plan
    }

    public func repo(_ name: String) throws -> RepoPlan {
        guard let plan = repos[name] else { throw PlanError.unknownRepo(name) }
        return plan
    }

    /// The profile's primary repository (telltale for `small`).
    public func primaryRepo() throws -> RepoPlan {
        guard let name = profile.primaryRepo else { throw ExpectationError.noPrimaryRepo(scenario: scenarioName) }
        return try repo(name)
    }

    /// Runs after every planned repository is assembled, in registration order: CLI git work (clones, rebases,
    /// rewrites), ledger seeds, transcripts, refusal texts, and expectations that need commit ids.
    public func afterImport(_ hook: @escaping (AssemblyEnvironment) throws -> Void) {
        hooks.append((scenarioName, hook))
    }
}

public enum OutputError: Error, CustomStringConvertible {
    case badRelativePath(String)
    case containsAbsoluteOut(String)
    case notReplaceable(String)
    case unknownProfile(String)
    case profileNotInVersion(String)

    public var description: String {
        switch self {
        case let .badRelativePath(path): "output path must be relative, without .. or .git: \(path)"
        case let .containsAbsoluteOut(path): "\(path) contains the absolute output path"
        case let .notReplaceable(path): "\(path) exists, is not empty and was not made by entropy; refusing to replace it"
        case let .unknownProfile(name): "unknown profile \(name)"
        case let .profileNotInVersion(name): "profile \(name) not in generator_version \(Generator.version)"
        }
    }
}

/// What an after-import hook sees: the assembled repositories and git, plus output writers.
public final class AssemblyEnvironment: ExpectationRecorder {
    public let seed: UInt64
    public let git: DeterministicGit
    public let scenarioName: String
    public let primaryRepoName: String?
    public let builder: ExpectationsBuilder
    let assemblies: [String: RepoAssembly]

    init(seed: UInt64, git: DeterministicGit, scenario: String, primaryRepo: String?, builder: ExpectationsBuilder,
         assemblies: [String: RepoAssembly]) {
        self.seed = seed
        self.git = git
        scenarioName = scenario
        primaryRepoName = primaryRepo
        self.builder = builder
        self.assemblies = assemblies
    }

    public var out: URL { git.out }

    public func repo(_ name: String) throws -> RepoAssembly {
        guard let assembly = assemblies[name] else { throw PlanError.unknownRepo(name) }
        return assembly
    }

    public func primaryRepo() throws -> RepoAssembly {
        guard let name = primaryRepoName else { throw ExpectationError.noPrimaryRepo(scenario: scenarioName) }
        return try repo(name)
    }

    /// The ledger `repositories.id` for a repository folder.
    public func repositoryID(_ repo: String) -> String {
        DerivedUUID.repository(seed: seed, repo: repo)
    }

    /// Writes a non-repository file under <out> (transcripts/…, refusals/…).
    public func writeFile(_ relativePath: String, _ data: Data) throws {
        let parts = relativePath.split(separator: "/", omittingEmptySubsequences: false)
        guard !relativePath.hasPrefix("/"), !parts.contains(where: { $0.isEmpty || $0 == ".." || $0 == ".git" })
        else { throw OutputError.badRelativePath(relativePath) }
        let url = out.appendingPathComponent(relativePath)
        try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
        try data.write(to: url)
    }

    public func writeFile(_ relativePath: String, _ text: String) throws {
        try writeFile(relativePath, Data(text.utf8))
    }

    /// Writes <out>/ledger-seed/<scenario>.json canonically.
    public func writeLedgerSeed(_ seed: LedgerSeed) throws {
        try writeFile("ledger-seed/\(seed.scenario).json", CanonicalJSON.encode(seed))
    }
}

/// A profile: its primary repository, as_of instant, setup, ordered scenarios and fill policy.
public struct ProfileSpec: Sendable {
    public var name: String
    public var primaryRepo: String?
    public var asOf: String?
    public var setup: @Sendable (ScenarioContext) throws -> Void
    public var scenarios: [Scenario]
    /// Runs after every scenario has planned (telltale: top up to 148 docs, ~120 sources, 420 commits).
    public var fill: Scenario?

    public init(name: String, primaryRepo: String?, asOf: String?, scenarios: [Scenario], fill: Scenario? = nil,
                setup: @escaping @Sendable (ScenarioContext) throws -> Void = { _ in }) {
        self.name = name
        self.primaryRepo = primaryRepo
        self.asOf = asOf
        self.scenarios = scenarios
        self.fill = fill
        self.setup = setup
    }
}
