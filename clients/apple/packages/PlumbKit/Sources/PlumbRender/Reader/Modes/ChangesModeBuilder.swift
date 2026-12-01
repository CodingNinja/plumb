import Foundation
import PlumbClient
import PlumbDesign
#if canImport(AppKit)
    import AppKit
#elseif canImport(UIKit)
    import UIKit
#endif

/// Turns the backend's section diff (documents.sectionDiff) into a RenderDocument for the same ReaderTextView
/// (APP_DESIGN §4.5.9 mode 3, §5.7.7): one block per changed section with a header line (the change's chip, then the
/// section's title), the section path above it when the section is nested, and the section's text in SF Mono: new
/// text for Added, new text then the old text under "Before" for Changed, the old text struck through for Removed.
/// The chip is a glyph (plus, arrows, minus) in the signal colour next to its text label; no text is ever drawn in a
/// signal colour. The diff itself is the backend's: Swift only draws it.
///
/// The header's run carries the source range of the section's blocks in the rendered document (when they are still
/// there), so a reading position by source offset lands on the section, and a section that no longer exists in the
/// new text (Removed) has no position.
public struct ChangesModeBuilder: Sendable {
    public static let rendererVersion = "plumb-changes-1"

    public let context: RenderContext
    public let docUID: String
    public let contentOid: String
    public let meta: ResultMeta
    /// Source range of every block of the rendered document, by block id.
    public let blockRanges: [String: SourceRange]

    public init(context: RenderContext, docUID: String, contentOid: String, meta: ResultMeta, blockRanges: [String: SourceRange]) {
        self.context = context
        self.docUID = docUID
        self.contentOid = contentOid
        self.meta = meta
        self.blockRanges = blockRanges
    }

    /// A builder for the sections of a rendered document.
    public init(context: RenderContext, rendered document: RenderDocument) {
        self.init(
            context: context,
            docUID: document.id.docUID,
            contentOid: document.id.contentOid,
            meta: document.meta.result,
            blockRanges: Dictionary(document.blocks.map { ($0.id, $0.sourceRange) }, uniquingKeysWith: { first, _ in first })
        )
    }

    /// The note that says the diff is against the previous commit, because the document has no verified baseline.
    public static func fallbackNote(for info: SectionDiffInfo?) -> String? {
        info?.fellBack == true ? ModesCatalog.required("modes.changes.fallbackNote") : nil
    }

    /// The text shown when nothing changed.
    public static func emptyMessage(for info: SectionDiffInfo?) -> String {
        ModesCatalog.required(info?.fellBack == true ? "modes.changes.emptyFallback" : "modes.changes.empty")
    }

    /// The localized label of a change's chip.
    public static func label(for change: SectionChangeKind) -> String {
        switch change {
        case .added: ModesCatalog.required("modes.changes.added")
        case .removed: ModesCatalog.required("modes.changes.removed")
        default: ModesCatalog.required("modes.changes.changed")
        }
    }

    /// The glyph of a change's chip: plus in a circle, arrows in a circle, minus in a circle (§5.7.7).
    public static func glyph(for change: SectionChangeKind) -> String {
        switch change {
        case .added: "\u{2295}"
        case .removed: "\u{2296}"
        default: "\u{27F3}"
        }
    }

    /// The document of every change loaded so far. `info` carries the baseline and whether it fell back.
    public func document(changes: [SectionChange], info: SectionDiffInfo?) throws(RenderDocumentError) -> RenderDocument {
        let sheet = RenderStyleSheet(context: context)
        let notes = Notes(sheet: sheet)
        var blocks: [RenderDocument.Block] = []
        if let note = Self.fallbackNote(for: info) {
            blocks.append(plain(id: "chg-note", note, element: .body, sheet: sheet, notes: notes))
        }
        if changes.isEmpty {
            blocks.append(plain(id: "chg-empty", Self.emptyMessage(for: info), element: .body, sheet: sheet, notes: notes))
        }
        for (index, change) in changes.enumerated() {
            blocks.append(section(change, index: index, sheet: sheet, notes: notes))
        }
        let tree = blocks.map { RenderBlock(id: $0.id, range: $0.sourceRange, sectionPath: $0.sectionPath, data: .paragraph(RenderParagraph(inlines: []))) }
        let page = RenderPage(
            docUID: docUID,
            contentOid: "changes:\(contentOid):\(info?.baseCommit ?? "none"):\(info?.headCommit ?? "")",
            rendererVersion: Self.rendererVersion,
            anchors: [],
            blocks: tree,
            totalBlocks: Int64(tree.count),
            meta: meta
        )
        return try RenderDocument(firstPage: page, blocks: blocks)
    }

    // MARK: Blocks

    /// Paragraph styles that must outlive the build (RunStyle caches by object identity).
    private struct Notes {
        let header: NSParagraphStyle
        let path: NSParagraphStyle
        let body: NSParagraphStyle
        let bodyLast: NSParagraphStyle
        let label: NSParagraphStyle
        let note: NSParagraphStyle

        init(sheet: RenderStyleSheet) {
            header = sheet.paragraphStyle(.h3, indent: 0)
            path = Self.spaced(sheet.paragraphStyle(.body, indent: 0), before: 0, after: 2)
            let code = sheet.paragraphStyle(.codeBlock, indent: 0)
            body = Self.spaced(code, before: 0, after: 0, wrap: true)
            bodyLast = Self.spaced(code, before: 0, after: sheet.spec(.codeBlock).spaceAfter, wrap: true)
            label = Self.spaced(sheet.paragraphStyle(.body, indent: 0), before: 8, after: 2)
            note = sheet.paragraphStyle(.body, indent: 0)
        }

