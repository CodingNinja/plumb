import Foundation

/// The EngineTrim timeline shared by `coChange` and `qualityGate`: 13 commits change Sources/EngineTrim/, TRIM.md
/// changes with 8 of the first 10, and 3 more changes follow without it. The Docs-Not-Needed range and the warned
/// range are commits of the same timeline, so the module's history has exactly the planted counts.
enum TrimTimeline {
    static let dir = "Sources/EngineTrim/"
    static let docPath = "TRIM.md"
    static let controlPath = "TRIM_CONTROL.md"
    static let governor = "TrimGovernor"
    /// The 5 modules TRIM_CONTROL.md names (of the 9 the warned range touches).
    static let referenced = ["TrimGovernor", "TrimLimits", "TrimFilter", "TrimActuator", "TrimCalibration"]
    static let notNeededReason = "internal rename, no documented behaviour changes"
    static let rangeBeforeWarned = 339
    static let rangeBeforeAcknowledged = 159

    struct Step {
        var slot: Int
        var owner: String
        var author: Identity
        var message: String
        var touches: [String]
        var bullet: String?
        var trailers: [Trailer] = []
    }

    static let steps: [Step] = [
        Step(slot: 40, owner: "coChange", author: AgentsKit.mara, message: "Add the trim limits",
             touches: ["TrimLimits"], bullet: "The limits module clamps the commanded angle to the configured range."),
        Step(slot: 70, owner: "coChange", author: AgentsKit.theo, message: "Add trim profiles", touches: ["TrimProfile"],
             bullet: nil),
        Step(slot: 100, owner: "coChange", author: AgentsKit.priya, message: "Add the trim filter and sensor bus",
             touches: ["TrimFilter", "TrimSensorBus"],
             bullet: "Sensor readings pass through a filter before the controller sees them."),
        Step(slot: 130, owner: "coChange", author: AgentsKit.mara, message: "Add the trim actuator",
             touches: ["TrimActuator"], bullet: "The actuator module drives the trim motor in small steps."),
        Step(slot: 160, owner: "qualityGate", author: AgentsKit.theo, message: "Rename internal trim helpers",
             touches: ["TrimLimits", "TrimProfile", "TrimFilter", "TrimSensorBus", "TrimActuator"], bullet: nil,
             trailers: [Trailer("Docs-Not-Needed", notNeededReason)]),
        Step(slot: 190, owner: "coChange", author: AgentsKit.priya, message: "Add trim calibration",
             touches: ["TrimCalibration"], bullet: "Calibration stores the zero position of the trim sensor."),
        Step(slot: 220, owner: "coChange", author: AgentsKit.mara, message: "Refresh calibration after sensor swaps",
             touches: ["TrimCalibration"], bullet: "Calibration refreshes the stored zero after a sensor swap."),
        Step(slot: 250, owner: "coChange", author: AgentsKit.theo, message: "Add trim diagnostics",
             touches: ["TrimDiagnostics"], bullet: "Diagnostics report sensor and actuator faults to the helm."),
        Step(slot: 280, owner: "coChange", author: AgentsKit.priya,
             message: "Coordinate the trim modules in the governor", touches: [governor],
             bullet: "The governor coordinates the modules once per control tick."),
        Step(slot: 340, owner: "qualityGate", author: AgentsKit.mara, message: "Rework the trim governor loop",
             touches: [governor, "TrimLimits", "TrimProfile"], bullet: nil),
        Step(slot: 341, owner: "qualityGate", author: AgentsKit.theo, message: "Rework the trim filter chain",
             touches: ["TrimFilter", "TrimSensorBus", "TrimActuator"], bullet: nil),
        Step(slot: 342, owner: "qualityGate", author: AgentsKit.priya,
             message: "Add the trim planner and refresh calibration",
             touches: ["TrimCalibration", "TrimDiagnostics", "TrimPlanner"], bullet: nil),
    ]

    /// The files the warned range (slots 340...342) touches.
    static var warnedFiles: [String] {
        let files = Set(steps.filter { (340 ... 342).contains($0.slot) }.flatMap(\.touches))
        return files.sorted().map { dir + $0 + ".swift" }
    }

    static var acknowledgedFiles: [String] {
        (steps.first { $0.slot == 160 }?.touches ?? []).sorted().map { dir + $0 + ".swift" }
    }

    static let summaries: [String: String] = [
        "TrimLimits": "Angle limits for the trim controller.",
        "TrimProfile": "Named trim profiles.",
        "TrimFilter": "Smooths raw trim sensor readings.",
        "TrimSensorBus": "Reads the trim sensor from the boat bus.",
        "TrimActuator": "Drives the trim motor.",
        "TrimCalibration": "Stores the sensor zero position.",
        "TrimDiagnostics": "Reports trim faults.",
        "TrimPlanner": "Plans trim moves ahead of the control tick.",
    ]

