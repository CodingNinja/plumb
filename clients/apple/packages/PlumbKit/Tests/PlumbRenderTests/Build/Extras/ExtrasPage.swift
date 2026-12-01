import Foundation
import PlumbClient
@testable import PlumbRender

extension SyntheticTree {
    mutating func footnoteRef(_ label: String, blockID: String?) -> RenderInline {
        RenderInline(range: span("[^\(label)]"), data: .footnoteRef(RenderFootnoteRef(label: label, blockID: blockID)))
    }

    mutating func html(_ tag: HtmlInlineTag, _ text: String) -> RenderInline {
        let start = here
        markup("<\(tag.rawValue)>")
        let child = self.text(text)
        markup("</\(tag.rawValue)>")
        return RenderInline(range: span(from: start), data: .htmlInline(RenderHtmlInline(tag: tag, children: [child])))
    }

    mutating func lineBreak() -> RenderInline {
        RenderInline(range: span("<br>"), data: .htmlInline(RenderHtmlInline(tag: .br, children: [])))
    }

    mutating func image(alt: String, src: String, status: LinkStatus, remote: Bool = false) -> RenderInline {
        let range = span("![\(alt)](\(src))")
        let resolution = LinkResolution(status: status, path: remote ? nil : src, url: remote ? src : nil)
        return RenderInline(range: range, data: .image(RenderImage(alt: alt, rawSrc: src, resolution: resolution, remoteBlocked: remote)))
    }

    /// A callout block: `> [!TYPE] title` and a body of paragraphs.
    mutating func callout(
        kind: CalloutKind,
        source: CalloutSource = .github,
        rawType: String,
        title: String? = nil,
        body: [(inout SyntheticTree) -> [RenderInline]]
    ) -> RenderBlock {
        let start = here
        markup("> [!\(rawType)]")
        var titleInlines: [RenderInline] = []
        if let title {
            markup(" ")
            titleInlines = [text(title)]
        }
        markup("\n")
        var children: [RenderBlock] = []
        for make in body {
            markup("> ")
            let paragraphStart = here
            let inlines = make(&self)
            let range = span(from: paragraphStart)
            markup("\n")
            children.append(RenderBlock(id: id(), range: range, sectionPath: [], data: .paragraph(RenderParagraph(inlines: inlines))))
        }
        let range = span(from: start)
        markup("\n")
        return RenderBlock(
            id: id(),
            range: range,
            sectionPath: [],
            data: .callout(RenderCallout(calloutKind: kind, source: source, rawType: rawType, title: titleInlines, children: children))
        )
    }

    mutating func footnoteDefinition(_ label: String, id blockID: String, _ body: String) -> RenderBlock {
        let start = here
        markup("[^\(label)]: ")
        let paragraphStart = here
        let inline = text(body)
        let paragraph = RenderBlock(id: id(), range: span(from: paragraphStart), sectionPath: [], data: .paragraph(RenderParagraph(inlines: [inline])))
        let range = span(from: start)
        markup("\n\n")
        return RenderBlock(id: blockID, range: range, sectionPath: [], data: .footnoteDefinition(RenderFootnoteDefinition(label: label, children: [paragraph])))
    }

    mutating func details(summary: String, open: Bool, body: [String]) -> RenderBlock {
        let start = here
        markup(open ? "<details open>\n<summary>" : "<details>\n<summary>")
        let summaryInline = text(summary)
        markup("</summary>\n\n")
        var children: [RenderBlock] = []
        for line in body {
            let paragraphStart = here
            let inline = text(line)
            children.append(RenderBlock(id: id(), range: span(from: paragraphStart), sectionPath: [], data: .paragraph(RenderParagraph(inlines: [inline]))))
            markup("\n\n")
        }
        markup("</details>")
        let range = span(from: start)
        markup("\n\n")
        return RenderBlock(
            id: id(),
            range: range,
            sectionPath: [],
            data: .details(RenderDetails(summary: [summaryInline], open: open, children: children))
        )
    }

