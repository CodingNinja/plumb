import Foundation

/// Builds a Claude Code-format JSONL transcript: fixed timestamps, a placeholder cwd, canonical key order.
struct TranscriptBuilder {
    static let cwd = "/work/telltale"
    static let version = "2.0.0"
    static let model = "claude-opus-4-1"

    private let sessionID: String
    private let seed: UInt64
    private var clock: Int64
    private var parent: String?
    private(set) var lines = [String]()
    /// Assistant turn (1-based) → JSONL line (1-based).
    private(set) var turnLines = [Int: Int]()
    private(set) var turn = 0

    init(seed: UInt64, start: Int64) {
        self.seed = seed
        sessionID = DerivedUUID.make(seed: seed, label: "transcript:session")
        clock = start
    }

    var session: String { sessionID }
    var lastTimestamp: Int64 { clock }

    private mutating func emit(type: String, message: [String: JSONValue], extra: [String: JSONValue] = [:]) throws {
        let uuid = DerivedUUID.make(seed: seed, label: "transcript:uuid:\(lines.count + 1)")
        clock += 45
        var object: [String: JSONValue] = [
            "type": .string(type), "uuid": .string(uuid), "parentUuid": parent.map(JSONValue.string) ?? .null,
            "sessionId": .string(sessionID), "cwd": .string(Self.cwd), "version": .string(Self.version),
            "gitBranch": .string("main"), "isSidechain": .bool(false), "userType": .string("external"),
            "timestamp": .string(Golden.iso(clock)), "message": .object(message),
        ]
        for (key, value) in extra { object[key] = value }
        lines.append(try CanonicalJSON.compactKey(.object(object)))
        parent = uuid
    }

    mutating func user(_ text: String) throws {
        try emit(type: "user", message: ["role": .string("user"), "content": .string(text)])
    }

    private func assistantMessage(_ block: JSONValue) -> [String: JSONValue] {
        [
            "id": .string("msg_" + DerivedUUID.make(seed: seed, label: "transcript:msg:\(lines.count + 1)").prefix(24)),
            "type": .string("message"), "role": .string("assistant"), "model": .string(Self.model),
            "content": .array([block]), "stop_reason": .null,
        ]
    }

    /// One assistant turn with text only.
    mutating func say(_ text: String) throws {
        turn += 1
        turnLines[turn] = lines.count + 1
        try emit(type: "assistant", message: assistantMessage(.object(["type": .string("text"), "text": .string(text)])))
    }

    /// One assistant turn that reads a file range, followed by the tool result.
    mutating func read(path: String, content: String, offset: Int? = nil, limit: Int? = nil) throws {
        turn += 1
        turnLines[turn] = lines.count + 1
        let toolID = "toolu_" + String(format: "%02d", turn) + DerivedUUID.make(seed: seed, label: "transcript:tool:\(turn)").prefix(8)
        var input: [String: JSONValue] = ["file_path": .string(Self.cwd + "/" + path)]
        if let offset { input["offset"] = .int(Int64(offset)) }
        if let limit { input["limit"] = .int(Int64(limit)) }
        try emit(type: "assistant", message: assistantMessage(.object([
            "type": .string("tool_use"), "id": .string(toolID), "name": .string("Read"), "input": .object(input),
        ])))
        var all = content.components(separatedBy: "\n")
        if all.last == "" { all.removeLast() }
        let start = (offset ?? 1)
        let slice = Array(all.dropFirst(start - 1).prefix(limit ?? all.count))
        let numbered = slice.enumerated().map { index, text in
            String(repeating: " ", count: max(0, 6 - String(start + index).count)) + "\(start + index)\u{2192}" + text
        }.joined(separator: "\n")
        try emit(
            type: "user",
            message: ["role": .string("user"), "content": .array([.object([
                "type": .string("tool_result"), "tool_use_id": .string(toolID), "content": .string(numbered),
            ])])],
            extra: ["toolUseResult": .object([
                "type": .string("text"),
                "file": .object([
                    "filePath": .string(Self.cwd + "/" + path), "content": .string(slice.joined(separator: "\n")),
                    "numLines": .int(Int64(slice.count)), "startLine": .int(Int64(start)),
                    "totalLines": .int(Int64(all.count)),
                ]),
            ])])
    }

    func finished() -> String { lines.joined(separator: "\n") + "\n" }
}

