import Foundation

/// Shared building blocks of the doc-graph scenarios: the guide documents several scenarios append to, positions,
/// text helpers and the shingle maths used to plant (and to check) the near duplicate.
enum DocsCommon {
    /// The six guides that link the newest architecture document (so it has the most inbound links).
    static let guides = ["can-gateway", "flashing", "telemetry-pipeline", "operator-guide", "dashboard", "release-process"]

    static func guidePath(_ name: String) -> String { "docs/\(name).md" }

    /// The guides exist from this position on; every scenario appends to them later.
    static let guideBase = Position.fraction(1, of: 5)

    static let guideIntro: [String: String] = [
        "can-gateway": """
        # CAN gateway

        The gateway bridges the vehicle CAN bus to the telemetry pipeline. This guide covers the frame filters and
        the sampling rate.

        ## Sampling rate

        The gateway samples the bus on a fixed schedule and drops frames that arrive between two samples.
        """,
        "flashing": """
        # Flashing the controller

        This guide explains how to load firmware onto the binnacle controller from a workstation.

        ## Before you start

        Connect the programming cable and power the bench supply before you start a flash.
        """,
        "telemetry-pipeline": """
        # Telemetry pipeline

        Frames travel from the gateway through the decoder into the store that the dashboard reads.

        ## Stages

        Each stage keeps its own queue, so a slow consumer never blocks the bus reader.
        """,
        "operator-guide": """
        # Operator guide

        This guide is for the people who run the bench rig and the test vehicle day to day.

        ## Daily routine

        Start the rig, check the status lights and confirm that the gateway reports a healthy link.
        """,
        "dashboard": """
        # Dashboard

        The dashboard shows live signals from the vehicle and replays recorded sessions.

        ## Panels

        Each panel plots one signal group and can be rearranged by dragging its title bar.
        """,
        "release-process": """
        # Release process

        Releases are cut from the main branch after the bench checks pass.

        ## Steps

        Tag the commit, build the firmware image and publish the notes.
        """,
    ]

    /// Appends text to an existing file at a position.
    static func append(_ repo: RepoPlan, _ path: String, _ text: String, at position: Position) {
        repo.modify(path, at: position) { data in data + Data(text.utf8) }
    }

    /// Adds an `expected_docs` entry.
    static func expectDoc(_ recorder: some ExpectationRecorder, repo: String, path: String,
                          _ details: [String: JSONValue]) {
        let entry = ExpectedEntry(scenario: recorder.scenarioName, repo: repo, path: path, details: details)
        recorder.record { $0.expectedDocs = ($0.expectedDocs ?? []) + [entry] }
    }

    /// The finding rules (APP_DESIGN §10.5, §10.7).
    enum Rule {
        static let brokenLink = "integrity.broken_link@1"
        static let brokenAnchor = "integrity.broken_anchor@1"
        static let caseMismatch = "integrity.case_mismatch@1"
        static let linkToRenamed = "integrity.link_to_renamed@1"
        static let missingReference = "integrity.missing_reference@1"
        static let commandMismatch = "instructions.command_mismatch@1"
        static let toolchainMismatch = "consistency.toolchain_mismatch@1"
        static let exactDuplicate = "duplication.exact@1"
        static let nearDuplicate = "duplication.near@2"
        static let orphanNoInbound = "orphan.no_inbound@1"
        static let orphanUnreachable = "orphan.unreachable@1"
        static let orphanIsland = "orphan.island@1"
        static let planProbablyCompleted = "lifecycle.plan_probably_completed@1"
        static let neverFinalised = "lifecycle.temporary_never_finalised@1"
        static let competing = "authority.competing_descriptions@1"
    }
}

/// Word and shingle maths of §10.5: 5-word shingles over lowercased text with punctuation stripped.
enum Shingles {
    static let size = 5

    static func words(_ text: String) -> [String] {
        let cleaned = text.lowercased().unicodeScalars.map { scalar -> Character in
            CharacterSet.alphanumerics.contains(scalar) ? Character(scalar) : " "
        }
        return String(cleaned).split(separator: " ").map(String.init)
    }

    static func set(_ text: String) -> Set<String> {
        let all = words(text)
        guard all.count >= size else { return [all.joined(separator: " ")] }
        return Set((0 ... all.count - size).map { all[$0 ..< $0 + size].joined(separator: " ") })
    }

    static func jaccard(_ a: Set<String>, _ b: Set<String>) -> Double {
        let union = a.union(b).count
        return union == 0 ? 1 : Double(a.intersection(b).count) / Double(union)
    }

    /// The share of `a` that also occurs in `b`.
    static func containment(of a: Set<String>, in b: Set<String>) -> Double {
        a.isEmpty ? 1 : Double(a.intersection(b).count) / Double(a.count)
    }
}

/// Seeded technical prose: sentences from a fixed vocabulary, so a long text has no repeated 5-word shingle.
enum Prose {
    static let vocabulary = [
        "frame", "signal", "buffer", "decoder", "gateway", "queue", "latency", "sample", "channel", "offset",
        "filter", "packet", "header", "payload", "checksum", "timeout", "retry", "bus", "node", "controller",
        "firmware", "image", "bootloader", "sensor", "gauge", "display", "pipeline", "stage", "consumer", "producer",
        "ring", "window", "batch", "flush", "commit", "journal", "replay", "capture", "session", "trace",
        "driver", "adapter", "mapping", "table", "schema", "field", "scale", "range", "limit", "threshold",
        "alarm", "warning", "status", "health", "link", "bridge", "router", "switch", "clock", "drift",
        "skew", "jitter", "budget", "memory", "stack", "heap", "cache", "index", "record", "archive",
        "export", "import", "config", "profile", "preset", "default", "override", "policy", "rule", "check",
        "report", "metric", "counter", "rate", "peak", "average", "median", "spike", "gap", "burst",
        "stream", "chunk", "segment", "block", "page", "cursor", "handle", "token", "lease", "lock",
    ]

    /// Words of the replacement vocabulary: none of them occurs in `vocabulary`.
    static let fresh = [
        "ratchet", "gimbal", "sprocket", "manifold", "piston", "flywheel", "axle", "bellows", "caliper", "damper",
        "gasket", "turbine", "valve", "rotor", "camshaft", "crankcase", "throttle", "carburetor", "exhaust", "radiator",
    ]

    /// `count` words from the vocabulary.
    static func words(_ rng: inout SeededRNG, count: Int) -> [String] {
        (0 ..< count).map { _ in rng.pick(vocabulary) }
    }

    /// Lays words out as sentences of 12 words, five sentences to a paragraph, one `##` heading per paragraph.
    static func render(title: String, words: [String]) -> String {
        var out = "# \(title)\n"
        var index = 0
        var section = 1
        while index < words.count {
            out += "\n## Part \(section)\n\n"
            var sentences = [String]()
            for _ in 0 ..< 5 where index < words.count {
                let chunk = Array(words[index ..< min(index + 12, words.count)])
                index += chunk.count
                let sentence = chunk.joined(separator: " ")
                sentences.append(sentence.prefix(1).uppercased() + sentence.dropFirst() + ".")
            }
            out += sentences.joined(separator: " ") + "\n"
            section += 1
        }
        return out
    }
}
