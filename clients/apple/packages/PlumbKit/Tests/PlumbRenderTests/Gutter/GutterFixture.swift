import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender

/// A page made for the gutter: paragraphs whose sentences are separate runs, so every claim's span is one sentence
/// with a real source range. Roles name the blocks, keys name the sentences.
@MainActor
struct GutterFixture {
    var document: RenderDocument
    var blockIDs: [String: String]
    var spans: [String: SourceRange]
    var blockForSpan: [String: String]

    /// The long sentence wraps at the 560pt measure, so "gamma" begins on a later line of the same paragraph.
    static let wrapping: [(String, String)] = [
        ("alpha", "Alpha is the first sentence of the paragraph. "),
        ("beta", "Beta is the second one, and it runs on for long enough to wrap over more than one line of the column at the standard reading size. "),
        ("gamma", "Gamma begins on a later line."),
    ]

    static func make(fillerParagraphs: Int = 0, trailing: [(String, [(String, String)])] = []) async throws -> GutterFixture {
        var tree = SyntheticTree()
        var blocks: [RenderBlock] = []
        var blockIDs: [String: String] = [:]
        var spans: [String: SourceRange] = [:]
        var blockForSpan: [String: String] = [:]
        func add(_ role: String, _ sentences: [(String, String)]) {
            let block = tree.paragraph { t in
                sentences.map { key, text in
                    let inline = t.text(text)
                    spans[key] = inline.range
                    return inline
                }
            }
            blockIDs[role] = block.id
            for (key, _) in sentences {
                blockForSpan[key] = block.id
            }
            blocks.append(block)
        }
        blocks.append(tree.heading(1, "Gutter", anchor: "gutter"))
        add("wrapping", wrapping)
        add("stack", [("crowded", "One sentence that carries five claims at once. "), ("after", "Then a quiet one.")])
        // One paragraph per state: sentences that begin on the same line share one stack, which would hide markers.
        for (key, text) in [
            ("supported", "Supported."), ("changed", "Evidence changed."), ("contradicted", "Contradicted."),
            ("unsupported", "Unsupported."), ("ai", "AI extracted."), ("escalation", "Escalated."), ("refuted", "Refuted."),
        ] {
            add("state-\(key)", [(key, text)])
        }
        add("findings", [("finding", "A finding sits here. "), ("broken", "A reference to a file that is gone.")])
        for index in 0 ..< fillerParagraphs {
            add("filler\(index)", [("filler\(index)", "Filler paragraph \(index) holds plain text with nothing in the gutter, to make the page long.")])
        }
        for (role, sentences) in trailing {
            add(role, sentences)
        }
        let document = try await RenderService().build(firstPage: tree.page(blocks), context: .standard, extensions: .core)
        return GutterFixture(document: document, blockIDs: blockIDs, spans: spans, blockForSpan: blockForSpan)
    }

    func overlay(_ id: String, _ state: RenderOverlay.State, on key: String, basis: DSBasis = .observed) -> RenderOverlay {
        let span = spans[key] ?? SourceRange(startLine: 0, startColumn: 0, endLine: 0, endColumn: 0, startOffset: 0, endOffset: 0)
        return RenderOverlay(id: id, state: state, sourceRange: Int(span.startOffset) ..< Int(span.endOffset), blockID: blockForSpan[key], basis: basis)
    }

    func claim(_ id: String, _ state: DSClaimState, on key: String, basis: DSBasis = .observed) -> RenderOverlay {
        overlay(id, .claim(state), on: key, basis: state == .aiUnchecked ? .hypothesis : basis)
    }

    /// Every marker state once: the seven claim states, a finding, a broken reference, and five claims on one
    /// sentence (three markers and "+2").
    var everyMarker: [RenderOverlay] {
        let states: [(String, DSClaimState)] = [
            ("supported", .supported), ("changed", .evidenceChanged), ("contradicted", .contradicted), ("unsupported", .unsupported),
            ("ai", .aiUnchecked), ("escalation", .certaintyEscalation), ("refuted", .refuted),
        ]
        var overlays = states.map { key, state in claim("c-\(key)", state, on: key) }
        overlays += (0 ..< 5).map { claim("crowd-\($0)", DSClaimState.allCases[$0], on: "crowded") }
        overlays += [
            claim("c-alpha", .supported, on: "alpha"),
            claim("c-gamma", .contradicted, on: "gamma"),
            overlay("f-high", .finding(.high), on: "finding"),
            overlay("r-broken", .reference(.broken), on: "broken"),
        ]
        return overlays
    }
}

/// A reader with a gutter attached, in an offscreen window.
@MainActor
final class GutterHarness {
    let text: TextKitHarness
    let gutter = ReaderGutter()

    init(size: CGSize = CGSize(width: 1000, height: 800), appearance: NSAppearance? = nil) {
        text = TextKitHarness(size: size, appearance: appearance)
        gutter.attach(to: text.reader)
    }

    var reader: ReaderTextView { text.reader }

    func install(_ fixture: GutterFixture) throws {
        try text.install(fixture.document)
    }

    func close() {
        text.close()
    }

    /// The layout fragment of a text and what the gutter places in it.
    func groups(at needle: String) -> (fragment: ReaderLayoutFragment, decoration: DecorationFragment, groups: [GutterGroup])? {
        guard let fragment = text.fragment(at: needle) as? ReaderLayoutFragment else {
            return nil
        }
        let info = fragment.info
        let state = reader.surface.snapshot
        let decoration = fragment.decorationFragment(info: info, layout: state.layout)
        let overlays = ReaderSurface.overlays(in: state, blockID: info.blockID, range: info.renderedRange, firstOfBlock: info.firstOfBlock)
        return (fragment, decoration, gutter.groups(in: fragment, fragment: decoration, overlays: overlays))
    }

    /// A rect in a fragment's coordinates, in the text view's.
    func inTextView(_ rect: CGRect, of fragment: NSTextLayoutFragment) -> CGRect {
        let origin = reader.nsTextView.textContainerOrigin
        return rect.offsetBy(dx: fragment.layoutFragmentFrame.minX + origin.x, dy: fragment.layoutFragmentFrame.minY + origin.y)
    }
}
