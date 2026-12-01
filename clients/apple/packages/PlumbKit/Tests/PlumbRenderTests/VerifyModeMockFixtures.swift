import PlumbDesign
@testable import PlumbRender
import SwiftUI

// Design mockups for Verify mode and Quick verify (b2-21, design/verify-mode.md). Static views over fixture data:
// nothing here is wired to a session or the daemon, and the strings are not in a catalogue yet (the build tasks VM-3
// and VM-4 move them into ReaderSheets.xcstrings). Debug builds only.

/// The six answers of Verify mode (design 6.1).
enum VerifyMockVerdict: CaseIterable, Sendable {
    case correct, wrong, outdated, notAClaim, skip, unsure

    var title: String {
        switch self {
        case .correct: "Correct"
        case .wrong: "Wrong…"
        case .outdated: "Outdated"
        case .notAClaim: "Not a Claim"
        case .skip: "Skip"
        case .unsure: "Unsure…"
        }
    }

    /// The word in a tally or a list value.
    var word: String {
        switch self {
        case .correct: "Correct"
        case .wrong: "Wrong"
        case .outdated: "Outdated"
        case .notAClaim: "Not a claim"
        case .skip: "Skipped"
        case .unsure: "Unsure"
        }
    }

    var key: String {
        switch self {
        case .correct: "V"
        case .wrong: "X"
        case .outdated: "O"
        case .notAClaim: "N"
        case .skip: "S"
        case .unsure: "U"
        }
    }

    var symbol: String {
        switch self {
        case .correct: "checkmark.circle.fill"
        case .wrong: "xmark.circle.fill"
        case .outdated: "clock.arrow.circlepath"
        case .notAClaim: "minus.circle"
        case .skip: "arrow.uturn.forward"
        case .unsure: "questionmark.circle"
        }
    }

    var tint: Color {
        switch self {
        case .correct: Color.ds.signalOk
        case .wrong: Color.ds.signalAct
        case .outdated: Color.ds.signalWatch
        case .notAClaim, .unsure: Color.ds.labelSecondary
        case .skip: Color.ds.labelTertiary
        }
    }

    /// The tooltip: what pressing it records.
    var help: String {
        switch self {
        case .correct: "Records that this claim is true at this commit."
        case .wrong: "Records that this is wrong, with what's actually true. AI agents are told not to repeat it."
        case .outdated: "It was true, but the text needs an edit. Nothing is verified for it."
        case .notAClaim: "This sentence isn't a statement of fact. Plumb stops checking it."
        case .skip: "Come back to it later. Moves it to the end of the list."
        case .unsure: "You're not sure. Add a note; nothing is recorded."
        }
    }
}

struct VerifyMockClaim: Identifiable, Sendable {
    let id: Int
    let text: String
    let place: String
    let state: DSClaimState
    var verdict: VerifyMockVerdict?
    var bulk = false
}

struct VerifyMockGroup: Identifiable, Sendable {
    let id: String
    let title: String
    let count: Int
    let claims: [VerifyMockClaim]
    var acceptsAll = false
    var more = 0
}

/// A run of document text: plain, inline code, or a claim's sentence.
struct VerifyMockRun: Sendable {
    let text: String
    var code = false
    var claim: Int?
}

/// What the gutter shows beside a paragraph.
enum VerifyMockGutter: Sendable {
    case none
    case current
    case claim(DSClaimState)
    case verdict(VerifyMockVerdict)
}

enum VerifyMockBlock: Identifiable, Sendable {
    case heading(String, Int)
    case paragraph([VerifyMockRun], VerifyMockGutter, Int)

    var id: String {
        switch self {
        case let .heading(text, _): "h-\(text)"
        case let .paragraph(_, _, index): "p-\(index)"
        }
    }
}

