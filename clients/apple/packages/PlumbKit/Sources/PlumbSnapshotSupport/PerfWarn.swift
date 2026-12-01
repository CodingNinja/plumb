import Foundation

/// Timing checks are warnings, never failures (PO rule, 2026-11-25). An assertion about HOW LONG something takes
/// prints `PERF-WARN <metric>: <measured> (budget <n>, load <1-min load avg>)`, appends one JSON line to
/// `.build/perf-warnings.jsonl` at the repo (or worktree) root and returns. Correctness deadlines (a wait for
/// something that must happen, a hang guard, `.timeLimit`) stay ordinary failures; only "it finished, but too
/// slowly" goes through here. Test-only: the apps never link this module.
public enum PerfWarn {
    /// Warns when `measured` exceeds `budget`; returns whether it did.
    @discardableResult
    public static func check(
        _ metric: String, measured: Double, budget: Double, unit: String = "ms", test: String = #function, filePath: String = #filePath
    ) -> Bool {
        guard measured > budget else { return false }
        let load = loadAverage()
        print("PERF-WARN \(metric): \(format(measured)) \(unit) (budget \(format(budget)) \(unit), load \(load))")
        record(metric: metric, measured: measured, budget: budget, unit: unit, load: load, test: test, filePath: filePath)
        return true
    }

    /// Warns when a duration exceeds `budget`; returns whether it did.
    @discardableResult
    public static func check(
        _ metric: String, measured: Duration, budget: Duration, test: String = #function, filePath: String = #filePath
    ) -> Bool {
        check(metric, measured: milliseconds(measured), budget: milliseconds(budget), unit: "ms", test: test, filePath: filePath)
    }

    public static func milliseconds(_ duration: Duration) -> Double {
        Double(duration.components.seconds) * 1000 + Double(duration.components.attoseconds) / 1e15
    }

    /// The 1-minute load average as text, or "n/a".
    public static func loadAverage() -> String {
        var load = [0.0, 0.0, 0.0]
        return getloadavg(&load, 3) > 0 ? String(format: "%.2f", load[0]) : "n/a"
    }

    private static func format(_ value: Double) -> String {
        value == value.rounded() ? String(Int(value)) : String(format: "%.1f", value)
    }

    private static func record(metric: String, measured: Double, budget: Double, unit: String, load: String, test: String, filePath: String) {
        let line: [String: Any] = [
            "metric": metric, "measured": measured, "budget": budget, "unit": unit, "load": load, "test": test,
            "time": ISO8601DateFormatter().string(from: Date())
        ]
        guard var data = try? JSONSerialization.data(withJSONObject: line, options: [.sortedKeys]) else { return }
        data.append(0x0A)
        let ledger = repoRoot(from: filePath).appendingPathComponent(".build/perf-warnings.jsonl")
        try? FileManager.default.createDirectory(at: ledger.deletingLastPathComponent(), withIntermediateDirectories: true)
        if !FileManager.default.fileExists(atPath: ledger.path) {
            FileManager.default.createFile(atPath: ledger.path, contents: nil)
        }
        guard let handle = try? FileHandle(forWritingTo: ledger) else { return }
        defer { try? handle.close() }
        _ = try? handle.seekToEnd()
        try? handle.write(contentsOf: data) // a failed ledger write must never fail a test
    }

    /// The nearest folder above the calling test file that holds `.git` (a folder in the main checkout, a file in a worktree).
    static func repoRoot(from filePath: String) -> URL {
        var directory = URL(fileURLWithPath: filePath).deletingLastPathComponent()
        while directory.path != "/" {
            if FileManager.default.fileExists(atPath: directory.appendingPathComponent(".git").path) { return directory }
            directory.deleteLastPathComponent()
        }
        return URL(fileURLWithPath: FileManager.default.currentDirectoryPath)
    }
}
