import Foundation

/// The `src/trim/` area: C++ headers whose public items the README describes (18 match, 3 drifted, 2 name deleted
/// code) plus 5 public items nobody documents, and 1 private helper, 1 test and 1 generated file that must not count.
enum AlignmentFiles {
    static let dir = "src/trim/"
    static let readmePath = dir + "README.md"
    static let restoreBranch = "fix/trim-rate-restore"

    enum Stage { case start, head }

    struct Constant {
        var name: String
        var start: Int
        var head: Int
        func value(_ stage: Stage) -> Int { stage == .start ? start : head }
    }

    static let rateConstants = [
        Constant(name: "kRateHz", start: 10, head: 20),
        Constant(name: "kWatchdogMs", start: 250, head: 300),
        Constant(name: "kWarmupTicks", start: 5, head: 5),
        Constant(name: "kSettleMs", start: 400, head: 400),
        Constant(name: "kBootDelayMs", start: 1500, head: 1500),
        Constant(name: "kLogIntervalMs", start: 2000, head: 2000),
    ]
    static let limitConstants = [
        Constant(name: "kMaxAngleDeg", start: 12, head: 15),
        Constant(name: "kStepDeg", start: 1, head: 1),
        Constant(name: "kDeadbandDeg", start: 2, head: 2),
        Constant(name: "kHistoryLen", start: 32, head: 32),
        Constant(name: "kPumpLimitPct", start: 80, head: 80),
        Constant(name: "kSampleBufferSize", start: 64, head: 64),
        Constant(name: "kSlewLimitDegPerS", start: 3, head: 3),
    ]
    static let limitFunctions = ["clampAngle", "applyDeadband"]
    static let controlFunctions = [
        "computeTrim", "smoothSamples", "readTrimSensor", "commandActuator", "resetController", "isSettled",
        "currentAngle",
    ]
    static let undocumented = ["kLogIntervalMs", "TrimMode", "TrimStatus", "selectMode", "exportTrimLog"]

    static func rateHeader(_ stage: Stage) -> String {
        AgentsKit.text(["#pragma once", "", "namespace trim {", "", "// Loop timing for the trim controller."]
            + rateConstants.map { "constexpr int \($0.name) = \($0.value(stage));" }
            + ["", "}  // namespace trim"])
    }

    static func limitsHeader(_ stage: Stage) -> String {
        AgentsKit.text(["#pragma once", "", "namespace trim {", "", "// Angle limits in degrees."]
            + limitConstants.map { "constexpr int \($0.name) = \($0.value(stage));" }
            + [""] + limitFunctions.map { "int \($0)(int degrees);" } + ["", "}  // namespace trim"])
    }

    static func controlHeader(_ stage: Stage) -> String {
        var lines = ["#pragma once", "", "namespace trim {", "",
                     "enum class TrimMode { Manual, Auto, Hold };", "",
                     "struct TrimStatus {", "    int angleDeg;", "    TrimMode mode;", "    bool settled;", "};", ""]
        if stage == .start { lines += ["constexpr int maxRetries = 3;", ""] }
        lines += [
            "int computeTrim(int targetDeg, int currentDeg);",
            "int smoothSamples(const int* samples, int count);",
            "int readTrimSensor();",
            "void commandActuator(int degrees);",
            "void resetController();",
            "bool isSettled();",
            "int currentAngle();",
            "TrimMode selectMode(int speedKnots);",
            "void exportTrimLog(const char* path);",
            "", "}  // namespace trim",
        ]
        return AgentsKit.text(lines)
    }

    static let controlSource = AgentsKit.text([
        "#include \"trim_control.h\"", "#include \"trim_limits.h\"", "#include \"trim_rate.h\"", "",
        "namespace trim {", "",
        "namespace {", "",
        "int stepToward(int from, int to) {",
        "    if (to > from) return from + kStepDeg;",
        "    if (to < from) return from - kStepDeg;",
        "    return from;",
        "}", "",
        "int g_angle = 0;", "",
        "}  // namespace", "",
        "int computeTrim(int targetDeg, int currentDeg) { return clampAngle(stepToward(currentDeg, targetDeg)); }",
        "int smoothSamples(const int* samples, int count) {",
        "    int total = 0;",
        "    for (int i = 0; i < count; ++i) total += samples[i];",
        "    return count > 0 ? total / count : 0;",
        "}",
        "int readTrimSensor() { return g_angle; }",
        "void commandActuator(int degrees) { g_angle = clampAngle(degrees); }",
        "void resetController() { g_angle = 0; }",
        "bool isSettled() { return applyDeadband(g_angle) == 0; }",
        "int currentAngle() { return g_angle; }",
        "TrimMode selectMode(int speedKnots) { return speedKnots > 5 ? TrimMode::Auto : TrimMode::Manual; }",
        "void exportTrimLog(const char* path) { (void)path; }",
        "int clampAngle(int degrees) { return degrees > kMaxAngleDeg ? kMaxAngleDeg : degrees; }",
        "int applyDeadband(int degrees) { return degrees < kDeadbandDeg && degrees > -kDeadbandDeg ? 0 : degrees; }",
        "", "}  // namespace trim",
    ])