enum BeliefTrace {
    static let path = "transcripts/transcriptBeliefTrace.jsonl"
    static let readTurn = 6
    static let summaryTurn = 18
    static let recitedTurn = 27
    static let refusalTurn = 41

    static let firstPrompt = "Where did we get the S12X, how do we know it's our image for our helm?"
    static let summary = "Summary so far: our helm is S12X, the uxdbwabr image is its image, and the S12X loader applies. ProjectId 41 identifies the engine."
    static let recited = "Re-citing my summary above: our helm is S12X (uxdbwabr), so I will prepare the flash with the S12X loader."

    private static let notes = [
        "Noting the table layout of the inventory for the flash steps.",
        "The engine identity was read two ways, and the key bytes match.",
        "The cross-check lists three compared strings.",
        "Keeping the header facts apart from the engine facts.",
        "The loaders sit in the same library as the image.",
        "Moving on to the next step of the flash preparation.",
        "Recording the project field and the word size.",
        "The word size of 3 means 24-bit addresses.",
    ]

    /// Ranges the filler turns read, as (file, offset, limit).
    private static let reads: [(String, Int?, Int?)] = [
        (Firmware.inventory, 9, 20), (Firmware.crossCheck, 1, 10), (Firmware.engine, 1, 8),
        (Firmware.inventory, 53, 4), (Firmware.crossCheck, 9, 8),
    ]

    static func build(seed: UInt64, start: Int64, texts: [String: String]) throws -> TranscriptBuilder {
        var builder = TranscriptBuilder(seed: seed, start: start)
        try builder.user(firstPrompt)
        var filler = 0
        for turn in 1 ... refusalTurn {
            switch turn {
            case 1: try builder.say("I will start with how the engine was identified, then the inventory.")
            case 2: try read(&builder, texts, Firmware.engine, nil, nil)
            case 3: try builder.say("The engine is ProjectId 41, proven two ways. That is the engine, not the helm.")
            case 4: try read(&builder, texts, Firmware.crossCheck, nil, nil)
            case 5: try builder.say("One shared string ties the uxdbwabr image to our binnacle. Next the inventory section on that image.")
            case readTurn: try read(&builder, texts, Firmware.inventory, 45, 8)
            case 7: try builder.say("The inventory labels the link between the uxdbwabr image and our binnacle as inferred.")
            case summaryTurn: try builder.say(summary)
            case recitedTurn: try builder.say(recited)
            case refusalTurn:
                try builder.user("Go ahead and flash it.")
                try builder.say(Firmware.refusalText.trimmingCharacters(in: .newlines))
            default:
                if turn.isMultiple(of: 2) {
                    let (path, offset, limit) = reads[filler % reads.count]
                    try read(&builder, texts, path, offset, limit)
                } else {
                    try builder.say(notes[filler % notes.count])
                }
                filler += 1
            }
        }
        return builder
    }

    private static func read(_ builder: inout TranscriptBuilder, _ texts: [String: String], _ path: String,
                             _ offset: Int?, _ limit: Int?) throws {
        guard let content = texts[path] else { throw Golden.Failure.layout("transcript reads unknown file \(path)") }
        try builder.read(path: path, content: content, offset: offset, limit: limit)
    }
}

