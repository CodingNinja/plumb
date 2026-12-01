import Foundation

/// Everything that ties a generated tree to its absolute location: linked worktrees (git stores absolute gitdir
/// paths) and file:// remotes. Stored with paths relative to <out>, so a cached tree can be relocated.
public struct RelocationManifest: Codable, Sendable, Equatable {
    public struct Worktree: Codable, Sendable, Equatable {
        public var repo: String
        public var worktree: String
    }

    public struct Remote: Codable, Sendable, Equatable {
        public var repo: String
        public var name: String
        public var target: String
    }

    public var worktrees: [Worktree] = []
    public var remotes: [Remote] = []
}

public enum GitError: Error, CustomStringConvertible {
    case gitNotFound
    case outsideOutput(String)
    case badMarks(String)
    case badWorktreeLink(String)

    public var description: String {
        switch self {
        case .gitNotFound: "git was not found on PATH"
        case let .outsideOutput(path): "path is not inside the output directory: \(path)"
        case let .badMarks(line): "unexpected fast-import marks line: \(line)"
        case let .badWorktreeLink(text): "unexpected worktree .git file: \(text)"
        }
    }
}

/// Runs git with an isolated, fully explicit environment: no system or global config, a scratch HOME, UTC,
/// the C locale, and a ceiling at <out> so discovery can never climb into an enclosing repository.
public final class DeterministicGit {
    public let out: URL
    public let executable: String
    public private(set) var relocations = RelocationManifest()
    private let runner: ProcessRunner
    private let home: URL
    private let path: String

    /// The `-c` options passed to every git invocation.
    public static let configFlags = [
        "-c", "init.defaultBranch=main", "-c", "core.autocrlf=false", "-c", "commit.gpgsign=false",
        "-c", "tag.gpgsign=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "core.fsmonitor=false",
        "-c", "core.quotepath=false", "-c", "advice.detachedHead=false", "-c", "protocol.file.allow=always",
    ]

    /// `out` must already exist; it is resolved through symlinks so relative paths are computed consistently.
    public init(out: URL, scratch: URL) throws {
        self.out = out.resolvingSymlinksInPath()
        let inherited = ProcessInfo.processInfo.environment["PATH"] ?? "/usr/bin:/bin"
        path = inherited
        guard let git = ProcessRunner.locate("git", path: inherited) else { throw GitError.gitNotFound }
        executable = git
        home = scratch.appendingPathComponent("home")
        try FileManager.default.createDirectory(at: home, withIntermediateDirectories: true)
        let processScratch = scratch.appendingPathComponent("proc")
        try FileManager.default.createDirectory(at: processScratch, withIntermediateDirectories: true)
        runner = ProcessRunner(scratch: processScratch)
    }

    public func environment(author: Identity? = nil, committer: Identity? = nil, date: Int64? = nil,
                            extra: [String: String] = [:]) -> [String: String] {
        var env = [
            "PATH": path, "HOME": home.path, "TZ": "UTC", "LC_ALL": "C", "LANG": "C",
            "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_TERMINAL_PROMPT": "0",
            "GIT_CEILING_DIRECTORIES": out.path, "GIT_PAGER": "cat", "GIT_EDITOR": "true",
        ]
        if let author {
            env["GIT_AUTHOR_NAME"] = author.name
            env["GIT_AUTHOR_EMAIL"] = author.email
        }
        if let committer = committer ?? author {
            env["GIT_COMMITTER_NAME"] = committer.name
            env["GIT_COMMITTER_EMAIL"] = committer.email
        }
        if let date {
            env["GIT_AUTHOR_DATE"] = "@\(date) +0000"
            env["GIT_COMMITTER_DATE"] = "@\(date) +0000"
        }
        for (key, value) in extra { env[key] = value }
        return env
    }

    /// Runs `git <configFlags> <arguments>` in `directory`. Throws on a non-zero exit unless `allowFailure`.
    @discardableResult
    public func run(_ arguments: [String], in directory: URL, author: Identity? = nil, committer: Identity? = nil,
                    date: Int64? = nil, stdin: Data? = nil, extraEnv: [String: String] = [:],
                    allowFailure: Bool = false) throws -> ProcessResult {
        let result = try runner.run(
            executable, Self.configFlags + arguments, in: directory,
            environment: environment(author: author, committer: committer, date: date, extra: extraEnv), stdin: stdin
        )
        if result.status != 0, !allowFailure {
            throw ProcessFailure(command: "git " + arguments.joined(separator: " "), status: result.status,
                                 stderr: String(decoding: result.stderr, as: UTF8.self))
        }
        return result
    }

