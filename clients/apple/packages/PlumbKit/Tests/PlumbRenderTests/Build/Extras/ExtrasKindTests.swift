import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// Attribute assertions per extras kind on the synthetic extras page (APP_DESIGN §5.3.2, §5.6, §10.3).
@Suite("Extras kinds")
struct ExtrasKindTests {
    let built = ExtrasPage.make()

    func document(_ context: RenderContext = .standard) async throws -> RenderDocument {
        try await RenderService().build(firstPage: built.page, context: context, extensions: ExtrasPage.extensions)
    }

    func builtText(_ role: String, in document: RenderDocument) throws -> BuiltText {
        let id = try #require(built.ids[role])
        return try BuiltText(#require(document.block(id: id)))
    }

    /// The attachment descriptors of a built block, in order.
    func descriptors(_ text: BuiltText) -> [AttachmentDescriptor] {
        text.attributed.runs.compactMap { $0[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] }
    }

    // MARK: Callouts

    @Test func everyPageBlockBecomesOneBlockInOrder() async throws {
        let document = try await document()
        #expect(document.blocks.map(\.id) == built.page.blocks.map(\.id))
        for block in document.blocks where !block.text.characters.isEmpty {
            #expect(block.text.characters.last == "\n", "block \(block.id) must end with its paragraph separator")
        }
    }

    @Test func calloutStylesMapTheFiveTypesToGlyphsAndTints() {
        let expected: [(CalloutStyle.Family, String, CalloutStyle.Tint)] = [
            (.note, "info.circle.fill", .reference),
            (.tip, "lightbulb.fill", .guide),
            (.important, "exclamationmark.bubble.fill", .decision),
            (.warning, "exclamationmark.triangle.fill", .watch),
            (.caution, "exclamationmark.octagon.fill", .urgent),
        ]
        for (family, symbol, tint) in expected {
            let style = CalloutStyle(family: family, rawType: family.rawValue)
            #expect(style.symbolName == symbol)
            #expect(style.tint == tint)
        }
        #expect(CalloutStyle.Family.allCases.count == 5)
    }

    @Test func obsidianTypesBorrowTheClosestFamily() {
        func family(_ type: String) -> CalloutStyle.Family {
            CalloutStyle.family(kind: .other, rawType: type)
        }
        #expect(family("question") == .important)
        #expect(family("FAQ") == .important)
        #expect(family("success") == .tip)
        #expect(family("danger") == .caution)
        #expect(family("bug") == .caution)
        #expect(family("info") == .note)
        #expect(family("something-new") == .note)
        #expect(CalloutStyle.family(kind: .warning, rawType: "WARNING") == .warning)
    }

    @Test func defaultTitlesComeFromTheTypeAsWritten() {
        #expect(CalloutStyle(family: .note, rawType: "NOTE").defaultTitle == "Note")
        #expect(CalloutStyle(family: .caution, rawType: "caution").defaultTitle == "Caution")
        #expect(CalloutStyle(family: .important, rawType: "question").defaultTitle == "Question")
        #expect(CalloutStyle(family: .important, rawType: "faq").defaultTitle == "Faq")
    }

    @Test func calloutHasGlyphDefaultTitleAndBody() async throws {
        let document = try await document()
        let note = try builtText("note", in: document)
        #expect(note.string == "\u{FFFC} Note\nA note about the trim loop.\n")
        let glyph = try #require(descriptors(note).first)
        #expect(glyph.kind == .calloutGlyph)
        #expect(glyph.placement == .inline)
        if case let .block(source) = glyph.source, case let .callout(callout) = source.data {
            #expect(callout.rawType == "NOTE")
        } else {
            Issue.record("the glyph's source is the callout block")
        }
        #expect(ExtrasSymbolProvider.symbol(for: glyph).name == "info.circle.fill")
        let title = try #require(note.font(at: "Note"))
        #expect(title.pointSize == 15)
        #expect(title.weight.rawValue >= NSFont.Weight.semibold.rawValue)
        #expect(note.color(at: "A note") == DSName.text)
    }

    @Test func eachTypeGetsItsOwnGlyph() async throws {
        let document = try await document()
        let symbols = try ["note", "tip", "important", "warning", "caution", "obsidianTitled", "obsidianOther"].map { role in
            try ExtrasSymbolProvider.symbol(for: #require(descriptors(builtText(role, in: document)).first)).name
        }
        #expect(symbols == [
            "info.circle.fill", "lightbulb.fill", "exclamationmark.bubble.fill", "exclamationmark.triangle.fill",
            "exclamationmark.octagon.fill", "lightbulb.fill", "exclamationmark.bubble.fill",
        ])
    }

