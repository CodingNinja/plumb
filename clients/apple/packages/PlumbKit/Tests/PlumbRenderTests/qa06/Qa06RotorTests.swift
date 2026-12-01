import Foundation
@testable import PlumbRender
import Testing

/// qa-06 RDR-15: rotors for code blocks, tables and diagrams besides headings, claims, findings and links.
@Suite("qa-06 rotors")
@MainActor
struct Qa06RotorTests {
    @Test func theReaderOffersARotorForCodeTablesAndDiagrams() {
        let titles = ReaderRotorKind.allCases.map(\.title)
        #expect(titles.contains("Code Blocks"))
        #expect(titles.contains("Tables"))
        #expect(titles.contains("Diagrams"))
    }

    @Test func codeBlocksAreListedInOrderWithTheirFirstLine() async throws {
        var tree = SyntheticTree()
        let intro = tree.heading(1, "Intro", anchor: "intro")
        let first = tree.code(language: "swift", "let a = 1\nlet b = 2")
        let second = tree.code(language: "go", "func main() {}")
        let document = try await RenderService().build(
            firstPage: tree.page([intro, first, second], anchors: []), context: .standard, extensions: .core
        )
        let entries = ReaderAccessibilityModel.entries(.code, document: document, overlays: [], aiEnabled: true)
        #expect(entries.map(\.label) == ["Code block 1: let a = 1", "Code block 2: func main() {}"])
        #expect(entries.allSatisfy { $0.kind == .code })
        #expect(ReaderAccessibilityModel.entries(.tables, document: document, overlays: [], aiEnabled: true).isEmpty)
    }
}