    /// Trimmed stdout of a successful git command.
    public func text(_ arguments: [String], in directory: URL) throws -> String {
        try run(arguments, in: directory).stdoutText.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public func relativePath(_ url: URL) throws -> String {
        let full = url.standardizedFileURL.path
        let base = out.path
        if full == base { return "." }
        guard full.hasPrefix(base + "/") else { throw GitError.outsideOutput(full) }
        return String(full.dropFirst(base.count + 1))
    }

    public func url(_ relative: String) -> URL {
        relative == "." ? out : out.appendingPathComponent(relative)
    }

    public func initRepository(at repo: URL, format: ObjectFormat = .sha1, bare: Bool = false) throws {
        try FileManager.default.createDirectory(at: repo, withIntermediateDirectories: true)
        var arguments = ["init", "-q", "--object-format=\(format.rawValue)"]
        if bare { arguments.append("--bare") }
        try run(arguments + ["."], in: repo)
    }

    /// Imports one fast-import stream and returns mark → object id.
    public func fastImport(repo: URL, stream: Data) throws -> [Int: String] {
        let gitDir = try text(["rev-parse", "--absolute-git-dir"], in: repo)
        let marksURL = URL(fileURLWithPath: gitDir).appendingPathComponent("entropy-marks")
        try run(["fast-import", "--quiet", "--done", "--export-marks=\(marksURL.path)"], in: repo, stdin: stream)
        let content = try String(contentsOf: marksURL, encoding: .utf8)
        try FileManager.default.removeItem(at: marksURL)
        var result = [Int: String]()
        for line in content.split(separator: "\n") {
            let parts = line.split(separator: " ")
            guard parts.count == 2, parts[0].hasPrefix(":"), let mark = Int(parts[0].dropFirst()) else {
                throw GitError.badMarks(String(line))
            }
            result[mark] = String(parts[1])
        }
        return result
    }

    /// Makes the work tree and index match HEAD (after a fast-import into a non-bare repository).
    public func checkoutHead(repo: URL) throws {
        try run(["reset", "-q", "--hard", "HEAD"], in: repo)
    }

    public func createBranch(repo: URL, name: String, at revision: String) throws {
        try run(["branch", "-f", name, revision], in: repo)
    }

    public func deleteRef(repo: URL, _ ref: String) throws {
        try run(["update-ref", "-d", ref], in: repo)
    }

    /// `git worktree add <path> <branch>` (or `--detach <revision>`), recorded for relocation.
    public func worktreeAdd(repo: URL, path worktree: URL, branch: String, detach: Bool = false) throws {
        var arguments = ["worktree", "add", "-q"]
        if detach { arguments.append("--detach") }
        try run(arguments + [worktree.path, branch], in: repo)
        try relocations.worktrees.append(.init(repo: relativePath(repo), worktree: relativePath(worktree)))
    }

    /// `git clone` from a sibling under <out> through a file:// URL (needed for --depth and --filter), recorded
    /// for relocation. `options` are extra clone flags such as `["--depth", "20"]` or `["--filter=blob:none"]`.
    public func clone(source: URL, destination: URL, options: [String] = [], remoteName: String = "origin") throws {
        let parent = destination.deletingLastPathComponent()
        try FileManager.default.createDirectory(at: parent, withIntermediateDirectories: true)
        try run(["clone", "-q", "--origin", remoteName] + options + ["file://" + source.path, destination.path],
                in: parent)
        try relocations.remotes.append(.init(repo: relativePath(destination), name: remoteName,
                                             target: relativePath(source)))
    }

    public func cloneShallow(source: URL, destination: URL, depth: Int, branch: String = "main") throws {
        try clone(source: source, destination: destination, options: ["--depth", String(depth), "--branch", branch])
    }

    /// The fast-export | fast-import rewrite primitive (what `git filter-repo` does, without depending on it).
    /// `transform` edits the export stream; to change every commit id it must change something in every commit.
    public func rewriteHistory(source: URL, destination: URL, format: ObjectFormat = .sha1,
                               transform: (Data) throws -> Data) throws {
        let exported = try run(
            ["fast-export", "--all", "--signed-tags=strip", "--tag-of-filtered-object=drop", "--reencode=no",
             "--show-original-ids"], in: source
        ).stdout
        try initRepository(at: destination, format: format)
        try run(["fast-import", "--quiet", "--force"], in: destination, stdin: transform(exported))
        let head = try run(["symbolic-ref", "-q", "HEAD"], in: source, allowFailure: true)
        if head.status == 0 {
            try run(["symbolic-ref", "HEAD", head.stdoutText.trimmingCharacters(in: .whitespacesAndNewlines)],
                    in: destination)
            try checkoutHead(repo: destination)
        }
    }

    /// Re-points worktrees and remotes after a tree was copied to `out` (cache hit). The two worktree links are
    /// rewritten directly: `git worktree repair` follows the stale link back to the original tree when it still
    /// exists, and would leave the copy attached to it.
    public func applyRelocations(_ manifest: RelocationManifest) throws {
        for link in manifest.worktrees {
            let repo = url(link.repo)
            let dotGit = repo.appendingPathComponent(".git")
            var isDirectory: ObjCBool = false
            let commonDir = FileManager.default.fileExists(atPath: dotGit.path, isDirectory: &isDirectory)
                && isDirectory.boolValue ? dotGit : repo
            let worktree = url(link.worktree)
            let pointer = worktree.appendingPathComponent(".git")
            let current = try String(contentsOf: pointer, encoding: .utf8)
            guard current.hasPrefix("gitdir: ") else { throw GitError.badWorktreeLink(current) }
            let id = URL(fileURLWithPath: current.dropFirst(8).trimmingCharacters(in: .whitespacesAndNewlines))
                .lastPathComponent
            let adminDir = commonDir.appendingPathComponent("worktrees").appendingPathComponent(id)
            try Data("gitdir: \(adminDir.path)\n".utf8).write(to: pointer)
            try Data("\(pointer.path)\n".utf8).write(to: adminDir.appendingPathComponent("gitdir"))
        }
        for remote in manifest.remotes {
            try run(["remote", "set-url", remote.name, "file://" + url(remote.target).path], in: url(remote.repo))
        }
        relocations = manifest
    }
}
