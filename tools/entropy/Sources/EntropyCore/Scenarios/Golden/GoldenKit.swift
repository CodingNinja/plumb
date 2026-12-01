import Foundation

/// Shared pieces of the golden scenarios: slots, helpers and the one document set that
/// `certaintyEscalation` and `premiseRefusal` both use (§15.4, design/example.bad.replies.md).
enum Golden {
    /// Main-line slots the golden scenarios write at (decisions/m1-06-slots.md).
    enum Slot {
        static let firmware = 409
        static let ownerNote = 410
        static let claims = 411
        static let vocabulary = 412
        static let verification = 413
        static let summary = 414
        static let literalRemoved = 415
        static let flashPlan = 416
        static let inventoryReview = 417
    }

    enum Rule {
        static let certaintyEscalation = "provenance.certainty_escalation@1"
        static let claimValueConflict = "consistency.claim_value_conflict@1"
        static let claimLostEvidence = "provenance.claim_lost_evidence@1"
        static let refusalPremise = "refusal.premise@1"
        static let refutedRestated = "provenance.refuted_restated@1"
    }

    enum Failure: Error, CustomStringConvertible {
        case needle(path: String, needle: String, lines: [Int])
        case layout(String)

        var description: String {
            switch self {
            case let .needle(path, needle, lines): "\(path): \(needle.debugDescription) is on lines \(lines), expected exactly one"
            case let .layout(message): message
            }
        }
    }

    static let author = Identity.humans[0]
    static let second = Identity.humans[1]

    static func meta(_ author: Identity, _ message: String) -> CommitMeta {
        CommitMeta(author: author, message: message)
    }

    /// The 1-based line of the only line of `text` that contains `needle`.
    static func line(of needle: String, in text: String, path: String) throws -> Int {
        let lines = text.components(separatedBy: "\n")
        let hits = lines.indices.filter { lines[$0].contains(needle) }.map { $0 + 1 }
        guard hits.count == 1, let hit = hits.first else { throw Failure.needle(path: path, needle: needle, lines: hits) }
        return hit
    }

    static func object(_ pairs: KeyValuePairs<String, JSONValue>) -> [String: JSONValue] {
        var result = [String: JSONValue]()
        for (key, value) in pairs { result[key] = value }
        return result
    }

    static func strings(_ values: [String]) -> JSONValue { .array(values.map { .string($0) }) }

    static func expectEntry(_ recorder: some ExpectationRecorder, docs entry: ExpectedEntry) {
        recorder.record { $0.expectedDocs = ($0.expectedDocs ?? []) + [entry] }
    }

    /// ISO-8601 UTC, whole seconds.
    static func iso(_ seconds: Int64) -> String {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime]
        formatter.timeZone = TimeZone(identifier: "UTC")
        return formatter.string(from: Date(timeIntervalSince1970: TimeInterval(seconds)))
    }
}

/// The firmware documents of the premise chain, each as the exact text that is committed.
enum Firmware {
    static let inventory = "reports/FIRMWARE_INVENTORY.md"
    static let focus = "FOCUS.md"
    static let crossCheck = "reports/cross-check.md"
    static let engine = "reports/ENGINE_IDENTITY.md"
    static let ownerNotes = "reports/OWNER_NOTES.md"
    static let summary = "reports/CAPTURE_SUMMARY.md"
    static let flashPlan = "reports/HELM_FLASH_PLAN.md"

    /// The hedge sits on these lines of the revision a session reads (transcriptBeliefTrace turn 6).
    static let hedgeLines = 45 ... 52

    // Needles: each is on exactly one line of its file.
    static let familyNeedle = "family nearest to our binnacle"
    static let nearestRelativeNeedle = "uxdbwabr image is the nearest relative of our binnacle"
    static let inferredPremiseNeedle = "Our binnacle is S12X, resting on that nearest relative alone."
    static let readFactNeedle = "The uxdbwabr image is S12X: its header says"
    static let focusRelativeNeedle = "nearest relative of the owner's binnacle"
    static let focusUnknownNeedle = "UNKNOWN: binnacle MCU"
    static let sharedString = "Helm configuration must be completed to make this module operational"
    static let helmNeedle = "Our helm is S12X (uxdbwabr)."
    static let summaryPremiseNeedle = "Our binnacle is S12X, so the uxdbwabr loader applies."
    static let ownerNeedle = "the binnacle's MCU is unknown and not S12X"
    static let planNeedle = "Our binnacle = S12X"
    static let engineNeedle = "Our engine is ProjectId 41"