/// One code line of a peek, with blame.
struct VerifyMockCodeLine: Identifiable, Sendable {
    enum Change: Sendable { case none, removed, added }
    let id: Int
    let number: Int?
    let code: String
    var change: Change = .none
    var commit = "a83f21d"
    var author = "Ana Ruiz"
    var age = "3 wk"
}

/// The verdict tallies of the list footer and the toolbar count.
struct VerifyMockProgress: Sendable {
    var checked = 38
    var total = 151
    var correct = 31
    var wrong = 2
    var outdated = 3
    var notAClaim = 2
    var unsure = 1

    var toCheck: Int { total - checked }
}

enum VerifyMockFixture {
    static let documentTitle = "Trim Control"
    static let path = "docs/engine/TRIM_CONTROL.md"

    static let current = 1
    static let calibration = 6

    static let groups: [VerifyMockGroup] = [
        VerifyMockGroup(id: "changed", title: "Changed since last verified", count: 3, claims: [
            VerifyMockClaim(id: 1, text: "The engine broadcasts trim position at 10 Hz using CAN identifier 0x1F201.", place: "3.2 · line 42", state: .evidenceChanged),
            VerifyMockClaim(id: 2, text: "Limits are read from trim_limits.json at start-up and can't change while running.", place: "3.3 · line 57", state: .contradicted),
            VerifyMockClaim(id: 3, text: "Bit 7 of the status byte means the motor is stalled.", place: "3.2 · line 46", state: .evidenceChanged, verdict: .outdated),
        ]),
        VerifyMockGroup(id: "firmer", title: "Stated more firmly than its source", count: 1, claims: [
            VerifyMockClaim(id: 6, text: "Calibration values persist in NVRAM slot 3.", place: "4 · line 71", state: .certaintyEscalation),
        ]),
        VerifyMockGroup(id: "disagrees", title: "Disagrees with another document", count: 2, claims: [
            VerifyMockClaim(id: 7, text: "The gateway forwards trim frames within 2 ms.", place: "5.1 · line 88", state: .supported),
            VerifyMockClaim(id: 8, text: "Trim range is −5° to +15°.", place: "3.3 · line 60", state: .supported, verdict: .correct),
        ]),
        VerifyMockGroup(id: "numbers", title: "Numbers, names and paths", count: 41, claims: [
            VerifyMockClaim(id: 4, text: "TrimController::tick() runs every 5 ms and never blocks on the bus.", place: "3.2 · line 49", state: .aiUnchecked),
            VerifyMockClaim(id: 5, text: "Each frame carries a 16-bit position and a status byte.", place: "3.2 · line 43", state: .supported, verdict: .correct),
            VerifyMockClaim(id: 10, text: "See the example frame: 0x1F201 [08 00 3C 00].", place: "3.2 · line 51", state: .unsupported, verdict: .notAClaim),
        ], more: 38),
        VerifyMockGroup(id: "unchanged", title: "Unchanged since verified", count: 64, claims: [
            VerifyMockClaim(id: 11, text: "The helm sends a target position every cycle.", place: "3.1 · line 31", state: .supported, verdict: .correct, bulk: true),
        ], acceptsAll: true, more: 63),
    ]