    mutating func htmlRaw(_ source: String) -> RenderBlock {
        let range = span(source)
        markup("\n\n")
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .htmlRaw(RenderHtmlRaw(source: source)))
    }
}

/// The extras page: every callout type, footnote references and definitions, the HTML subset, images and a raw HTML
/// block, over a real synthetic source.
enum ExtrasPage {
    struct Built {
        var tree: SyntheticTree
        var page: RenderPage
        var ids: [String: String]
    }

    static let footnoteID = "b_footnote_1"

    static func make() -> Built {
        var tree = SyntheticTree()
        var ids: [String: String] = [:]
        var blocks: [RenderBlock] = []
        func add(_ role: String, _ block: RenderBlock) {
            ids[role] = block.id
            blocks.append(block)
        }
        add("title", tree.heading(1, "Extras", anchor: "extras"))
        add("note", tree.callout(kind: .note, rawType: "NOTE", body: [{ [$0.text("A note about the trim loop.")] }]))
        add("tip", tree.callout(kind: .tip, rawType: "TIP", body: [{ [$0.text("A tip with "), $0.code("trim --dry-run"), $0.text(" inside.")] }]))
        add("important", tree.callout(kind: .important, rawType: "IMPORTANT", body: [{ [$0.text("Read this before the first run.")] }]))
        add("warning", tree.callout(kind: .warning, rawType: "WARNING", body: [
            { [$0.text("The watchdog trips after 300 ms.")] },
            { [$0.text("Press "), $0.html(.kbd, "Cmd"), $0.text(" + "), $0.html(.kbd, "K"), $0.text(" to search.")] },
        ]))
        add("caution", tree.callout(kind: .caution, rawType: "CAUTION", body: [{ [$0.text("This resets the integrator.")] }]))
        add("obsidianTitled", tree.callout(
            kind: .tip, source: .obsidian, rawType: "tip", title: "An Obsidian callout, titled",
            body: [{ [$0.text("Obsidian callouts carry a title after the type.")] }]
        ))
        add("obsidianOther", tree.callout(
            kind: .other, source: .obsidian, rawType: "question",
            body: [{ [$0.text("A question type is not one of the five, and still has a glyph.")] }]
        ))
        add("inlines", tree.paragraph { t in
            [
                t.text("The sensor trips after 300 ms"), t.footnoteRef("watchdog", blockID: footnoteID), t.text(". Water is H"), t.html(.sub, "2"), t.text("O and the area is 12 m"),
                t.html(.sup, "2"), t.text(". Press "), t.html(.kbd, "Cmd"), t.text(" + "), t.html(.kbd, "K"), t.text("."), t.lineBreak(),
                t.text("A missing note"), t.footnoteRef("lost", blockID: nil), t.text(".")
            ]
        })
        add("images", tree.paragraph { t in
            [
                t.image(alt: "Sensor, controller and actuator", src: "assets/trim-diagram.svg", status: .ok), t.text(" "),
                t.image(alt: "Remote chart", src: "https://example.com/trim-chart.png", status: .externalUnchecked, remote: true), t.text(" "),
                t.image(alt: "", src: "assets/no-alt.png", status: .ok), t.text(" "),
                t.image(alt: "Gone", src: "assets/gone.png", status: .missingFile),
            ]
        })
        add("footnote", tree.footnoteDefinition("watchdog", id: footnoteID, "Measured on the bench rig, see the field notes."))
        add("details", tree.details(summary: "Show the calibration steps", open: false, body: ["First, zero the sensor.", "Then run the sweep."]))
        add("raw", tree.htmlRaw("<script>alert(\"not executed\")</script>"))
        return Built(tree: tree, page: tree.page(blocks, anchors: [RenderAnchor(slug: "extras", blockID: ids["title"] ?? "", source: .heading)]), ids: ids)
    }

    static var extensions: RenderExtensions {
        var extensions = RenderExtensions.core
        ExtrasSupport().install(into: &extensions)
        return extensions
    }
}