    /// Revision `revision` of a generated module: revision r carries r extra `adjust` members.
    static func source(_ name: String, revision: Int) -> String {
        var lines = [
            "import Foundation", "",
            "/// \(summaries[name] ?? name)",
            "public struct \(name) {",
            "    public var limit: Int", "",
            "    public init(limit: Int = 10) {",
            "        self.limit = limit",
            "    }", "",
            "    public func clamp(_ value: Int) -> Int {",
            "        min(max(value, -limit), limit)",
            "    }",
        ]
        for index in 0 ..< revision { lines += ["", member(index + 1)] }
        lines.append("}")
        return AgentsKit.text(lines)
    }

    static func member(_ index: Int) -> String {
        "    public func adjust\(index)(_ value: Int) -> Int {\n        clamp(value) + \(index)\n    }"
    }

    /// Appends `adjust<index>` before the closing brace of an existing module (used for the skeleton's governor).
    static func appendMember(_ data: Data, index: Int) throws -> Data {
        var text = String(decoding: data, as: UTF8.self)
        guard text.hasSuffix("}\n") else { throw KitError.needle("closing brace of \(governor)", 0) }
        text.removeLast(2)
        return Data((text + "\n" + member(index) + "\n}\n").utf8)
    }

    static func docBase(bullets: [String]) -> String {
        AgentsKit.text([
            "# Trim controller", "",
            "The trim controller in `Sources/EngineTrim/` keeps the outboard trim angle inside safe limits.", "",
            "## Behaviour notes", "",
        ] + bullets.map { "- " + $0 })
    }

    static let controlDoc = AgentsKit.text([
        "# Trim control reference", "",
        "This page lists the modules that make up the trim control loop. See [TRIM.md](TRIM.md) for the overview.", "",
        "- `Sources/EngineTrim/TrimGovernor.swift` coordinates the loop.",
        "- `Sources/EngineTrim/TrimLimits.swift` holds the angle limits.",
        "- `Sources/EngineTrim/TrimFilter.swift` smooths the sensor input.",
        "- `Sources/EngineTrim/TrimActuator.swift` drives the motor.",
        "- `Sources/EngineTrim/TrimCalibration.swift` stores the zero position.",
    ])

    static let readmeOverview = AgentsKit.text(["## Trim controller", "", "- [Trim controller overview](TRIM.md)"])
    static let readmeWithControl = AgentsKit.text([
        "## Trim controller", "",
        "- [Trim controller overview](TRIM.md)",
        "- [Trim control reference](TRIM_CONTROL.md)",
    ])

    /// Plans the steps of one owner. Revisions come from the whole timeline so both scenarios agree.
    static func plan(owner: String, repo: RepoPlan) {
        var revisions = [String: Int]()
        for step in steps {
            let writes = step.touches.map { name -> (name: String, revision: Int) in
                let revision = (revisions[name] ?? (name == governor ? 0 : -1)) + 1
                revisions[name] = revision
                return (name, revision)
            }
            guard step.owner == owner else { continue }
            let position = Position.slot(step.slot)
            repo.commit(at: position, CommitMeta(author: step.author, message: step.message, trailers: step.trailers))
            for write in writes {
                let path = dir + write.name + ".swift"
                if write.name == governor {
                    let index = write.revision
                    repo.modify(path, at: position) { try appendMember($0, index: index) }
                } else {
                    repo.write(path, source(write.name, revision: write.revision), at: position)
                }
            }
            if step.bullet != nil {
                let bullets = steps.filter { $0.slot <= step.slot }.compactMap(\.bullet)
                repo.write(docPath, docBase(bullets: bullets), at: position)
            }
        }
    }

    // MARK: Decay statistics (§10.11)

    struct Decay: Equatable {
        var changes: Int
        var followed: Int
        var since: Int

        var sentence: String {
            "Updated after \(followed) of \(changes - since) changes to \(TrimTimeline.dir); \(since) changes since."
        }
    }

    /// `n` source-changing commits on the first-parent line, `k` followed by a doc change in the same commit, the next
    /// 5 first-parent commits or within 7 days, `since` = source-changing commits after the doc's last change.
    static func decay(commits: [(time: Int64, files: [String])], scope: String = dir, doc: String = docPath) -> Decay {
        let isSource: ([String]) -> Bool = { $0.contains { $0.hasPrefix(scope) && $0.hasSuffix(".swift") } }
        let docChanges = commits.indices.filter { commits[$0].files.contains(doc) }
        var changes = 0, followed = 0
        for index in commits.indices where isSource(commits[index].files) {
            changes += 1
            if docChanges.contains(where: { later in
                later >= index && (later <= index + 5 || commits[later].time - commits[index].time <= 7 * 86400)
            }) { followed += 1 }
        }
        let lastDoc = docChanges.last ?? -1
        let since = commits.indices.filter { $0 > lastDoc && isSource(commits[$0].files) }.count
        return Decay(changes: changes, followed: followed, since: since)
    }

