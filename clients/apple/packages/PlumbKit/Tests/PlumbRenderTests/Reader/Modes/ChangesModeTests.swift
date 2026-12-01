import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// Changes since verified: the backend's section diff drawn as Added / Changed / Removed sections.
@MainActor
@Suite("Changes mode builder")
struct ChangesModeTests {
    static func changes(_ rig: ModesRig) -> [SectionChange] {
        [
            SectionChange(
                change: .added,
                sectionPath: ["Trim gateway", "Limits"],
                heading: "Limits",
                text: "## Limits\nThe gateway trims at 42.\n",
                blockIds: [rig.ids["intro"] ?? ""]
            ),
            SectionChange(
                change: .changed,
                sectionPath: ["Trim gateway"],
                heading: "Trim gateway",
                text: "# Trim gateway\nNow with limits.\n",
                oldText: "# Trim gateway\nNo limits.\n",
                blockIds: [rig.ids["heading"] ?? "", rig.ids["intro"] ?? ""]
            ),
            SectionChange(change: .removed, sectionPath: ["Old notes"], heading: "Old notes", oldText: "## Old notes\nGone now.\n", blockIds: []),
        ]
    }

    static let verified = SectionDiffInfo(base: .verified, fellBack: false, baseCommit: "1234567abcdef", headCommit: "89abcdeffedcba")
    static let fellBack = SectionDiffInfo(base: .verified, fellBack: true, baseCommit: "1234567abcdef", headCommit: "89abcdeffedcba")

    private func builder(_ rig: ModesRig) -> ChangesModeBuilder {
        ChangesModeBuilder(context: .standard, rendered: rig.document)
    }

    @Test func eachChangeIsOneBlockWithItsChipGlyphAndLabel() async throws {
        let rig = try await ModesRig.make()
        let document = try builder(rig).document(changes: Self.changes(rig), info: Self.verified)
        #expect(document.blocks.map(\.id) == ["chg-0", "chg-1", "chg-2"])
        let texts = document.blocks.map { String($0.text.characters) }
        #expect(texts[0].hasPrefix("\u{2295} Added"))
        #expect(texts[1].hasPrefix("\u{27F3} Changed"))
        #expect(texts[2].hasPrefix("\u{2296} Removed"))
        #expect(texts[0].contains("Limits"))
        #expect(texts[0].contains("The gateway trims at 42."))
        #expect(texts[1].contains("Before"))
        #expect(texts[1].contains("No limits."))
        #expect(texts[2].contains("Gone now."))
        #expect(!texts[2].contains("Before"))
    }

    @Test func signalColoursOnlyOnTheGlyphs() async throws {
        let rig = try await ModesRig.make()
        let document = try builder(rig).document(changes: Self.changes(rig), info: Self.verified)
        let signals = DSPlatformColor.ds
        let expected: [(String, String, NSColor)] = [
            ("chg-0", "\u{2295}", signals.signalOk), ("chg-1", "\u{27F3}", signals.signalWatch), ("chg-2", "\u{2296}", signals.signalAct)
        ]
        for (id, glyph, color) in expected {
            let text = try #require(document.block(id: id)).text
            #expect(text.foreground(of: glyph) == color, "\(id) glyph")
        }
        let signalColors: [NSColor] = [signals.signalOk, signals.signalWatch, signals.signalAct]
        for block in document.blocks {
            for run in block.text.runs {
                let text = String(block.text[run.range].characters)
                guard let color = run[PlatformAttributes.ForegroundColorAttribute.self], signalColors.contains(color) else { continue }
                #expect(["\u{2295} ", "\u{27F3} ", "\u{2296} "].contains(text), "only a glyph is signal-coloured, got \(text)")
            }
        }
        let added = try #require(document.block(id: "chg-0")).text
        #expect(added.foreground(of: "Added") == DSPlatformColor.ds.labelSecondary)
    }

