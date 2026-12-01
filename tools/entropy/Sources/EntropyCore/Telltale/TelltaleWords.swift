import Foundation

/// The seeded word lists that name generated sources and docs. None of these words may collide with a name a
/// scenario plants (packet, gateway, flash, auth, legacy, binnacle, helm, firmware, engine).
enum TelltaleWords {
    static let adjectives = [
        "steady", "smooth", "coarse", "narrow", "broad", "quiet", "bright", "slow", "rapid", "fixed", "coastal",
        "tidal", "inner", "outer", "primary", "spare", "stable", "granular", "compact", "layered", "central",
        "portside", "starboard", "forward", "aft", "dry", "wet", "salt", "calm", "brisk", "plain", "ordered",
    ]

    static let nouns = [
        "rudder", "throttle", "bilge", "tachometer", "depth", "heading", "voltage", "alternator", "display", "dial",
        "plotter", "harness", "sensor", "manifold", "ballast", "compass", "keel", "propeller", "gauge", "relay",
        "beacon", "buoy", "current", "wind", "swell", "battery", "pump", "valve", "antenna", "logbook",
        "fuse", "switch", "shunt", "tank", "trimtab", "windlass", "winch", "halyard", "mast", "hull",
    ]

    static let verbs = [
        "read", "scale", "filter", "blend", "clamp", "average", "smooth", "sample", "resolve", "settle",
        "gather", "derive", "refresh", "balance", "tally", "select", "convert", "measure", "weigh", "pace",
    ]

    static let topics = [
        "calibration", "logging", "alerts", "layout", "wiring", "power", "storage", "release", "onboarding",
        "bench", "review", "testing", "naming", "units", "display", "sensors", "sailing", "maintenance",
    ]

    /// Areas under docs/ for filler pages.
    static let areas = ["guides", "notes", "reference", "meetings", "runbooks", "design-notes"]

    /// Swift module targets and their share of the generated sources.
    static let targets: [(name: String, weight: Int, isC: Bool)] = [
        ("CanDecoder", 25, true), ("EngineTrim", 30, false), ("BLE", 25, false), ("HelmUI", 25, false),
        ("Config", 15, false),
    ]

    static func pascal(_ words: [String]) -> String {
        words.map { $0.prefix(1).uppercased() + $0.dropFirst() }.joined()
    }

    static func title(_ slug: String) -> String {
        let words = slug.split(separator: "-").map(String.init)
        guard let first = words.first else { return slug }
        return ([first.prefix(1).uppercased() + first.dropFirst()] + words.dropFirst()).joined(separator: " ")
    }
}
