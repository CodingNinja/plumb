import Foundation

/// `<out>/.entropy`: identifies a tree entropy made (so it may be replaced) and carries the relocation manifest.
struct OutputMarker: Codable, Equatable {
    var generatorVersion = Generator.version
    var seed: UInt64
    var profile: String
    var relocations: RelocationManifest
}

public struct CacheConfig: Sendable {
    /// fixtures/.cache
    public var root: URL
    /// sha256 over tools/entropy/Sources, so the cache never serves output from old sources.
    public var sourceFingerprint: String

    public init(root: URL, sourceFingerprint: String) {
        self.root = root
        self.sourceFingerprint = sourceFingerprint
    }

    /// The default for a checkout: <repo>/fixtures/.cache, fingerprinting the Sources folder this binary was
    /// built from. Nil when those sources are not on disk (then the cache is off).
    public static func forCheckout() -> CacheConfig? {
        let sources = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent()
        guard let fingerprint = try? sourceFingerprint(sources) else { return nil }
        let checkout = sources.deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        return CacheConfig(root: checkout.appendingPathComponent("fixtures/.cache"), sourceFingerprint: fingerprint)
    }

    /// sha256 over (relative path, bytes) of every file under `sources`, sorted by path.
    public static func sourceFingerprint(_ sources: URL) throws -> String {
        let manager = FileManager.default
        guard let enumerator = manager.enumerator(at: sources, includingPropertiesForKeys: [.isRegularFileKey]) else {
            throw CocoaError(.fileReadNoSuchFile)
        }
        var files = [(String, URL)]()
        let base = sources.resolvingSymlinksInPath().path
        for case let url as URL in enumerator {
            guard try url.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile == true else { continue }
            let path = url.resolvingSymlinksInPath().path
            files.append((String(path.dropFirst(base.count)), url))
        }
        guard !files.isEmpty else { throw CocoaError(.fileReadNoSuchFile) }
        var stream = Data()
        for (relative, url) in files.sorted(by: { FixtureHash.byteOrder($0.0, $1.0) }) {
            let bytes = try Data(contentsOf: url)
            stream.append(Data("\(relative)\0\(bytes.count)\0".utf8))
            stream.append(bytes)
        }
        return Digest.sha256Hex(stream)
    }

    func key(seed: UInt64, profile: String) -> String {
        Digest.sha256Hex("generator_version=\(Generator.version)\nseed=\(seed)\nprofile=\(profile)\nsources=\(sourceFingerprint)\n")
    }
}

public struct GenerationOutcome: Sendable {
    public var cacheHit: Bool
}

public enum Generator {
    public static let version = 3

    /// Generates `spec` for `seed` into `out` (replacing an earlier entropy tree there), using `cache` if given.
    @discardableResult
    public static func generate(spec: ProfileSpec, seed: UInt64, out: URL, cache: CacheConfig?) throws
        -> GenerationOutcome {
        let manager = FileManager.default
        try prepare(out)
        let scratch = try makeScratch()
        defer { try? manager.removeItem(at: scratch) }
        let cacheEntry = cache.map { $0.root.appendingPathComponent($0.key(seed: seed, profile: spec.name)) }

        if let cacheEntry, manager.fileExists(atPath: cacheEntry.appendingPathComponent(".entropy").path) {
            try manager.removeItem(at: out)
            try copyTree(cacheEntry, to: out, scratch: scratch)
            let decoder = JSONDecoder()
            decoder.keyDecodingStrategy = .convertFromSnakeCase
            let marker = try decoder.decode(OutputMarker.self,
                                            from: Data(contentsOf: out.appendingPathComponent(".entropy")))
            let git = try DeterministicGit(out: out, scratch: scratch)
            try git.applyRelocations(marker.relocations)
            return GenerationOutcome(cacheHit: true)
        }

        let git = try DeterministicGit(out: out, scratch: scratch)
        let context = ScenarioContext(seed: seed, profile: spec)
        try spec.setup(context)
        for scenario in spec.scenarios + (spec.fill.map { [$0] } ?? []) {
            context.scenarioName = scenario.name
            try scenario.plan(context)
        }
        var assemblies = [String: RepoAssembly]()
        for name in context.repoOrder {
            context.scenarioName = "assembly"
            assemblies[name] = try Assembler.assemble(context.repo(name), git: git)
        }
        for (scenario, hook) in context.hooks {
            try hook(AssemblyEnvironment(seed: seed, git: git, scenario: scenario, primaryRepo: spec.primaryRepo,
                                         builder: context.builder, assemblies: assemblies))
        }
        let expectations = try context.builder.finalize(git: git)
        try CanonicalJSON.encode(expectations).write(to: out.appendingPathComponent("expectations.json"))
        let marker = OutputMarker(seed: seed, profile: spec.name, relocations: git.relocations)
        try CanonicalJSON.encode(marker).write(to: out.appendingPathComponent(".entropy"))
        try audit(git.out)

        if let cache, let cacheEntry {
            try manager.createDirectory(at: cache.root, withIntermediateDirectories: true)
            let partial = cache.root.appendingPathComponent(cacheEntry.lastPathComponent + ".partial-\(getpid())")
            try? manager.removeItem(at: partial)
            try copyTree(out, to: partial, scratch: scratch)
            if (try? manager.moveItem(at: partial, to: cacheEntry)) == nil {
                try? manager.removeItem(at: partial)
            }
        }
        return GenerationOutcome(cacheHit: false)
    }

