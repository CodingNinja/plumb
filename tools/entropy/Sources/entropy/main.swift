import EntropyCore
import Foundation

let usage = """
usage: entropy --seed <UInt64> --profile <\(Registry.m1Profiles.joined(separator: "|"))> --out <dir> [--no-cache] [--timing]
       entropy hash <dir>
"""

func fail(_ message: String, code: Int32) -> Never {
    FileHandle.standardError.write(Data(("entropy: " + message + "\n").utf8))
    exit(code)
}

func absolute(_ path: String) -> URL {
    let base = URL(fileURLWithPath: FileManager.default.currentDirectoryPath, isDirectory: true)
    return URL(fileURLWithPath: path, relativeTo: base).standardizedFileURL
}

var arguments = Array(CommandLine.arguments.dropFirst())

if arguments.first == "hash" {
    guard arguments.count == 2 else { fail("hash takes exactly one directory\n" + usage, code: 2) }
    do {
        var template = Array((NSTemporaryDirectory() + "entropy-hash.XXXXXX").utf8CString)
        guard let scratchPath = template.withUnsafeMutableBufferPointer({ mkdtemp($0.baseAddress) }) else {
            fail("cannot create a scratch directory", code: 1)
        }
        let scratch = URL(fileURLWithPath: String(cString: scratchPath))
        defer { try? FileManager.default.removeItem(at: scratch) }
        print(try FixtureHash.compute(absolute(arguments[1]), scratch: scratch))
    } catch {
        fail("\(error)", code: 1)
    }
    exit(0)
}

var seed: UInt64?
var profileName: String?
var outPath: String?
var useCache = true
var timing = false
while !arguments.isEmpty {
    let flag = arguments.removeFirst()
    switch flag {
    case "--seed", "--profile", "--out":
        guard !arguments.isEmpty else { fail("\(flag) needs a value\n" + usage, code: 2) }
        let value = arguments.removeFirst()
        if flag == "--seed" {
            guard let parsed = UInt64(value) else { fail("--seed must be a UInt64, got \(value)", code: 2) }
            seed = parsed
        } else if flag == "--profile" {
            profileName = value
        } else {
            outPath = value
        }
    case "--no-cache": useCache = false
    case "--timing": timing = true
    case "-h", "--help":
        print(usage)
        exit(0)
    default:
        fail("unknown argument \(flag)\n" + usage, code: 2)
    }
}
guard let seed, let profileName, let outPath else { fail("--seed, --profile and --out are required\n" + usage, code: 2) }

let spec: ProfileSpec
do {
    spec = try Registry.profile(named: profileName)
} catch {
    fail("\(error)", code: 2)
}

let clock = ContinuousClock()
let started = clock.now
do {
    let outcome = try Generator.generate(spec: spec, seed: seed, out: absolute(outPath),
                                         cache: useCache ? CacheConfig.forCheckout() : nil)
    if timing {
        let elapsed = clock.now - started
        let seconds = Double(elapsed.components.seconds) + Double(elapsed.components.attoseconds) / 1e18
        FileHandle.standardError.write(Data(String(format: "entropy: %@ %.3f s%@\n", profileName, seconds,
                                                   outcome.cacheHit ? " (cache hit)" : "").utf8))
    }
} catch {
    fail("\(error)", code: 1)
}