        private static func spaced(_ base: NSParagraphStyle, before: CGFloat, after: CGFloat, wrap: Bool = false) -> NSParagraphStyle {
            let style = (base.mutableCopy() as? NSMutableParagraphStyle) ?? NSMutableParagraphStyle()
            style.paragraphSpacingBefore = before
            style.paragraphSpacing = after
            if wrap {
                style.lineBreakMode = .byCharWrapping
            }
            return style
        }
    }

    private func plain(id: String, _ message: String, element: DSReaderElement, sheet: RenderStyleSheet, notes: Notes) -> RenderDocument.Block {
        var style = RunStyle(element: element, paragraph: notes.note, blockID: id, blockKind: .paragraph)
        style.tone = .secondary
        var text = AttributedString(message, attributes: style.attributes(sheet: sheet, sourceRange: nil))
        text += AttributedString("\n", attributes: style.separatorAttributes(sheet: sheet))
        return RenderDocument.Block(id: id, kind: .paragraph, sourceRange: Self.zero, sectionPath: [], text: text)
    }

    private func section(_ change: SectionChange, index: Int, sheet: RenderStyleSheet, notes: Notes) -> RenderDocument.Block {
        let id = "chg-\(index)"
        let range = sourceRange(of: change)
        var text = AttributedString()
        let signals = DSPlatformColor.ds

        // Header: chip (glyph in its signal colour, text label in secondary) and the section's title.
        var header = RunStyle(element: .h3, paragraph: notes.header, blockID: id, blockKind: .paragraph)
        var glyph = AttributedString(Self.glyph(for: change.change) + " ", attributes: header.attributes(sheet: sheet, sourceRange: nil))
        glyph.foregroundColor = switch change.change {
        case .added: signals.signalOk
        case .removed: signals.signalAct
        default: signals.signalWatch
        }
        var chipStyle = RunStyle(element: .body, paragraph: notes.header, blockID: id, blockKind: .paragraph)
        chipStyle.strong = true
        chipStyle.tone = .secondary
        let chip = AttributedString(Self.label(for: change.change) + "   ", attributes: chipStyle.attributes(sheet: sheet, sourceRange: nil))
        let title = change.heading.isEmpty ? ModesCatalog.required("modes.changes.preamble") : change.heading
        header.tone = .text
        let titleRun = AttributedString(title, attributes: header.attributes(sheet: sheet, sourceRange: range))
        text += glyph + chip + titleRun
        text += AttributedString("\n", attributes: header.attributes(sheet: sheet, sourceRange: nil))

        if change.sectionPath.count > 1 {
            var path = RunStyle(element: .body, paragraph: notes.path, blockID: id, blockKind: .paragraph)
            path.tone = .secondary
            let trail = change.sectionPath.dropLast().joined(separator: " \u{203A} ")
            text += AttributedString(trail + "\n", attributes: path.attributes(sheet: sheet, sourceRange: nil))
        }

        switch change.change {
        case .added:
            text += body(change.text ?? "", id: id, sheet: sheet, notes: notes, secondary: false, struck: false, last: true)
        case .removed:
            text += body(change.oldText ?? "", id: id, sheet: sheet, notes: notes, secondary: true, struck: true, last: true)
        default:
            text += body(change.text ?? "", id: id, sheet: sheet, notes: notes, secondary: false, struck: false, last: change.oldText == nil)
            if let old = change.oldText {
                var label = RunStyle(element: .body, paragraph: notes.label, blockID: id, blockKind: .paragraph)
                label.tone = .secondary
                label.strong = true
                text += AttributedString(ModesCatalog.required("modes.changes.before") + "\n", attributes: label.attributes(sheet: sheet, sourceRange: nil))
                text += body(old, id: id, sheet: sheet, notes: notes, secondary: true, struck: false, last: true)
            }
        }
        return RenderDocument.Block(id: id, kind: .paragraph, sourceRange: range ?? Self.zero, sectionPath: change.sectionPath, text: text)
    }

    /// One paragraph per line of a section's text, in SF Mono; the last line holds the space after the section.
    private func body(_ string: String, id: String, sheet: RenderStyleSheet, notes: Notes, secondary: Bool, struck: Bool, last: Bool) -> AttributedString {
        var lines = string.split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        if lines.last == "" {
            lines.removeLast()
        }
        if lines.isEmpty {
            lines = [""]
        }
        var out = AttributedString()
        for (index, line) in lines.enumerated() {
            let isLast = last && index == lines.count - 1
            var style = RunStyle(element: .codeBlock, paragraph: isLast ? notes.bodyLast : notes.body, blockID: id, blockKind: .paragraph)
            style.tone = secondary ? .secondary : .text
            style.strikethrough = struck
            out += AttributedString(line + "\n", attributes: style.attributes(sheet: sheet, sourceRange: nil))
        }
        return out
    }

    private func sourceRange(of change: SectionChange) -> SourceRange? {
        let ranges = change.blockIds.compactMap { blockRanges[$0] }
        guard let first = ranges.min(by: { $0.startOffset < $1.startOffset }), let last = ranges.max(by: { $0.endOffset < $1.endOffset }) else { return nil }
        return SourceRange(
            startLine: first.startLine,
            startColumn: first.startColumn,
            endLine: last.endLine,
            endColumn: last.endColumn,
            startOffset: first.startOffset,
            endOffset: last.endOffset
        )
    }

    static let zero = SourceRange(startLine: 1, startColumn: 1, endLine: 1, endColumn: 1, startOffset: 0, endOffset: 0)
}

private extension AttributedString {
    var foregroundColor: DSPlatformColor? {
        get { self[PlatformAttributes.ForegroundColorAttribute.self] }
        set { self[PlatformAttributes.ForegroundColorAttribute.self] = newValue }
    }
}