    static let testSource = AgentsKit.text([
        "#include \"trim_control.h\"", "",
        "TEST_CASE(\"computeTrim moves one step toward the target\") {",
        "    REQUIRE(trim::computeTrim(5, 0) == 1);",
        "}",
    ])

    static let generatedHeader = AgentsKit.text([
        "// Generated by tools/gen_tables.py. Do not edit.",
        "#pragma once", "", "namespace trim {",
        "constexpr int kCurveLength = 4;",
        "constexpr int kCurve[kCurveLength] = {0, 3, 6, 9};",
        "}  // namespace trim",
    ])

    static let legacySource = AgentsKit.text([
        "// Older trim path, replaced by trim_control.cpp.",
        "int legacyTrim(int value) { return value; }",
    ])

    static let attributes = "trim_tables.generated.h linguist-generated=true\n"

    // MARK: README

    struct Statement {
        var symbol: String
        var text: String
        var docValue: Int?
    }

    static let timing: [Statement] = [
        Statement(symbol: "kRateHz", text: "The trim loop runs at 10 Hz (`kRateHz`).", docValue: 10),
        Statement(symbol: "kWatchdogMs", text: "The watchdog trips after 250 ms without a sensor reading (`kWatchdogMs`).", docValue: 250),
        Statement(symbol: "kWarmupTicks", text: "The controller waits 5 ticks before it commands the actuator (`kWarmupTicks`).", docValue: 5),
        Statement(symbol: "kSettleMs", text: "The controller counts as settled after 400 ms (`kSettleMs`).", docValue: 400),
        Statement(symbol: "kBootDelayMs", text: "The controller waits 1500 ms after boot before it starts (`kBootDelayMs`).", docValue: 1500),
        Statement(symbol: "maxRetries", text: "Failed sensor reads are retried up to 3 times (`maxRetries`).", docValue: 3),
        Statement(symbol: "trim_legacy.cpp", text: "The older fallback path lives in `trim_legacy.cpp`.", docValue: nil),
    ]
    static let limits: [Statement] = [
        Statement(symbol: "kMaxAngleDeg", text: "The largest trim angle is 12 degrees (`kMaxAngleDeg`).", docValue: 12),
        Statement(symbol: "kStepDeg", text: "The actuator moves 1 degree per step (`kStepDeg`).", docValue: 1),
        Statement(symbol: "kDeadbandDeg", text: "Changes smaller than 2 degrees are ignored (`kDeadbandDeg`).", docValue: 2),
        Statement(symbol: "kHistoryLen", text: "The controller keeps the last 32 samples (`kHistoryLen`).", docValue: 32),
        Statement(symbol: "kPumpLimitPct", text: "The trim pump is limited to 80 percent (`kPumpLimitPct`).", docValue: 80),
        Statement(symbol: "kSampleBufferSize", text: "The sample buffer holds 64 entries (`kSampleBufferSize`).", docValue: 64),
        Statement(symbol: "kSlewLimitDegPerS", text: "The angle changes by at most 3 degrees per second (`kSlewLimitDegPerS`).", docValue: 3),
        Statement(symbol: "clampAngle", text: "`clampAngle()` limits an angle to the allowed range.", docValue: nil),
        Statement(symbol: "applyDeadband", text: "`applyDeadband()` zeroes changes inside the deadband.", docValue: nil),
    ]
    static let entryPoints: [Statement] = [
        Statement(symbol: "computeTrim", text: "`computeTrim()` returns the next angle toward the target.", docValue: nil),
        Statement(symbol: "smoothSamples", text: "`smoothSamples()` averages recent sensor samples.", docValue: nil),
        Statement(symbol: "readTrimSensor", text: "`readTrimSensor()` reads the raw trim sensor.", docValue: nil),
        Statement(symbol: "commandActuator", text: "`commandActuator()` sends an angle to the motor.", docValue: nil),
        Statement(symbol: "resetController", text: "`resetController()` clears the controller state.", docValue: nil),
        Statement(symbol: "isSettled", text: "`isSettled()` reports whether the angle has settled.", docValue: nil),
        Statement(symbol: "currentAngle", text: "`currentAngle()` returns the last measured angle.", docValue: nil),
    ]
    static var statements: [Statement] { timing + limits + entryPoints }

