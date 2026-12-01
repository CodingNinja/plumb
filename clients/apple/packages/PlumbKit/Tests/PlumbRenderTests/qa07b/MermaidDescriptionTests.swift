@testable import PlumbRender
import Testing

/// ENG-10: a diagram's text alternative names its kind and the words in it.
@Suite("Mermaid description")
struct MermaidDescriptionTests {
    @Test func aFlowchartNamesItsKindAndItsBoxes() {
        let source = "flowchart LR\n  A[Start] --> B{Is it ready?}\n  B -->|yes| C(Ship it)\n  B -->|no| D[Wait]"
        #expect(MermaidDescription.kind(of: source) == "Flowchart")
        let label = MermaidDescription.label(for: source)
        #expect(label == "Flowchart: Start, Is it ready?, yes, Ship it, no, Wait")
    }

    @Test func aSequenceDiagramNamesPeopleAndMessages() {
        let source = "sequenceDiagram\n  participant A as Alice\n  participant B as Bob\n  A->>B: Hello Bob"
        #expect(MermaidDescription.kind(of: source) == "Sequence diagram")
        let names = MermaidDescription.names(in: source)
        #expect(names.contains("Alice") && names.contains("Bob") && names.contains("Hello Bob"))
    }

    @Test func aLongDiagramSaysHowManyMoreThereAre() {
        let boxes = (1 ... 20).map { "N\($0)[Step \($0)]" }.joined(separator: "\n  ")
        let label = MermaidDescription.label(for: "graph TD\n  \(boxes)")
        #expect(label.hasPrefix("Flowchart: Step 1, Step 2"))
        #expect(label.hasSuffix(", and 8 more"))
    }

    @Test func anUnknownOrEmptyDiagramIsJustADiagram() {
        #expect(MermaidDescription.label(for: "") == "Diagram")
        #expect(MermaidDescription.kind(of: "someFutureKind\n a") == "Diagram")
        #expect(MermaidDescription.label(for: "%% only a comment") == "Diagram")
    }
}