    /// Parses `git log --first-parent --reverse --name-only --no-renames --format=@%ct`.
    static func parseLog(_ output: String) -> [(time: Int64, files: [String])] {
        var commits = [(time: Int64, files: [String])]()
        for line in output.split(separator: "\n", omittingEmptySubsequences: true) {
            if line.hasPrefix("@") {
                commits.append((Int64(line.dropFirst()) ?? 0, []))
            } else if !commits.isEmpty {
                commits[commits.count - 1].files.append(String(line))
            }
        }
        return commits
    }
}

extension AgentsScenarios {
    /// TRIM.md updated after 8 of 10 changes to Sources/EngineTrim/, then 3 changes without it.
    static func coChange(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let kit = AgentsKit.self
        repo.commit(at: .slot(2), kit.meta(kit.mara, "Add TRIM.md"))
        repo.write(TrimTimeline.docPath, TrimTimeline.docBase(bullets: []), at: .slot(2))
        repo.fragment(file: "README.md", key: "45-trim", order: 45,
                      versions: [(.slot(2), TrimTimeline.readmeOverview), (.slot(262), TrimTimeline.readmeWithControl)])
        TrimTimeline.plan(owner: "coChange", repo: repo)

        context.afterImport { env in
            let assembly = try env.primaryRepo()
            let log = try env.git.run(["log", "--first-parent", "--reverse", "--name-only", "--no-renames",
                                       "--format=@%ct", "main"], in: assembly.url).stdoutText
            let decay = TrimTimeline.decay(commits: TrimTimeline.parseLog(log))
            env.record {
                $0.expectedDocs = ($0.expectedDocs ?? []) + [ExpectedEntry(
                    scenario: "coChange", repo: "telltale", path: TrimTimeline.docPath,
                    key: "decay:\(TrimTimeline.docPath)",
                    details: kit.object([
                        "scope": .string(TrimTimeline.dir), "total_changes": .int(Int64(decay.changes)),
                        "changes_to_last_update": .int(Int64(decay.changes - decay.since)),
                        "followed": .int(Int64(decay.followed)), "since": .int(Int64(decay.since)),
                        "sentence": .string(decay.sentence),
                        "planted": .string("8 of 10, 3 since"),
                    ]))]
            }
        }
    }

    /// A range of 9 EngineTrim files without TRIM_CONTROL.md (warn), and a range with a Docs-Not-Needed trailer (pass).
    static func qualityGate(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let kit = AgentsKit.self
        repo.commit(at: .slot(262), kit.meta(kit.mara, "Add the trim control reference"))
        repo.write(TrimTimeline.controlPath, TrimTimeline.controlDoc, at: .slot(262))
        TrimTimeline.plan(owner: "qualityGate", repo: repo)

        context.afterImport { env in
            let assembly = try env.primaryRepo()
            let warnFrom = try assembly.oid(at: .slot(TrimTimeline.rangeBeforeWarned))
            let warnTo = try assembly.oid(at: .slot(342))
            let passFrom = try assembly.oid(at: .slot(TrimTimeline.rangeBeforeAcknowledged))
            let passTo = try assembly.oid(at: .slot(160))
            try env.expect(
                rule: "agent.source_without_docs@1", path: TrimTimeline.controlPath, line: .document,
                severity: .medium, basis: .inferred,
                details: kit.object([
                    "gate": .string("warn"), "range": .string("\(warnFrom)..\(warnTo)"),
                    "from": .string(warnFrom), "to": .string(warnTo),
                    "source_files": kit.strings(TrimTimeline.warnedFiles),
                    "impacted_docs": kit.strings([TrimTimeline.controlPath]),
                    "referenced_source_files": kit.strings(TrimTimeline.referenced.map { TrimTimeline.dir + $0 + ".swift" }),
                    "acknowledged": .bool(false),
                ]))
            env.record {
                $0.negative.append(NegativeExpectation(
                    scenario: "qualityGate", rule: "agent.source_without_docs@1",
                    note: "gate pass (acknowledged): range \(passFrom)..\(passTo) touches "
                        + "\(TrimTimeline.acknowledgedFiles.count) EngineTrim files and carries "
                        + "Docs-Not-Needed: \(TrimTimeline.notNeededReason)",
                    repo: "telltale", path: TrimTimeline.controlPath))
                $0.expectedCounts = ($0.expectedCounts ?? []) + [
                    ExpectedCount(scenario: "qualityGate", repo: "telltale", metric: "gate_warn_source_files",
                                  value: TrimTimeline.warnedFiles.count),
                    ExpectedCount(scenario: "qualityGate", repo: "telltale", metric: "gate_warn_referenced_files",
                                  value: TrimTimeline.referenced.count),
                    ExpectedCount(scenario: "qualityGate", repo: "telltale", metric: "gate_pass_source_files",
                                  value: TrimTimeline.acknowledgedFiles.count),
                ]
            }
        }
    }
}
