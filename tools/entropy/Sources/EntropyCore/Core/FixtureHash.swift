import CryptoKit
import Foundation

/// One sha256 over a generated tree that ignores git internals and absolute paths:
/// for every repository and worktree (sorted by relative path): object format, shallowness, for-each-ref name+oid,
/// symbolic HEAD, HEAD^{tree}, `status --porcelain -z` and the bytes of every file status lists; plus the bytes of
/// every file outside any repository. Equal trees in two different directories hash equal.
public enum FixtureHash {
    public static func compute(_ root: URL, scratch: URL) throws -> String {
        let git = try DeterministicGit(out: root, scratch: scratch)
        let base = git.out
        var repos = [String]()
        var plainFiles = [String]()
        try walk(base, relative: "", repos: &repos, files: &plainFiles)

        var hasher = SHA256()
        func feed(_ label: String, _ data: Data) {
            hasher.update(data: Data("\(label)\0\(data.count)\0".utf8))
            hasher.update(data: data)
        }
        func feed(_ label: String, _ text: String) {
            feed(label, Data(text.utf8))
        }

        for repo in repos.sorted(by: byteOrder) {
            let url = repo.isEmpty ? base : base.appendingPathComponent(repo)
            feed("repo", repo)
            let isBare = try git.text(["rev-parse", "--is-bare-repository"], in: url) == "true"
            feed("bare", isBare ? "1" : "0")
            feed("format", try git.text(["rev-parse", "--show-object-format"], in: url))
            feed("shallow", try git.text(["rev-parse", "--is-shallow-repository"], in: url))
            let gitDir = try git.text(["rev-parse", "--git-dir"], in: url)
            let shallowFile = URL(fileURLWithPath: gitDir, relativeTo: url).appendingPathComponent("shallow")
            if let shallow = FileManager.default.contents(atPath: shallowFile.path) {
                feed("shallow-commits", shallow)
            }
            feed("refs", try git.run(["for-each-ref", "--format=%(refname) %(objectname)"], in: url).stdout)
            let symbolic = try git.run(["symbolic-ref", "-q", "HEAD"], in: url, allowFailure: true)
            feed("head", symbolic.status == 0 ? symbolic.stdout : Data("detached".utf8))
            let head = try git.run(["rev-parse", "-q", "--verify", "HEAD"], in: url, allowFailure: true)
            feed("head-oid", head.status == 0 ? head.stdout : Data("unborn".utf8))
            let tree = try git.run(["rev-parse", "-q", "--verify", "HEAD^{tree}"], in: url, allowFailure: true)
            feed("head-tree", tree.status == 0 ? tree.stdout : Data("unborn".utf8))
            if isBare { continue }
            let status = try git.run(
                ["status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=traditional",
                 "--no-renames"], in: url
            ).stdout
            feed("status", status)
            for path in statusPaths(status) {
                try feedFile(url.appendingPathComponent(path), label: "dirty " + path, into: feed)
            }
        }
        for file in plainFiles.sorted(by: byteOrder) {
            try feedFile(base.appendingPathComponent(file), label: "file " + file, into: feed)
        }
        return Digest.hex(hasher.finalize())
    }

    static func byteOrder(_ lhs: String, _ rhs: String) -> Bool {
        Array(lhs.utf8).lexicographicallyPrecedes(Array(rhs.utf8))
    }

    /// Paths of `status --porcelain=v1 -z --no-renames` entries ("XY path\0").
    static func statusPaths(_ status: Data) -> [String] {
        status.split(separator: 0).compactMap { entry in
            guard entry.count > 3 else { return nil }
            let path = String(decoding: entry.dropFirst(3), as: UTF8.self)
            return path.hasSuffix("/") ? nil : path
        }
    }

    private static func feedFile(_ url: URL, label: String, into feed: (String, Data) -> Void) throws {
        let manager = FileManager.default
        guard let attributes = try? manager.attributesOfItem(atPath: url.path) else {
            feed(label, Data("absent".utf8))
            return
        }
        let type = attributes[.type] as? FileAttributeType
        if type == .typeSymbolicLink {
            feed(label + " symlink", Data(try manager.destinationOfSymbolicLink(atPath: url.path).utf8))
        } else if type == .typeRegular {
            let permissions = (attributes[.posixPermissions] as? NSNumber)?.intValue ?? 0
            feed(label + (permissions & 0o100 != 0 ? " x" : " -"), try Data(contentsOf: url))
        }
    }

    private static func isRepositoryRoot(_ url: URL) -> Bool {
        let manager = FileManager.default
        if manager.fileExists(atPath: url.appendingPathComponent(".git").path) { return true }
        var isDirectory: ObjCBool = false
        return manager.fileExists(atPath: url.appendingPathComponent("HEAD").path)
            && manager.fileExists(atPath: url.appendingPathComponent("objects").path, isDirectory: &isDirectory)
            && isDirectory.boolValue
            && manager.fileExists(atPath: url.appendingPathComponent("refs").path)
    }

    /// Collects repository roots and the files that lie outside every repository.
    private static func walk(_ url: URL, relative: String, repos: inout [String], files: inout [String]) throws {
        let manager = FileManager.default
        if isRepositoryRoot(url) {
            repos.append(relative)
            let bare = !manager.fileExists(atPath: url.appendingPathComponent(".git").path)
            if bare { return }
            try findNestedRepositories(url, relative: relative, repos: &repos, files: &files)
            return
        }
        for name in try manager.contentsOfDirectory(atPath: url.path).sorted(by: byteOrder) {
            let child = url.appendingPathComponent(name)
            let childRelative = relative.isEmpty ? name : relative + "/" + name
            let attributes = try manager.attributesOfItem(atPath: child.path)
            if attributes[.type] as? FileAttributeType == .typeDirectory {
                try walk(child, relative: childRelative, repos: &repos, files: &files)
            } else {
                files.append(childRelative)
            }
        }
    }

    /// Inside a work tree, only nested repositories matter: status already covers every other file.
    private static func findNestedRepositories(_ url: URL, relative: String, repos: inout [String],
                                               files: inout [String]) throws {
        let manager = FileManager.default
        for name in try manager.contentsOfDirectory(atPath: url.path).sorted(by: byteOrder) where name != ".git" {
            let child = url.appendingPathComponent(name)
            let attributes = try manager.attributesOfItem(atPath: child.path)
            guard attributes[.type] as? FileAttributeType == .typeDirectory else { continue }
            let childRelative = relative.isEmpty ? name : relative + "/" + name
            if isRepositoryRoot(child) {
                try walk(child, relative: childRelative, repos: &repos, files: &files)
            } else {
                try findNestedRepositories(child, relative: childRelative, repos: &repos, files: &files)
            }
        }
    }
}