    /// Refuses to replace anything that is neither empty nor an earlier entropy tree.
    static func prepare(_ out: URL) throws {
        let manager = FileManager.default
        var isDirectory: ObjCBool = false
        if manager.fileExists(atPath: out.path, isDirectory: &isDirectory) {
            guard isDirectory.boolValue else { throw OutputError.notReplaceable(out.path) }
            let contents = try manager.contentsOfDirectory(atPath: out.path)
            if !contents.isEmpty {
                guard contents.contains(".entropy") else { throw OutputError.notReplaceable(out.path) }
                try manager.removeItem(at: out)
            }
        }
        try manager.createDirectory(at: out, withIntermediateDirectories: true)
    }

    static func makeScratch() throws -> URL {
        var template = Array((NSTemporaryDirectory() + "entropy.XXXXXX").utf8CString)
        guard let path = template.withUnsafeMutableBufferPointer({ mkdtemp($0.baseAddress) }) else {
            throw CocoaError(.fileWriteUnknown)
        }
        return URL(fileURLWithPath: String(cString: path))
    }

    /// `cp -cR`: APFS clones, so cache writes and hits cost almost nothing.
    static func copyTree(_ source: URL, to destination: URL, scratch: URL) throws {
        let runner = ProcessRunner(scratch: scratch)
        let result = try runner.run("/bin/cp", ["-cR", source.path, destination.path], in: scratch,
                                    environment: ["PATH": "/usr/bin:/bin", "LC_ALL": "C"])
        guard result.status == 0 else {
            throw ProcessFailure(command: "cp -cR \(source.path) \(destination.path)", status: result.status,
                                 stderr: String(decoding: result.stderr, as: UTF8.self))
        }
    }

    /// Nothing outside git's own bookkeeping may contain the absolute output path.
    static func audit(_ out: URL) throws {
        let needles = Set([out.path, out.resolvingSymlinksInPath().path]).map { Data($0.utf8) }
        try auditDirectory(out, relative: "", needles: needles)
    }

    private static func auditDirectory(_ url: URL, relative: String, needles: [Data]) throws {
        let manager = FileManager.default
        let isBare = !manager.fileExists(atPath: url.appendingPathComponent(".git").path)
            && manager.fileExists(atPath: url.appendingPathComponent("HEAD").path)
            && manager.fileExists(atPath: url.appendingPathComponent("objects").path)
            && manager.fileExists(atPath: url.appendingPathComponent("refs").path)
        if isBare { return }
        for name in try manager.contentsOfDirectory(atPath: url.path) where name != ".git" {
            let child = url.appendingPathComponent(name)
            let childRelative = relative.isEmpty ? name : relative + "/" + name
            let type = try manager.attributesOfItem(atPath: child.path)[.type] as? FileAttributeType
            if type == .typeDirectory {
                try auditDirectory(child, relative: childRelative, needles: needles)
            } else if type == .typeRegular {
                let data = try Data(contentsOf: child, options: .alwaysMapped)
                if needles.contains(where: { data.range(of: $0) != nil }) {
                    throw OutputError.containsAbsoluteOut(childRelative)
                }
            }
        }
    }
}
