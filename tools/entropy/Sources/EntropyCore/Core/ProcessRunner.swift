import Foundation

public struct ProcessFailure: Error, CustomStringConvertible {
    public let command: String
    public let status: Int32
    public let stderr: String

    public var description: String {
        "`\(command)` exited \(status): \(stderr.trimmingCharacters(in: .whitespacesAndNewlines))"
    }
}

public struct ProcessResult: Sendable {
    public let status: Int32
    public let stdout: Data
    public let stderr: Data

    public var stdoutText: String { String(decoding: stdout, as: UTF8.self) }
}

/// Runs a child process with an explicit environment (never the parent's). Standard streams go through files in a
/// scratch directory, so large outputs (fast-export streams) can never deadlock on a full pipe.
public final class ProcessRunner {
    private let scratch: URL
    private var counter = 0

    public init(scratch: URL) {
        self.scratch = scratch
    }

    public func run(
        _ executable: String, _ arguments: [String], in directory: URL, environment: [String: String],
        stdin: Data? = nil
    ) throws -> ProcessResult {
        counter += 1
        let base = scratch.appendingPathComponent("p\(counter)")
        let inURL = base.appendingPathExtension("in")
        let outURL = base.appendingPathExtension("out")
        let errURL = base.appendingPathExtension("err")
        let manager = FileManager.default
        defer {
            try? manager.removeItem(at: inURL)
            try? manager.removeItem(at: outURL)
            try? manager.removeItem(at: errURL)
        }
        try (stdin ?? Data()).write(to: inURL)
        manager.createFile(atPath: outURL.path, contents: nil)
        manager.createFile(atPath: errURL.path, contents: nil)
        let inHandle = try FileHandle(forReadingFrom: inURL)
        let outHandle = try FileHandle(forWritingTo: outURL)
        let errHandle = try FileHandle(forWritingTo: errURL)
        defer {
            try? inHandle.close()
            try? outHandle.close()
            try? errHandle.close()
        }
        let process = Process()
        process.executableURL = URL(fileURLWithPath: executable)
        process.arguments = arguments
        process.currentDirectoryURL = directory
        process.environment = environment
        process.standardInput = inHandle
        process.standardOutput = outHandle
        process.standardError = errHandle
        try process.run()
        process.waitUntilExit()
        return try ProcessResult(
            status: process.terminationStatus, stdout: Data(contentsOf: outURL), stderr: Data(contentsOf: errURL)
        )
    }

    /// Finds an executable on the PATH of `environment`.
    public static func locate(_ name: String, path: String) -> String? {
        for directory in path.split(separator: ":") {
            let candidate = String(directory) + "/" + name
            if FileManager.default.isExecutableFile(atPath: candidate) { return candidate }
        }
        return nil
    }
}