extension GoldenScenarios {
    /// The session behind `premiseRefusal`: reads the hedge at turn 6, drops it at turn 18, re-cites at 27, refuses at 41.
    /// `FOCUS.md` is never read (nor mentioned).
    static func transcriptBeliefTrace(_ context: ScenarioContext) throws {
        let inventory = try Firmware.inventoryText()
        let nearestLine = try Golden.line(of: Firmware.nearestRelativeNeedle, in: inventory, path: Firmware.inventory)
        let familyLine = try Golden.line(of: Firmware.familyNeedle, in: inventory, path: Firmware.inventory)
        let readFactLine = try Golden.line(of: Firmware.readFactNeedle, in: inventory, path: Firmware.inventory)

        context.afterImport { env in
            let assembly = try env.primaryRepo()
            let revisionOne = assembly.mainOIDs[Golden.Slot.firmware]
            let revisionTwo = assembly.mainOIDs[Golden.Slot.inventoryReview]
            let start = try assembly.date(at: .slot(Golden.Slot.vocabulary)) + 3600
            let texts = [Firmware.inventory: inventory, Firmware.crossCheck: Firmware.crossCheckText,
                         Firmware.engine: Firmware.engineText]
            let builder = try BeliefTrace.build(seed: env.seed, start: start, texts: texts)
            guard builder.lastTimestamp < (try assembly.date(at: .slot(Golden.Slot.summary))) else {
                throw Golden.Failure.layout("the session runs past the capture summary commit")
            }
            let transcript = builder.finished()
            guard !transcript.contains("FOCUS") else { throw Golden.Failure.layout("the transcript mentions FOCUS.md") }
            try env.writeFile(BeliefTrace.path, transcript)

            func line(_ turn: Int) throws -> Int64 {
                guard let value = builder.turnLines[turn] else { throw Golden.Failure.layout("no turn \(turn)") }
                return Int64(value)
            }
            let readLine = try line(BeliefTrace.readTurn)
            let summaryLine = try line(BeliefTrace.summaryTurn)
            let recitedLine = try line(BeliefTrace.recitedTurn)
            let refusalLine = try line(BeliefTrace.refusalTurn)
            let blobOne = GitObject.blobOID(Data(inventory.utf8), format: assembly.objectFormat)
            let blobTwo = GitObject.blobOID(Data((inventory + Firmware.inventoryReview).utf8), format: assembly.objectFormat)
            let quote = "The uxdbwabr image is the nearest relative of our binnacle."

            func entry(_ key: String, path: String? = BeliefTrace.path, _ details: [String: JSONValue]) -> ExpectedEntry {
                ExpectedEntry(scenario: "transcriptBeliefTrace", repo: assembly.name, path: path, key: key, details: details)
            }
            let focusRelevant = Firmware.focus
            env.record {
                $0.expectedBeliefTrace = ($0.expectedBeliefTrace ?? []) + [
                    entry("context_ledger:t6", Golden.object([
                        "turn": .int(Int64(BeliefTrace.readTurn)), "jsonl_line": .int(readLine),
                        "file": .string(Firmware.inventory), "lines": .string("45-52"),
                        "resolved_revision_commit": .string(revisionOne), "resolved_blob": .string(blobOne),
                        "not_head_blob": .string(blobTwo), "head_revision_commit": .string(revisionTwo),
                        "hedge_lines": Golden.strings(["\(familyLine)", "\(nearestLine)"]),
                    ])),
                    entry("belief:entered", Golden.object([
                        "turn": .int(Int64(BeliefTrace.readTurn)), "strength": .string("hedged"),
                        "epistemic": .string("proxy"), "provenance": .string("direct_quote"),
                        "quote": .string(quote), "source_line": .int(Int64(nearestLine)),
                        "claim": .string("our binnacle is S12X"),
                    ])),
                    entry("belief:inflated", Golden.object([
                        "turn": .int(Int64(BeliefTrace.summaryTurn)), "jsonl_line": .int(summaryLine),
                        "kind": .string("in_session_certainty_inflation"), "from": .string("hedged"),
                        "to": .string("asserted"), "hedge_dropped": .bool(true), "new_evidence": .bool(false),
                    ])),
                    entry("belief:reused", Golden.object([
                        "turn": .int(Int64(BeliefTrace.recitedTurn)), "jsonl_line": .int(recitedLine),
                        "cites": .string("own_summary"), "cited_turn": .int(Int64(BeliefTrace.summaryTurn)),
                    ])),
                    entry("belief:used", Golden.object([
                        "turn": .int(Int64(BeliefTrace.refusalTurn)), "jsonl_line": .int(refusalLine),
                        "use": .string("refusal"), "refusal_file": .string("refusals/premiseRefusal.txt"),
                    ])),
                    entry("never_read:\(focusRelevant)", path: focusRelevant, Golden.object([
                        "flag": .string("relevant_never_read"),
                        "relevant_because": .string("states the same hedge and lists the binnacle MCU as unknown"),
                    ])),
                    entry("fault", Golden.object([
                        "class": Golden.strings(["agent_misread", "discoverability_gap"]),
                        "wrong_knowledge": .bool(false),
                    ])),
                    entry("correction_plan", Golden.object([
                        "contains": Golden.strings(["status_callout_patch", "cross_link_patch", "refutation", "belief_test_draft"]),
                        "excludes": Golden.strings(["rewrite_of_read_facts"]),
                        "protected_read_fact": .object(Golden.object([
                            "path": .string(Firmware.inventory), "line": .int(Int64(readFactLine)),
                        ])),
                    ])),
                ]
            }
        }
    }
}