    @Test func aRemovedSectionIsStruckThroughAndDimmed() async throws {
        let rig = try await ModesRig.make()
        let document = try builder(rig).document(changes: Self.changes(rig), info: Self.verified)
        let removed = try #require(document.block(id: "chg-2")).text
        let run = try #require(removed.range(of: "Gone now.").flatMap { removed[$0].runs.first })
        #expect(run[PlatformAttributes.StrikethroughStyleAttribute.self] != nil)
        #expect(removed.foreground(of: "Gone now.") == DSPlatformColor.ds.labelSecondary)
        let added = try #require(document.block(id: "chg-0")).text
        let plain = try #require(added.range(of: "The gateway trims").flatMap { added[$0].runs.first })
        #expect(plain[PlatformAttributes.StrikethroughStyleAttribute.self] == nil)
    }

    @Test func aNestedSectionShowsItsPathAboveTheTitle() async throws {
        let rig = try await ModesRig.make()
        let document = try builder(rig).document(changes: Self.changes(rig), info: Self.verified)
        let nested = try String(#require(document.block(id: "chg-0")).text.characters)
        let lines = nested.split(separator: "\n").map(String.init)
        #expect(lines[1] == "Trim gateway")
        let top = try String(#require(document.block(id: "chg-1")).text.characters).split(separator: "\n").map(String.init)
        #expect(top[1] == "# Trim gateway", "a top-level section has no path line")
    }

    @Test func theFallbackNoteSaysTheBaselineIsThePreviousCommit() async throws {
        let rig = try await ModesRig.make()
        let document = try builder(rig).document(changes: Self.changes(rig), info: Self.fellBack)
        let note = try #require(document.blocks.first)
        #expect(note.id == "chg-note")
        #expect(String(note.text.characters).contains("previous commit"))
        #expect(ChangesModeBuilder.fallbackNote(for: Self.verified) == nil)
        #expect(try builder(rig).document(changes: Self.changes(rig), info: Self.verified).block(id: "chg-note") == nil)
    }

    @Test func anEmptyDiffSaysSoInPlainWords() async throws {
        let rig = try await ModesRig.make()
        let verified = try builder(rig).document(changes: [], info: Self.verified)
        #expect(verified.blocks.map(\.id) == ["chg-empty"])
        #expect(String(verified.blocks[0].text.characters) == "Nothing has changed since this document was verified.\n")
        let fallback = try builder(rig).document(changes: [], info: Self.fellBack)
        #expect(fallback.blocks.map(\.id) == ["chg-note", "chg-empty"])
        #expect(String(fallback.blocks[1].text.characters).contains("since the previous commit"))
    }

    @Test func aSectionStillInTheDocumentMapsFromItsSourceOffset() async throws {
        let rig = try await ModesRig.make()
        let document = try builder(rig).document(changes: Self.changes(rig), info: Self.verified)
        let heading = try #require(rig.document.block(id: rig.ids["heading"] ?? ""))
        let inside = Int(heading.sourceRange.startOffset) + 2
        let rendered = try #require(document.renderedOffset(forSourceOffset: inside))
        let changed = try #require(document.block(id: "chg-1"))
        #expect(changed.renderedRange.contains(rendered))
        #expect(document.renderedOffset(forSourceOffset: 1_000_000) == nil, "past every section there is no position")
    }

    @Test func allThreeLabelsAreInTheCatalog() {
        for key in ["added", "changed", "removed", "before", "preamble", "empty", "emptyFallback", "fallbackNote"] {
            let value = ModesCatalog.required("modes.changes.\(key)")
            #expect(value != "modes.changes.\(key)", Comment(rawValue: key))
        }
    }

    @Test func aPreambleChangeGetsAWordsTitle() async throws {
        let rig = try await ModesRig.make()
        let preamble = SectionChange(change: .added, sectionPath: [], heading: "", text: "Intro text\n", blockIds: [])
        let document = try builder(rig).document(changes: [preamble], info: Self.verified)
        #expect(String(document.blocks[0].text.characters).contains("Beginning of the document"))
    }
}