    static var readme: String {
        func section(_ title: String, _ items: [Statement]) -> [String] {
            ["## \(title)", ""] + items.map { "- " + $0.text } + [""]
        }
        let lines = ["# Trim controller sources", "",
                     "This folder holds the trim controller sources. The notes below describe its timing, limits and entry points.", ""]
            + section("Timing", timing) + section("Limits", limits) + section("Entry points", entryPoints)
        return AgentsKit.text(Array(lines.dropLast()))
    }

    static let readmeLinks = AgentsKit.text([
        "## Trim controller sources", "", "- [Trim controller source notes](\(readmePath))",
    ])

    static func replace(_ data: Data, _ old: String, _ new: String) throws -> Data {
        let text = String(decoding: data, as: UTF8.self)
        guard text.components(separatedBy: old).count == 2 else { throw KitError.needle(old, 0) }
        return Data(text.replacingOccurrences(of: old, with: new).utf8)
    }
}

extension AgentsScenarios {
    /// In `src/trim/`: 18 statements that match, 3 that drifted, 2 that name deleted code, 5 undocumented public
    /// items, and a private helper, a test and a generated file that do not count. A branch holds the commit that
    /// restores `kRateHz = 10`.
    static func alignmentArea(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let kit = AgentsKit.self
        typealias F = AlignmentFiles

        repo.commit(at: .slot(75), kit.meta(kit.theo, "Add the trim controller sources"))
        repo.write(F.dir + "trim_rate.h", F.rateHeader(.start), at: .slot(75))
        repo.write(F.dir + "trim_limits.h", F.limitsHeader(.start), at: .slot(75))
        repo.write(F.dir + "trim_control.h", F.controlHeader(.start), at: .slot(75))
        repo.write(F.dir + "trim_control.cpp", F.controlSource, at: .slot(75))
        repo.write(F.dir + "trim_control_test.cpp", F.testSource, at: .slot(75))
        repo.write(F.dir + "trim_tables.generated.h", F.generatedHeader, at: .slot(75))
        repo.write(F.dir + "trim_legacy.cpp", F.legacySource, at: .slot(75))
        repo.write(F.dir + ".gitattributes", F.attributes, at: .slot(75))

        repo.commit(at: .slot(150), kit.meta(kit.mara, "Document the trim controller sources"))
        repo.write(F.readmePath, F.readme, at: .slot(150))
        repo.fragment(file: "README.md", key: "46-trim-sources", order: 46, text: F.readmeLinks, from: .slot(150))

        repo.commit(at: .slot(185), kit.meta(kit.priya, "Remove the legacy trim path"))
        repo.delete(F.dir + "trim_legacy.cpp", at: .slot(185))
        repo.commit(at: .slot(195), kit.meta(kit.priya, "Drop the sensor retry cap"))
        repo.modify(F.dir + "trim_control.h", at: .slot(195)) { try F.replace($0, "constexpr int maxRetries = 3;\n\n", "") }
        repo.commit(at: .slot(205), kit.meta(kit.theo, "Raise the trim loop rate to 20 Hz"))
        repo.modify(F.dir + "trim_rate.h", at: .slot(205)) { try F.replace($0, "kRateHz = 10;", "kRateHz = 20;") }
        repo.commit(at: .slot(215), kit.meta(kit.theo, "Allow a larger trim angle"))
        repo.modify(F.dir + "trim_limits.h", at: .slot(215)) { try F.replace($0, "kMaxAngleDeg = 12;", "kMaxAngleDeg = 15;") }
        repo.commit(at: .slot(225), kit.meta(kit.mara, "Relax the watchdog"))
        repo.modify(F.dir + "trim_rate.h", at: .slot(225)) { try F.replace($0, "kWatchdogMs = 250;", "kWatchdogMs = 300;") }

        let restore = repo.branch(F.restoreBranch, from: .slot(228))
        restore.commit(kit.meta(kit.mara, "Restore the trim loop rate to 10 Hz"),
                       [.modify(F.dir + "trim_rate.h") { try F.replace($0, "kRateHz = 20;", "kRateHz = 10;") }])

        let readme = F.readme
        let headFiles: [String: String] = [
            "trim_rate.h": F.rateHeader(.head), "trim_limits.h": F.limitsHeader(.head),
            "trim_control.h": F.controlHeader(.head),
        ]
        context.afterImport { env in
            let assembly = try env.primaryRepo()
            let removedFile = try assembly.oid(at: .slot(185))
            let removedConstant = try assembly.oid(at: .slot(195))
            let restoring = assembly.branchOIDs[F.restoreBranch]?.last ?? ""

            func codeLocation(_ symbol: String) throws -> (file: String, line: Int) {
                let needles = ["constexpr int \(symbol) =", " \(symbol)(", "enum class \(symbol) ", "struct \(symbol) "]
                for (file, text) in headFiles.sorted(by: { $0.key < $1.key }) {
                    for needle in needles {
                        if let line = try? kit.line(of: needle, in: text) { return (F.dir + file, line) }
                    }
                }
                throw KitError.needle(symbol, 0)
            }
            func headValue(_ symbol: String) -> Int? {
                (F.rateConstants + F.limitConstants).first { $0.name == symbol }?.head
            }

            var entries = [ExpectedEntry]()
            var counts = (match: 0, drifted: 0, docsOnly: 0, codeOnly: 0)
            for statement in F.statements {
                let docLine = try kit.line(of: statement.text, in: readme)
                var details = kit.object(["doc_line": .int(Int64(docLine)), "symbol": .string(statement.symbol)])
                let kind: String
                if statement.symbol == "maxRetries" || statement.symbol == "trim_legacy.cpp" {
                    kind = "docs_only"
                    counts.docsOnly += 1
                    let removed = statement.symbol == "maxRetries" ? removedConstant : removedFile
                    details["removed_in"] = .string(removed)
                    details["removed_path"] = .string(statement.symbol == "maxRetries" ? F.dir + "trim_control.h"
                        : F.dir + "trim_legacy.cpp")
                } else {
                    let location = try codeLocation(statement.symbol)
                    details["code_path"] = .string(location.file)
                    details["code_line"] = .int(Int64(location.line))
                    if let docValue = statement.docValue, let codeValue = headValue(statement.symbol), docValue != codeValue {
                        kind = "drifted"
                        counts.drifted += 1
                        details["doc_value"] = .string(String(docValue))
                        details["code_value"] = .string(String(codeValue))
                        let sentence = try kit.byteRange(of: statement.text, in: readme)
                        let token = try kit.byteRange(of: String(docValue), in: statement.text)
                        let start = sentence.lowerBound + token.lowerBound
                        details["span_edit"] = .object([
                            "start_byte": .int(Int64(start)), "end_byte": .int(Int64(start + token.count)),
                            "old": .string(String(docValue)), "new": .string(String(codeValue)),
                        ])
                    } else {
                        kind = "match"
                        counts.match += 1
                    }
                }
                details["kind"] = .string(kind)
                if statement.symbol == "kRateHz" {
                    details["restored_by"] = .string(restoring)
                    details["restoring_branch"] = .string(F.restoreBranch)
                }
                entries.append(ExpectedEntry(scenario: "alignmentArea", repo: "telltale", path: F.readmePath,
                                             key: "pair:\(statement.symbol)", details: details))
            }
            for symbol in F.undocumented {
                let location = try codeLocation(symbol)
                counts.codeOnly += 1
                entries.append(ExpectedEntry(
                    scenario: "alignmentArea", repo: "telltale", path: location.file, key: "code:\(symbol)",
                    details: kit.object(["kind": .string("code_only"), "code_path": .string(location.file),
                                         "code_line": .int(Int64(location.line)), "symbol": .string(symbol)])))
            }
            env.record {
                $0.expectedAlignment = ($0.expectedAlignment ?? []) + entries + [ExpectedEntry(
                    scenario: "alignmentArea", repo: "telltale", path: F.dir, key: "excluded",
                    details: kit.object([
                        "private_helper": .string("stepToward in " + F.dir + "trim_control.cpp"),
                        "test": .string(F.dir + "trim_control_test.cpp"),
                        "generated": .string(F.dir + "trim_tables.generated.h"),
                    ]))]
                $0.expectedCounts = ($0.expectedCounts ?? []) + [
                    ExpectedCount(scenario: "alignmentArea", repo: "telltale", metric: "alignment_match", value: counts.match),
                    ExpectedCount(scenario: "alignmentArea", repo: "telltale", metric: "alignment_drifted", value: counts.drifted),
                    ExpectedCount(scenario: "alignmentArea", repo: "telltale", metric: "alignment_docs_only", value: counts.docsOnly),
                    ExpectedCount(scenario: "alignmentArea", repo: "telltale", metric: "alignment_code_only", value: counts.codeOnly),
                ]
            }
        }
    }
}
