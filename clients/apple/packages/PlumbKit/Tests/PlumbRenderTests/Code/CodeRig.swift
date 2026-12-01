import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender

/// A page with one code block built the way the reader builds it: RenderService with the code support installed.
struct CodeRig {
    var support: CodeBlockSupport
    var extensions: RenderExtensions
    var document: RenderDocument
    var codeID: String
    var fixture: CodeFixtures.Fixture

    static func make(_ fixture: CodeFixtures.Fixture, context: RenderContext = .standard) async throws -> CodeRig {
        let support = CodeBlockSupport()
        var extensions = RenderExtensions.core
        support.install(into: &extensions)
        let made = CodeFixtures.page(fixture)
        let document = try await RenderService().build(firstPage: made.page, context: context, extensions: extensions)
        return CodeRig(support: support, extensions: extensions, document: document, codeID: made.codeID, fixture: fixture)
    }

    /// The id the page gives the fixture's code block (stable for a fixture), to name it in a context before building.
    static func codeID(_ fixture: CodeFixtures.Fixture) -> String {
        CodeFixtures.page(fixture).codeID
    }

    var block: RenderDocument.Block {
        guard let block = document.block(id: codeID) else { preconditionFailure("the code block is in the page") }
        return block
    }

    var built: BuiltText {
        get throws { try BuiltText(block) }
    }

    /// A claim pointing into the block.
    var claim: RenderOverlay {
        RenderOverlay(
            id: "claim-1",
            state: .claim(.supported),
            sourceRange: Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset),
            blockID: codeID,
            basis: .observed
        )
    }
}

/// Collects what the copy button hands over.
@MainActor
final class CopyBox {
    var copied: [String] = []
}
