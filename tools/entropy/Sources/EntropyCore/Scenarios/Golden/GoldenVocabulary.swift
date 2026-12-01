import Foundation

/// A repo that uses `[READ]`, `[INFERRED]` and `OWNER-STATED:` as labels (§10.9). Together with the premise documents
/// the repo holds READ 6x, INFERRED 6x and OWNER-STATED 5x as labels, and one stray READ in prose
/// (decisions/m1-06-vocab-counts.md).
enum Vocabulary {
    static let sessionOne = "docs/field-notes/bench-session-1.md"
    static let sessionTwo = "docs/field-notes/bench-session-2.md"
    static let sessionThree = "docs/field-notes/bench-session-3.md"
    static let checklist = "docs/field-notes/operator-checklist.md"

    /// A label with no hedge cue: the adopted label makes the sentence hedged.
    static let inferredNeedle = "The bench supply sags when the display wakes."
    /// A hedge cue under an asserted label: the adopted label makes the sentence asserted.
    static let readNeedle = "The gateway probably drops frames above the sample rate."
    static let strayNeedle = "Operators must READ the bench checklist before every flash."

    static let sessionOneText = """
    # Bench session 1

    Notes from the first bench day.

    - [READ] The gateway link came up after the second power cycle.
    - [INFERRED] The bench supply sags when the display wakes.
    - OWNER-STATED: the rig stays on the garage circuit.
    - OWNER-STATED: the programming cable is the short one.

    """

    static let sessionTwoText = """
    # Bench session 2

    Notes from the second bench day.

    - (READ) The gateway probably drops frames above the sample rate.
    - (INFERRED) The decoder queue is deeper than the pipeline needs.
    - OWNER-STATED: the test vehicle is back on Friday.

    """

    static let sessionThreeText = """
    # Bench session 3

    Notes from the third bench day.

    | Label | Note |
    |---|---|
    | [READ] | The status lights stay green for the whole run. |
    | [INFERRED] | The queue depth was set by hand. |
    | OWNER-STATED | the display brightness is fixed at night. |

    """

    static let checklistText = """
    # Operator checklist

    Steps before a flash.

    1. Seat the programming cable.
    2. Operators must READ the bench checklist before every flash.
    3. Power the bench supply last.

    """
}

extension GoldenScenarios {
    static func epistemicVocabulary(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        repo.commit(at: .slot(Golden.Slot.vocabulary), Golden.meta(Golden.author, "Add the bench session notes"))
        repo.write(Vocabulary.sessionOne, Vocabulary.sessionOneText, at: .slot(Golden.Slot.vocabulary))
        repo.write(Vocabulary.sessionTwo, Vocabulary.sessionTwoText, at: .slot(Golden.Slot.vocabulary))
        repo.write(Vocabulary.sessionThree, Vocabulary.sessionThreeText, at: .slot(Golden.Slot.vocabulary))
        repo.write(Vocabulary.checklist, Vocabulary.checklistText, at: .slot(Golden.Slot.vocabulary))

        repo.fragment(file: "README.md", key: "62-field-notes", order: 62, text: """
        ## Bench field notes

        - [Session 1](docs/field-notes/bench-session-1.md)
        - [Session 2](docs/field-notes/bench-session-2.md)
        - [Session 3](docs/field-notes/bench-session-3.md)
        - [Operator checklist](docs/field-notes/operator-checklist.md)

        """, from: .slot(Golden.Slot.vocabulary))
        let inferredLine = try Golden.line(of: Vocabulary.inferredNeedle, in: Vocabulary.sessionOneText, path: Vocabulary.sessionOne)
        let readLine = try Golden.line(of: Vocabulary.readNeedle, in: Vocabulary.sessionTwoText, path: Vocabulary.sessionTwo)
        let strayLine = try Golden.line(of: Vocabulary.strayNeedle, in: Vocabulary.checklistText, path: Vocabulary.checklist)

        func override(_ path: String, _ line: Int, label: String, assertion: String, without: String) -> JSONValue {
            .object(Golden.object([
                "path": .string(path), "line": .int(Int64(line)), "label": .string(label),
                "assertion": .string(assertion), "assertion_without_label": .string(without),
                "assertion_source": .string("repo_vocabulary"),
            ]))
        }

        let entry = ExpectedEntry(
            scenario: "epistemicVocabulary", repo: context.primaryRepoName, key: "epistemic_vocab",
            details: Golden.object([
                "adopted": Golden.strings(["INFERRED", "OWNER-STATED", "READ"]),
                "counts": .object(Golden.object(["READ": .int(6), "INFERRED": .int(6), "OWNER-STATED": .int(5)])),
                "docs_with_label": .object(Golden.object(["READ": .int(5), "INFERRED": .int(5), "OWNER-STATED": .int(4)])),
                "label_forms": Golden.strings(["bracket", "parenthesis", "table_cell", "sentence_start"]),
                "overrides": .array([
                    override(Vocabulary.sessionOne, inferredLine, label: "INFERRED", assertion: "hedged", without: "asserted"),
                    override(Vocabulary.sessionTwo, readLine, label: "READ", assertion: "asserted", without: "hedged"),
                ]),
                "ignored_stray": .object(Golden.object([
                    "path": .string(Vocabulary.checklist), "line": .int(Int64(strayLine)), "word": .string("READ"),
                ])),
                "unadopted": .object(Golden.object(["UNKNOWN": .int(1)])),
            ]))
        Golden.expectEntry(context, docs: entry)
    }
}