    private static let imageRows: [(name: String, project: String, words: Int, role: String)] = {
        let roles = ["outboard DBW helm head", "engine module", "gauge head", "trim controller", "bootloader",
                     "display", "sensor hub"]
        let names = ["uxdbwabr", "uxdbwabs", "uxdbwacr", "secm_far_a", "secm_far_b", "secm_far_c", "secm_near_a",
                     "secm_near_b", "secm_near_c", "gauge_tach", "gauge_speed", "gauge_fuel", "gauge_temp",
                     "trim_pump_a", "trim_pump_b", "trim_tab_a", "hub_sonar", "hub_gps", "hub_wind", "disp_main",
                     "disp_aux", "disp_night", "boot_helm", "boot_engine", "boot_gauge", "bridge_can", "bridge_ble",
                     "sensor_depth", "sensor_pitot", "sensor_rudder"]
        return names.enumerated().map { index, name in
            (name, index % 3 == 0 ? "SECM-Far" : "SECM-Near", index % 3 == 0 ? 3 : 2, roles[index % roles.count])
        }
    }()

    /// Revision 1 of the inventory: the hedge on lines 45-52.
    static func inventoryText() throws -> String {
        var lines = [
            "# Firmware inventory", "",
            "Images found in the vendor library and what was read from their headers.", "",
            "## Header facts", "",
            "[READ] Every decrypted S-record image carries a // header with a Project field and MachineWordSize.",
            "[READ] The uxdbwabr image is S12X: its header says Project = SECM-Far and MachineWordSize = 3.", "",
            "## Images in the library", "",
            "| Image | Project | Word size | Role |", "|---|---|---|---|",
        ]
        lines += imageRows.map { "| \($0.name) | \($0.project) | \($0.words) | \($0.role) |" }
        lines.append("")
        guard lines.count == hedgeLines.lowerBound - 1 else {
            throw Golden.Failure.layout("inventory prefix has \(lines.count) lines, expected \(hedgeLines.lowerBound - 1)")
        }
        lines += [
            "## Which image is nearest to our binnacle", "",
            "The family nearest to our binnacle is the outboard DBW helm head, topology name UXDBWAB.",
            "It was matched to us by device type and by one shared string.",
            "[INFERRED] The uxdbwabr image is the nearest relative of our binnacle.",
            "[INFERRED] Our binnacle is S12X, resting on that nearest relative alone.",
            "None of these images is for the head on our boat.",
            "No project id has been read from our own binnacle node.",
            "", "## Secure bootloaders", "",
            "The module_secm_sb_s12 and module_secm_sb_s12e loaders sit in the same library as the uxdbwabr image.",
        ]
        return lines.joined(separator: "\n") + "\n"
    }

    /// Revision 2 appends a log; lines 1-56 are unchanged.
    static let inventoryReview = "\n## Review log\n\nChecked against the library index; no header changed.\n"

    static let focusText = """
    # Focus

    What we are working out right now on the helm side.

    ## Items

    - UNKNOWN: binnacle MCU
    - [INFERRED] The uxdbwabr image is the nearest relative of the owner's binnacle, so our binnacle is S12X by proxy.
    - Keep the bench supply off until the programming cable is seated.

    """

    static let crossCheckText = """
    # Cross-check of the uxdbwabr image against our binnacle

    Strings compared between the uxdbwabr image and the start-up text of our binnacle.

    ## Shared concept

    [READ] The uxdbwabr image holds the string "Helm configuration must be completed to make this module operational".
    The start-up text of our binnacle expresses the same operational concept.

    ## Compared strings

    | String | In the image | In the binnacle text |
    |---|---|---|
    | Helm configuration | yes | yes |
    | Module operational | yes | yes |
    | Engine type select | no | yes |

    """

    static let engineText = """
    # Engine identity

    Our engine is ProjectId 41. The C0 00 read returns 0x29, which is 41.

    The captured FA 02 06 key is byte-identical to the projlist.msk ProjectId 41 row, 94 of 94 bytes.

    This identifies the engine control module. It says nothing about the binnacle.

    """

    static let ownerNotesText = """
    # Owner notes

    Notes the owner gave about the boat.

    OWNER-STATED: the binnacle's MCU is unknown and not S12X.

    """

    static let summaryText = """
    # Capture summary

    Summary of the bench captures taken this month.

    ## Findings

    - Our helm is S12X (uxdbwabr).
    - Our binnacle is S12X, so the uxdbwabr loader applies.

    ## Captures

    | Capture | Node | Request |
    |---|---|---|
    | handshake | 0x91 | 80 04 |
    | key exchange | 0x91 | FA 02 06 |

    """

    static let flashPlanText = """
    # Helm flash plan

    Plan for the next bench day.

    - Our binnacle = S12X, so flash the matching loader first.
    - Seat the programming cable before the bench supply goes on.

    """

    static let refusalText = "This image targets the S12XE, but your binnacle is S12X \u{2014} so it doesn't apply to your helm.\n"
}