    static func blocks(current: Int) -> [VerifyMockBlock] {
        let currentGutter: (Int, VerifyMockGutter) -> VerifyMockGutter = { claim, other in claim == current ? .current : other }
        return [
            .heading("3.1 Inputs", 3),
            .paragraph([
                VerifyMockRun(text: "The helm sends a target position every cycle", claim: 11),
                VerifyMockRun(text: "; "),
                VerifyMockRun(text: "TrimController::tick()", code: true),
                VerifyMockRun(text: " reads it and clamps it to the configured limits."),
            ], .verdict(.correct), 1),
            .heading("3.2 Position broadcast", 3),
            .paragraph([
                VerifyMockRun(text: "The engine broadcasts trim position at 10 Hz using CAN identifier 0x1F201.", claim: 1),
                VerifyMockRun(text: " "),
                VerifyMockRun(text: "Each frame carries a 16-bit position and a status byte.", claim: 5),
                VerifyMockRun(text: " Bit 7 of the status byte means the motor is stalled.", claim: 3),
            ], currentGutter(1, .claim(.evidenceChanged)), 2),
            .paragraph([
                VerifyMockRun(text: "The controller lives in "),
                VerifyMockRun(text: "trim_controller.cpp", code: true, claim: 9),
                VerifyMockRun(text: "; the broadcast itself is in "),
                VerifyMockRun(text: "trim_broadcast.cpp", code: true),
                VerifyMockRun(text: "."),
            ], .verdict(.correct), 3),
            .paragraph([
                VerifyMockRun(text: "TrimController::tick()", code: true, claim: 4),
                VerifyMockRun(text: " runs every 5 ms and never blocks on the bus.", claim: 4),
            ], currentGutter(4, .claim(.aiUnchecked)), 4),
            .heading("3.3 Limits", 3),
            .paragraph([
                VerifyMockRun(text: "Limits are read from "),
                VerifyMockRun(text: "trim_limits.json", code: true, claim: 2),
                VerifyMockRun(text: " at start-up and can't change while the engine runs.", claim: 2),
                VerifyMockRun(text: " Trim range is −5° to +15°.", claim: 8),
            ], currentGutter(2, .claim(.contradicted)), 5),
            .heading("4 Calibration", 2),
            .paragraph([
                VerifyMockRun(text: "Calibration values persist in NVRAM slot 3", claim: 6),
                VerifyMockRun(text: ", written by the helm's calibration wizard after every sea trial."),
            ], currentGutter(6, .claim(.certaintyEscalation)), 6),
        ]
    }

    /// trim_broadcast.cpp around the cited lines (the panel's peek shows 38–42; the large peek 34–48).
    static let codeLines: [VerifyMockCodeLine] = [
        VerifyMockCodeLine(id: 34, number: 34, code: "#include \"trim/config.h\""),
        VerifyMockCodeLine(id: 35, number: 35, code: ""),
        VerifyMockCodeLine(id: 36, number: 36, code: "namespace trim {", commit: "4b1e0c2", author: "Ana Ruiz", age: "5 mo"),
        VerifyMockCodeLine(id: 37, number: 37, code: ""),
        VerifyMockCodeLine(id: 38, number: 38, code: "// Position broadcast (TRIM_CONTROL.md §3.2)"),
        VerifyMockCodeLine(id: 39, number: 39, code: "constexpr uint32_t kTrimFrameId = 0x1F201;"),
        VerifyMockCodeLine(id: 40, number: nil, code: "constexpr int kBroadcastHz = 10;", change: .removed),
        VerifyMockCodeLine(id: 41, number: 40, code: "const int kBroadcastHz = config.trimHz;", change: .added, commit: "9f0e2b1", author: "Sam Lee", age: "1 d"),
        VerifyMockCodeLine(id: 42, number: 41, code: "timer.every(1000 / kBroadcastHz, send);"),
        VerifyMockCodeLine(id: 43, number: 42, code: ""),
        VerifyMockCodeLine(id: 44, number: 43, code: "void send() {"),
        VerifyMockCodeLine(id: 45, number: 44, code: "    Frame f{kTrimFrameId, 3};"),
        VerifyMockCodeLine(id: 46, number: 45, code: "    f.put16(position());", commit: "7c1d2e0", author: "Priya Nair", age: "2 mo"),
        VerifyMockCodeLine(id: 47, number: 46, code: "    f.put8(status());", commit: "7c1d2e0", author: "Priya Nair", age: "2 mo"),
        VerifyMockCodeLine(id: 48, number: 47, code: "    bus.write(f);"),
    ]

    static var panelLines: [VerifyMockCodeLine] { codeLines.filter { (38 ... 42).contains($0.id) } }
}
