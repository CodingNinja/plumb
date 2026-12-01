import Foundation
import PlumbClient

/// What a code block shows (lead-70): the text as written, or, for JSON, the pretty-printed view. The source is
/// never changed; "Formatted" is display only, and Copy always gives the text as written.
struct CodeDisplay {
    /// The text the block lays out (as written, or formatted).
    var text: String
    var highlights: [CodeHighlight]?
    /// The formatted view is showing.
    var formatted: Bool
    /// The block is JSON that parsed, so the As written / Formatted switch is offered.
    var canFormat: Bool
    /// The pretty-printed text when `canFormat` (what "Copy formatted" puts on the pasteboard).
    var formattedText: String?

    static func resolve(_ code: RenderCode, blockID: String, context: RenderContext) -> CodeDisplay {
        let written = CodeDisplay(text: code.text, highlights: code.highlights, formatted: false, canFormat: false, formattedText: nil)
        guard CodeJSONFormatter.isCandidate(language: code.language), let result = CodeJSONFormatter.format(code.text) else {
            return written
        }
        // Default: formatted only when the author did not already lay it out over several lines, and when no claim
        // or evidence points into it (their line numbers mean the original lines).
        let byDefault = !CodeJSONFormatter.isMultiLine(code.text) && !context.codeAnchored.contains(blockID)
        let formatted = context.codeFormat[blockID] ?? byDefault
        return CodeDisplay(
            text: formatted ? result.text : code.text,
            highlights: formatted ? result.highlights : code.highlights,
            formatted: formatted,
            canFormat: true,
            formattedText: result.text
        )
    }
}