    @Test func customTitleReplacesTheDefaultAndKeepsItsSourceRange() async throws {
        let document = try await document()
        let text = try builtText("obsidianTitled", in: document)
        #expect(text.string.hasPrefix("\u{FFFC} An Obsidian callout, titled\n"))
        let range = try #require(text.plumb(AttributeScopes.PlumbAttributes.SourceRangeAttribute.self, at: "An Obsidian"))
        let source = built.tree.source
        let bytes = Array(source.utf8)[Int(range.startOffset) ..< Int(range.endOffset)]
        #expect(String(decoding: bytes, as: UTF8.self) == "An Obsidian callout, titled")
    }

    @Test func calloutTextSitsInsideTheCard() async throws {
        let document = try await document()
        let text = try builtText("warning", in: document)
        let title = try #require(text.paragraph(at: "Warning"))
        #expect(title.firstLineHeadIndent == CalloutExtension.leadingInset)
        #expect(title.headIndent == CalloutExtension.leadingInset)
        #expect(title.tailIndent == -CalloutExtension.trailingInset)
        #expect(title.paragraphSpacingBefore == CalloutExtension.verticalPadding)
        #expect(title.paragraphSpacing == CalloutExtension.titleGap)
        let middle = try #require(text.paragraph(at: "The watchdog"))
        #expect(middle.headIndent == CalloutExtension.leadingInset)
        #expect(middle.paragraphSpacingBefore == 0)
        #expect(middle.paragraphSpacing == 14)
        let last = try #require(text.paragraph(at: "Press "))
        #expect(last.paragraphSpacing == CalloutExtension.verticalPadding + 14)
    }

    @Test func calloutRunsBelongToTheCalloutBlock() async throws {
        let document = try await document()
        let id = try #require(built.ids["warning"])
        let text = try builtText("warning", in: document)
        for run in text.attributed.runs {
            #expect(run[AttributeScopes.PlumbAttributes.BlockIDAttribute.self] == id)
            #expect(run[AttributeScopes.PlumbAttributes.QuoteDepthAttribute.self] == nil, "the callout draws its own bar, not a quote bar")
        }
        #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockKindAttribute.self, at: "Warning") == .callout)
    }

    @Test func calloutsScaleWithTheBaseSize() async throws {
        let big = try await document(RenderContext(baseSize: 19))
        let text = try builtText("note", in: big)
        #expect(try #require(text.font(at: "A note")).pointSize == 19)
    }

    @Test func calloutBodyParagraphsDrawKeycapsAndScripts() async throws {
        let document = try await document()
        let text = try builtText("warning", in: document)
        let keycap = try #require(text.font(at: "Cmd"))
        #expect(keycap.isMonospaced)
        #expect(text.background(at: "Cmd") == DSName.sunken)
    }

    // MARK: Footnotes

    @Test func footnoteBlockIsThirteenNineteenSecondaryWithARaisedAccentMarker() async throws {
        let document = try await document()
        let text = try builtText("footnote", in: document)
        #expect(text.string == "watchdog Measured on the bench rig, see the field notes.\n")
        let body = try #require(text.font(at: "Measured"))
        #expect(body.pointSize == 13)
        #expect(text.color(at: "Measured") == DSName.secondary)
        let paragraph = try #require(text.paragraph(at: "Measured"))
        #expect(paragraph.minimumLineHeight == 19 && paragraph.maximumLineHeight == 19)
        #expect(paragraph.paragraphSpacing == 4)
        let marker = try #require(text.font(at: "watchdog"))
        #expect(marker.pointSize == 10.5)
        #expect(text.color(at: "watchdog") == DSName.systemAccent)
        let raise = try #require(text.attributes(at: "watchdog")[.baselineOffset] as? CGFloat)
        #expect(raise > 0)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.SourceRangeAttribute.self, at: "watchdog") == nil, "the label is not source text")
        let source = try #require(text.plumb(AttributeScopes.PlumbAttributes.SourceRangeAttribute.self, at: "Measured"))
        let bytes = Array(built.tree.source.utf8)[Int(source.startOffset) ..< Int(source.endOffset)]
        #expect(String(decoding: bytes, as: UTF8.self) == "Measured on the bench rig, see the field notes.")
    }

