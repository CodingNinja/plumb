import Foundation
import os
import PlumbClient
@testable import PlumbRender

/// RenderBuilding for session tests: every page block becomes one run of its id (carrying the block's source
/// range, the way RenderService marks runs), so RenderDocument's maps work without a markdown parser. It records
/// what it was asked to build.
final class PassThroughRenderBuilder: RenderBuilding {
    struct Record: Sendable {
        var builds = 0
        var appends = 0
        var contexts: [RenderContext] = []
    }

    private let state = OSAllocatedUnfairLock(initialState: Record())
    /// An error to throw from the next `build` (a render service failure).
    private let failure = OSAllocatedUnfairLock<(any Error)?>(initialState: nil)

    var record: Record { state.withLock { $0 } }

    func failNextBuild(with error: any Error) {
        failure.withLock { $0 = error }
    }

    func build(firstPage page: RenderPage, context: RenderContext, extensions _: RenderExtensions) async throws -> RenderDocument {
        if let error = failure.withLock({ value -> (any Error)? in defer { value = nil }
            return value
        }) {
            throw error
        }
        state.withLock {
            $0.builds += 1
            $0.contexts.append(context)
        }
        return try RenderDocument(firstPage: page, blocks: Self.blocks(of: page))
    }

    func append(_ page: RenderPage, to document: RenderDocument, context: RenderContext, extensions _: RenderExtensions) async throws -> RenderDocument {
        state.withLock {
            $0.appends += 1
            $0.contexts.append(context)
        }
        var next = document
        try next.append(page: page, blocks: Self.blocks(of: page))
        return next
    }

    static func blocks(of page: RenderPage) -> [RenderDocument.Block] {
        page.blocks.map { block in
            var text = AttributedString("\(block.id)\n")
            text.plumb.sourceRange = block.range
            text.plumb.blockID = block.id
            return RenderDocument.Block(id: block.id, kind: .init(block.kind), sourceRange: block.range, sectionPath: block.sectionPath, text: text)
        }
    }
}
