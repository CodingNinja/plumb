import Foundation
import PlumbSnapshotSupport
import Testing

/// design/StateMatrix.yaml against the snapshots on disk (APP_DESIGN §5.12: "a test fails if a cell has no snapshot").
@Suite("State matrix")
struct StateMatrixTests {
    private static let root = SnapshotRoot.tests()

    private static func load() throws -> StateMatrix {
        let url = SnapshotRoot.checkout().appendingPathComponent("design/StateMatrix.yaml")
        return try StateMatrix.parse(String(contentsOf: url, encoding: .utf8))
    }

    private static func currentMilestone() throws -> String {
        let url = SnapshotRoot.apple().appendingPathComponent("Config/CurrentMilestone")
        return try String(contentsOf: url, encoding: .utf8).trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private static func exists(_ id: String) -> Bool {
        SnapshotReference(id).missingModes(in: root).isEmpty
    }

    @Test func theFileListsEveryV1ScreenOnce() throws {
        let matrix = try Self.load()
        #expect(matrix.screens.map(\.name) == StateMatrix.v1Screens)
        #expect(Set(matrix.screens.map(\.name)).count == matrix.screens.count)
    }

    @Test func everyCellDueAtTheCurrentMilestoneHasItsSnapshot() throws {
        let problems = try Self.load().problems(current: Self.currentMilestone(), exists: Self.exists)
        #expect(problems.isEmpty, "\(problems)")
    }

    /// The Reader is built (M6b): whatever CurrentMilestone says, its cells must be complete and on disk.
    @Test func theReaderRowsAreCompleteAndPictured() throws {
        let matrix = try Self.load()
        let reader = try #require(matrix.screen("Reader"))
        #expect(reader.milestone == "M6b")
        let states = reader.cells.map(\.state)
        for state in StateMatrix.requiredStates + ["deleted-since-index", "over-2mb"] {
            #expect(states.contains(state), "the Reader has no \(state) row")
        }
        let problems = matrix.problems(current: "M6b", exists: Self.exists).filter { $0.hasPrefix("Reader") }
        #expect(problems.isEmpty, "\(problems)")
    }

    @Test func theReaderCopyIsTheSpecsCopy() throws {
        let reader = try #require(Self.load().screen("Reader"))
        let copy = Dictionary(uniqueKeysWithValues: reader.cells.map { ($0.state, $0.copy) })
        #expect(copy["empty"]?.hasPrefix("Empty file · created by Cursor 2 d ago") == true)
        #expect(copy["error"] == "Couldn't read TRIM_CONTROL.md (permission denied). Showing the last indexed version from a83f21d. [Locate…]")
        #expect(copy["ai-off"]?.hasPrefix("No ✦ pins; deterministic claim pins are unchanged.") == true)
        #expect(copy["deleted-since-index"]?.contains("[Show what referenced it]") == true)
    }

    @Test func theMilestoneOrderIsRespected() {
        #expect(StateMatrix.isBefore("M6b", orEqualTo: "M6b"))
        #expect(StateMatrix.isBefore("M1", orEqualTo: "M7a"))
        #expect(!StateMatrix.isBefore("M7a", orEqualTo: "M6b"))
        #expect(!StateMatrix.isBefore("M7a", orEqualTo: "M99"))
    }

    // MARK: The check itself

    private static let sample = """
    schema: 1
    screens:
      - screen: "Reader"
        milestone: M6b
        states:
          - state: empty
            copy: "Empty file"
            snapshot: "A/B/c.d"
            milestone: M6b
          - state: loading
            copy: "Loading"
            snapshot: ""
            milestone: M6b
      - screen: "Later"
        milestone: M10
        states: []
    """

    @Test func aCellWithoutASnapshotFailsOnceItsMilestoneIsReached() throws {
        let matrix = try StateMatrix.parse(Self.sample)
        let early = matrix.problems(current: "M6a", exists: { _ in true })
        #expect(early.isEmpty, "\(early)")
        let due = matrix.problems(current: "M6b", exists: { _ in true })
        #expect(due.contains("Reader / loading is due at M6b and has no snapshot"))
        #expect(due.contains("Reader is due at M6b and has no partial row"))
        #expect(!due.contains { $0.hasPrefix("Later") })
        let missing = matrix.problems(current: "M6a", exists: { _ in false })
        #expect(missing == ["Reader / empty: snapshot A/B/c.d is not committed in all four modes"])
    }

    @Test func theParserNamesTheLineItCannotRead() {
        #expect(throws: StateMatrix.ParseError.self) { try StateMatrix.parse("schema: 2\nscreens:\n") }
        #expect(throws: StateMatrix.ParseError.self) { try StateMatrix.parse("schema: 1\nscreens:\n  - screen: \"A\"\n    milestone: M1\n    states:\n      - state: empty\n") }
    }
}