    @Test func footnoteBlockKeepsBlockIdentity() async throws {
        let document = try await document()
        let block = try #require(document.block(id: ExtrasPage.footnoteID))
        #expect(block.kind == .footnoteDefinition)
        let text = try BuiltText(block)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockIDAttribute.self, at: "Measured") == ExtrasPage.footnoteID)
    }

    // MARK: Details

    @Test func detailsHasABoldSummaryAndAnIndentedBodyAndNoDeadChevron() async throws {
        let document = try await document()
        let text = try builtText("details", in: document)
        #expect(text.string == "Show the calibration steps\nFirst, zero the sensor.\nThen run the sweep.\n")
        // ENG-15: a chevron that cannot be clicked is not drawn.
        #expect(descriptors(text).isEmpty)
        let summary = try #require(text.font(at: "Show the"))
        #expect(summary.weight.rawValue >= NSFont.Weight.semibold.rawValue)
        #expect(try #require(text.paragraph(at: "Show the")).paragraphSpacing == DetailsExtension.summaryGap)
        let body = try #require(text.paragraph(at: "First,"))
        #expect(body.headIndent == DetailsExtension.bodyIndent)
        #expect(body.firstLineHeadIndent == DetailsExtension.bodyIndent)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockKindAttribute.self, at: "Show the") == .details)
    }

    // MARK: Raw HTML

    @Test func rawHTMLBlockIsDimmedSourceAndNeverAnAttachment() async throws {
        let document = try await document()
        let text = try builtText("raw", in: document)
        #expect(text.string == "<script>alert(\"not executed\")</script>\n")
        #expect(text.color(at: "<script>") == DSName.secondary)
        #expect(descriptors(text).isEmpty)
    }

    // MARK: Paragraphs

    @Test func ordinaryParagraphsDrawTheInlineKindsWhenTheExtrasAreInstalled() async throws {
        let document = try await document()
        let text = try builtText("inlines", in: document)
        #expect(try #require(text.font(at: "watchdog")).pointSize == 10.5)
        let target = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "watchdog"))
        #expect(target.resolution.anchor == ExtrasPage.footnoteID)
        #expect(try #require(text.font(at: "Cmd")).isMonospaced)
        #expect(text.string.contains("\u{2028}"))
        #expect(try #require(text.font(at: "12 m")).pointSize == 15)
        let images = try builtText("images", in: document)
        #expect(descriptors(images).count == 4)
        #expect(images.string.contains("Remote image not loaded"))
    }

    @Test func withoutTheExtrasParagraphsKeepTheCorePlainText() async throws {
        let plain = try await RenderService().build(firstPage: built.page, context: .standard, extensions: .core)
        let id = try #require(built.ids["inlines"])
        let text = try BuiltText(#require(plain.block(id: id)))
        #expect(descriptors(text).isEmpty)
        #expect(try #require(text.font(at: "watchdog")).pointSize == 15)
        let keycap = try #require(text.font(at: "Cmd"))
        #expect(!keycap.isMonospaced)
    }

    // MARK: Without the extras

    @Test func withoutTheExtrasCalloutsFallBackToDimmedSource() async throws {
        let plain = try await RenderService().build(firstPage: built.page, context: .standard, extensions: .core)
        let id = try #require(built.ids["note"])
        let text = try BuiltText(#require(plain.block(id: id)))
        #expect(descriptors(text).isEmpty)
        #expect(text.string.contains("A note about the trim loop."))
    }

    @Test func buildIsDeterministic() async throws {
        let first = try await document()
        let second = try await RenderService().build(firstPage: built.page, context: .standard, extensions: ExtrasPage.extensions)
        #expect(first.blocks.map(\.text) == second.blocks.map(\.text))
    }
}

/// The inline kinds, rendered directly (the blocks of this folder use the same renderer for their paragraphs).
@Suite("Extras inlines")
struct ExtrasInlineTests {
    private func render(_ inlines: [RenderInline]) throws -> BuiltText {
        let sheet = RenderStyleSheet(context: .standard)
        let style = RunStyle(element: .body, paragraph: sheet.paragraphStyle(.body, indent: 0), blockID: "b_1", blockKind: .paragraph)
        return try BuiltText(ExtrasInlineRenderer(sheet: sheet).render(inlines, style: style))
    }

    private func descriptors(_ text: BuiltText) -> [AttachmentDescriptor] {
        text.attributed.runs.compactMap { $0[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] }
    }

    @Test func footnoteMarkerIs07emRaisedAccentAndLinksToTheBlock() throws {
        var tree = SyntheticTree()
        let text = try render([tree.text("claim"), tree.footnoteRef("watchdog", blockID: "b_fn")])
        #expect(text.string == "claimwatchdog")
        #expect(try #require(text.font(at: "watchdog")).pointSize == 10.5)
        #expect(text.color(at: "watchdog") == DSName.systemAccent)
        let raise = try #require(text.attributes(at: "watchdog")[.baselineOffset] as? CGFloat)
        #expect(raise == 5.7)
        let target = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "watchdog"))
        #expect(target.rawTarget == "[^watchdog]")
        #expect(target.resolution.anchor == "b_fn")
        #expect(text.underline(at: "watchdog") == nil, "a footnote link is not a living reference")
        #expect(try #require(text.font(at: "claim")).pointSize == 15)
    }

    @Test func footnoteWithoutADefinitionIsNotALink() throws {
        var tree = SyntheticTree()
        let text = try render([tree.footnoteRef("lost", blockID: nil)])
        #expect(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "lost") == nil)
        #expect(text.color(at: "lost") == DSName.systemAccent)
    }

    @Test func kbdIsAMonospacedKeycapOnTheSunkenBackground() throws {
        var tree = SyntheticTree()
        let text = try render([tree.html(.kbd, "Cmd")])
        #expect(text.string == "\u{202F}Cmd\u{202F}")
        #expect(try #require(text.font(at: "Cmd")).isMonospaced)
        #expect(text.background(at: "Cmd") == DSName.sunken)
    }

    @Test func supAndSubAreSmallerAndShifted() throws {
        var tree = SyntheticTree()
        let text = try render([tree.text("m"), tree.html(.sup, "2"), tree.text(" H"), tree.html(.sub, "2"), tree.text("O")])
        #expect(text.string == "m2 H2O")
        let sup = try #require(text.font(at: "2"))
        #expect(sup.pointSize == 11.25)
        #expect(try #require(text.attributes(at: "2")[.baselineOffset] as? CGFloat) == 5.7)
        let subLocation = (text.string as NSString).range(of: "2", options: .backwards).location
        #expect(text.ns.attribute(.baselineOffset, at: subLocation, effectiveRange: nil) as? CGFloat == -3)
        #expect(text.ns.attribute(.baselineOffset, at: 0, effectiveRange: nil) == nil)
    }

    @Test func brIsALineSeparator() throws {
        var tree = SyntheticTree()
        let text = try render([tree.text("a"), tree.lineBreak(), tree.text("b")])
        #expect(text.string == "a\u{2028}b")
    }

    @Test func repositoryImageIsAGlyphAndAnAltCaption() throws {
        var tree = SyntheticTree()
        let image = tree.image(alt: "Sensor, controller and actuator", src: "assets/trim-diagram.svg", status: .ok)
        let text = try render([image])
        #expect(text.string == "\u{FFFC} Sensor, controller and actuator")
        let glyph = try #require(descriptors(text).first)
        #expect(glyph.kind == .imageGlyph)
        #expect(ExtrasSymbolProvider.symbol(for: glyph).name == "photo")
        #expect(text.color(at: "Sensor") == DSName.secondary)
        let target = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "Sensor"))
        #expect(target.kind == .image && target.rawTarget == "assets/trim-diagram.svg")
        #expect(text.plumb(AttributeScopes.PlumbAttributes.SourceRangeAttribute.self, at: "Sensor") == image.range)
    }

    @Test func remoteImageIsNeverLoadedAndSaysSo() throws {
        var tree = SyntheticTree()
        let text = try render([tree.image(alt: "Remote chart", src: "https://example.com/trim-chart.png", status: .externalUnchecked, remote: true)])
        #expect(text.string == "\u{FFFC} Remote chart \u{00B7} Remote image not loaded")
        let glyph = try #require(descriptors(text).first)
        #expect(ExtrasSymbolProvider.symbol(for: glyph).name == "network.slash")
        #expect(text.color(at: "Remote image not loaded") == DSName.secondary)
    }

    @Test func imageWithoutAltShowsItsFileName() throws {
        var tree = SyntheticTree()
        let text = try render([tree.image(alt: "", src: "assets/no-alt.png", status: .ok)])
        #expect(text.string == "\u{FFFC} no-alt.png")
    }

    @Test func brokenImagePathKeepsItsBrokenUnderline() throws {
        var tree = SyntheticTree()
        let text = try render([tree.image(alt: "Gone", src: "assets/gone.png", status: .missingFile)])
        let underline = try #require(text.underline(at: "Gone"))
        #expect(underline.color == DSName.act)
    }

    @Test func imageInsideALinkKeepsBothTargets() throws {
        var tree = SyntheticTree()
        let start = tree.here
        tree.markup("[")
        let image = tree.image(alt: "Logo", src: "assets/logo.png", status: .ok)
        tree.markup("](docs/guide.md)")
        let link = RenderInline(range: tree.span(from: start), data: .link(RenderLink(
            children: [image], rawTarget: "docs/guide.md", resolution: LinkResolution(status: .ok, path: "docs/guide.md")
        )))
        let text = try render([link])
        #expect(descriptors(text).count == 1)
        let target = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "Logo"))
        #expect(target.kind == .image)
    }
}
